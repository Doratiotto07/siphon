(() => {
  if (window.__videoGrabOverlayLoaded) return;
  window.__videoGrabOverlayLoaded = true;

  let cachedShadowRoots = [];
  let lastShadowScanAt = 0;

  function collectShadowRoots(root) {
    const now = Date.now();
    if (root === document && now - lastShadowScanAt < 3000) {
      cachedShadowRoots = cachedShadowRoots.filter((sr) => sr && sr.host && sr.host.isConnected);
      return cachedShadowRoots;
    }
    const found = [];
    const seen = new Set();
    function walk(node) {
      if (!node || seen.has(node)) return;
      seen.add(node);
      if (node.querySelectorAll) {
        for (const el of node.querySelectorAll("*")) {
          if (el.shadowRoot && !seen.has(el.shadowRoot)) {
            found.push(el.shadowRoot);
            walk(el.shadowRoot);
          }
        }
      }
    }
    walk(root);
    if (root === document) {
      cachedShadowRoots = found;
      lastShadowScanAt = now;
    }
    return found;
  }

  function querySelectorAllDeep(root, selector) {
    const out = [];
    if (!root || !root.querySelectorAll) return out;
    for (const el of root.querySelectorAll(selector)) {
      out.push(el);
    }
    const roots = collectShadowRoots(root);
    for (const sr of roots) {
      try {
        for (const el of sr.querySelectorAll(selector)) {
          out.push(el);
        }
      } catch {
        // Ignore detached shadow roots.
      }
    }
    return out;
  }

  function isExtensionContextAlive() {
    try {
      return typeof chrome !== "undefined" &&
        Boolean(chrome.runtime) &&
        Boolean(chrome.runtime.id) &&
        typeof chrome.runtime.sendMessage === "function";
    } catch {
      return false;
    }
  }

  function safePostCandidate(payload) {
    if (!isExtensionContextAlive()) return false;
    try {
      chrome.runtime.sendMessage(payload, () => {
        try {
          void (chrome.runtime && chrome.runtime.lastError);
        } catch {
          // Ignore invalidated context during callback.
        }
      });
      return true;
    } catch {
      return false;
    }
  }

  // Drain any early streams buffered by media_hook.js before overlay.js loaded (zero race condition).
  const MAX_HOOK_BUFFER_BYTES = 65536;
  const MAX_HOOK_ITEMS = 50;
  const MAX_SEEN_HOOK_URLS = 200;
  const MAX_HOOK_URL_LEN = 2048;
  const MAX_HOOK_TITLE_LEN = 256;
  const MAX_HOOK_MIME_LEN = 128;
  const HOOK_MSG_LIMIT = 20;
  const HOOK_MSG_WINDOW_MS = 5000;
  const seenHookUrls = new Set();
  let hookMsgWindowStart = 0;
  let hookMsgCount = 0;
  let drainTimerId = null;

  function isValidHookHttpUrl(raw) {
    if (!raw || typeof raw !== "string" || raw.length > MAX_HOOK_URL_LEN) return false;
    try {
      const u = new URL(raw);
      return u.protocol === "http:" || u.protocol === "https:";
    } catch {
      return false;
    }
  }

  function rememberHookKey(key) {
    if (seenHookUrls.has(key)) return false;
    if (seenHookUrls.size >= MAX_SEEN_HOOK_URLS) {
      const oldest = seenHookUrls.values().next().value;
      if (oldest !== undefined) seenHookUrls.delete(oldest);
    }
    seenHookUrls.add(key);
    return true;
  }

  function forwardHookItem(d) {
    if (!d || typeof d !== "object") return;
    const rawUrl = String(d.url || "").trim();
    if (!isValidHookHttpUrl(rawUrl)) return;
    const sourceType = d.source_type === "hls" || d.source_type === "dash" ? d.source_type : "direct";
    const key = `${rawUrl}|${sourceType}`;
    if (!rememberHookKey(key)) return;
    safePostCandidate({
      type: "ADD_FRAME_CANDIDATE",
      url: rawUrl,
      source_type: sourceType,
      mime_type: String(d.mime_type || "").trim().slice(0, MAX_HOOK_MIME_LEN),
      referer: window.location.href.slice(0, MAX_HOOK_URL_LEN),
      title: String(d.title || document.title || "").trim().slice(0, MAX_HOOK_TITLE_LEN)
    });
  }

  function drainHookBuffer() {
    if (!isExtensionContextAlive()) {
      if (drainTimerId !== null) {
        clearInterval(drainTimerId);
        drainTimerId = null;
      }
      return;
    }
    if (document.hidden) return;
    try {
      const rawBuf = document.documentElement && document.documentElement.dataset && document.documentElement.dataset.siphonDetected;
      if (!rawBuf || rawBuf.length > MAX_HOOK_BUFFER_BYTES) return;
      const parsed = JSON.parse(rawBuf);
      if (!Array.isArray(parsed)) return;
      const limit = Math.min(parsed.length, MAX_HOOK_ITEMS);
      for (let i = 0; i < limit; i++) {
        forwardHookItem(parsed[i]);
      }
    } catch {
      // Ignore if dataset unavailable or extension reloaded.
    }
  }
  drainHookBuffer();
  drainTimerId = setInterval(drainHookBuffer, 3500);

  // Forward passive media detections from media_hook.js (MAIN world) to the service worker.
  window.addEventListener("message", (event) => {
    if (event.source !== window) return;
    if (window.location.origin && window.location.origin !== "null" && event.origin !== window.location.origin) return;
    const d = event.data;
    if (!d || d.__siphon_media_hook__ !== true || !d.url) return;
    const now = Date.now();
    if (now - hookMsgWindowStart > HOOK_MSG_WINDOW_MS) {
      hookMsgWindowStart = now;
      hookMsgCount = 0;
    }
    if (hookMsgCount >= HOOK_MSG_LIMIT) return;
    hookMsgCount++;
    forwardHookItem(d);
  });

  // Inside cross-origin/nested iframes, never render a duplicate floating button on top of
  // the outer page's button. Instead, sniff real <video>/<source> URLs and report them to the
  // tab's candidate pool so the single top-level Siphon button downloads the live stream.
  if (window.top !== window.self) {
    const seenFrameUrls = new Set();
    let frameScanIntervalId = null;
    let frameObs = null;
    function stopFrameWatchers() {
      if (frameScanIntervalId !== null) {
        clearInterval(frameScanIntervalId);
        frameScanIntervalId = null;
      }
      if (frameObs) {
        frameObs.disconnect();
        frameObs = null;
      }
    }
    function reportUrl(raw, isAudio) {
      const u = String(raw || "").trim();
      if (!isValidHookHttpUrl(u)) return;
      if (seenFrameUrls.has(u)) return;
      if (seenFrameUrls.size >= 100) {
        const oldest = seenFrameUrls.values().next().value;
        if (oldest !== undefined) seenFrameUrls.delete(oldest);
      }
      seenFrameUrls.add(u);
      safePostCandidate({
        type: "ADD_FRAME_CANDIDATE",
        url: u,
        mime_type: isAudio ? "audio/mpeg" : "",
        referer: window.location.href.slice(0, MAX_HOOK_URL_LEN),
        title: String(document.title || "").slice(0, MAX_HOOK_TITLE_LEN)
      });
    }
    function scanFrameMedia() {
      if (!isExtensionContextAlive()) {
        stopFrameWatchers();
        return;
      }
      if (document.hidden) return;
      for (const el of querySelectorAllDeep(document, "video, audio")) {
        const isAudio = el.tagName === "AUDIO";
        if (el.currentSrc) reportUrl(el.currentSrc, isAudio);
        if (el.src) reportUrl(el.src, isAudio);
        for (const src of Array.from(el.querySelectorAll("source"))) {
          if (src.src) reportUrl(src.src, isAudio);
        }
      }
    }
    let frameScanTimer = null;
    function scheduleFrameMediaScan() {
      if (!isExtensionContextAlive()) {
        stopFrameWatchers();
        return;
      }
      if (document.hidden || frameScanTimer !== null) return;
      frameScanTimer = setTimeout(() => {
        frameScanTimer = null;
        scanFrameMedia();
      }, 250);
    }
    scanFrameMedia();
    document.addEventListener("play", scanFrameMedia, true);
    document.addEventListener("loadedmetadata", scanFrameMedia, true);
    frameObs = new MutationObserver(scheduleFrameMediaScan);
    frameObs.observe(document.documentElement, { childList: true, subtree: true, attributes: true, attributeFilter: ["src"] });
    frameScanIntervalId = setInterval(scanFrameMedia, 4000);
    return;
  }

  const MIN_WIDTH = 180;
  const MIN_HEIGHT = 120;
  const MIN_IMG_WIDTH = 180;
  const MIN_IMG_HEIGHT = 140;
  const MIN_IMG_VISIBLE_W = 140;
  const MIN_IMG_VISIBLE_H = 110;
  const FEATURED_IMG_WIDTH = 420;
  const FEATURED_IMG_HEIGHT = 360;
  const MIN_IMG_NATURAL = 200;
  const FEATURED_IMG_NATURAL = 500;
  const MIN_AUDIO_WIDTH = 140;
  const MIN_AUDIO_HEIGHT = 24;
  const INSET = 10;
  const EST_BTN_W = 136;
  const EST_BTN_H = 30;
  const SETTINGS_KEY = "siphon_settings";
  const DEFAULT_SETTINGS = {
    language: "pt-BR",
    extensionEnabled: true,
    routeExtensionToDesktop: true,
    disabledSites: [],
    overlayEnabled: true,
    overlayVideo: true,
    overlayAudio: true,
    overlayImages: true,
    overlayFeaturedImages: false
  };

  function isEn() {
    return settings.language === "en";
  }

  const CACHE_TTL_MS = 10 * 60 * 1000; // 10 minutes
  const MAX_THUMB_CACHE = 16;
  const MAX_PREVIEW_CACHE = 12;
  let settings = { ...DEFAULT_SETTINGS };
  const entries = new Map(); // element -> { el, kind, host, button, shadow, wrap, panel, panelContent }
  const inspectCache = new Map(); // pageUrl -> { data, cachedAt }
  const thumbCache = new Map(); // thumbPath -> { dataUrl, cachedAt }
  const imgPreviewCache = new Map(); // url -> { dataUrl, cachedAt }
  const prefetchedUrls = new Set();
  let prefetchTimer = null;
  let openEntry = null;
  let hoveredImage = null;
  let activePolls = new Map();
  let lastUrl = window.location.href;
  let rafPending = false;

  function setBoundedMap(map, key, value, maxSize) {
    if (map.has(key)) map.delete(key);
    map.set(key, value);
    while (map.size > maxSize) {
      const oldestKey = map.keys().next().value;
      map.delete(oldestKey);
    }
  }

  function pruneLocalCaches() {
    const now = Date.now();
    for (const [k, v] of Array.from(inspectCache.entries())) {
      if (!v || now - (v.cachedAt || 0) > CACHE_TTL_MS) {
        inspectCache.delete(k);
        prefetchedUrls.delete(k);
      }
    }
    for (const [k, v] of Array.from(thumbCache.entries())) {
      if (!v || now - (v.cachedAt || 0) > CACHE_TTL_MS) {
        thumbCache.delete(k);
      }
    }
    for (const [k, v] of Array.from(imgPreviewCache.entries())) {
      if (!v || now - (v.cachedAt || 0) > CACHE_TTL_MS) {
        imgPreviewCache.delete(k);
      }
    }
  }

  setInterval(pruneLocalCaches, CACHE_TTL_MS);

  function normUrl(raw) {
    try {
      const p = new URL(String(raw || window.location.href));
      p.hash = "";
      return p.toString();
    } catch {
      return String(raw || window.location.href);
    }
  }

  const OVERLAY_CSS = `
    :host {
      all: initial;
      font-family: "Cascadia Mono", "Consolas", "Lucida Console", monospace;
    }
    *, *::before, *::after {
      box-sizing: border-box;
    }
    .vg-wrap {
      position: fixed;
      z-index: 2147483640;
      pointer-events: none;
    }
    .vg-yt-wrap {
      display: inline-flex;
      align-items: center;
      justify-content: center;
      vertical-align: middle;
    }
    .vg-yt-trigger {
      pointer-events: auto;
      width: 36px;
      height: 36px;
      padding: 0;
      border-radius: 999px;
      border: 2px solid #a98661;
      background: #181319;
      color: #ff8c24;
      display: inline-flex;
      align-items: center;
      justify-content: center;
      cursor: pointer;
      box-shadow: inset 0 0 0 2px #0b080c, 0 2px 0 #0b080c;
      transition: background-color 120ms ease, border-color 120ms ease, color 120ms ease;
    }
    .vg-yt-trigger:hover {
      background: #f97316;
      border-color: #ffe09e;
      color: #160a03;
    }
    .vg-yt-trigger:active {
      transform: translate(1px, 1px);
    }
    .vg-yt-trigger:focus-visible {
      outline: 2px solid #ffb347;
      outline-offset: 2px;
    }
    .vg-yt-trigger svg {
      width: 18px;
      height: 18px;
      display: block;
    }
    .vg-trigger {
      pointer-events: auto;
      display: inline-flex;
      align-items: center;
      gap: 6px;
      height: 28px;
      padding: 0 10px 0 7px;
      border-radius: 0;
      border: 2px solid #a98661;
      background: #181319;
      color: #ffe09e;
      font-size: 11px;
      font-weight: 800;
      text-transform: uppercase;
      letter-spacing: 0.04em;
      line-height: 1;
      cursor: pointer;
      box-shadow: inset 0 0 0 1px #0b080c, 2px 2px 0 #0b080c;
    }
    .vg-trigger:hover {
      background: linear-gradient(180deg, #ff8c24 0%, #f97316 55%, #c2410c 100%);
      border-color: #ffe09e;
      color: #160a03;
    }
    .vg-trigger:active {
      transform: translate(1px, 1px);
    }
    .vg-trigger:focus-visible {
      outline: 2px solid #ffb347;
      outline-offset: 2px;
    }
    .vg-dot {
      width: 14px;
      height: 14px;
      flex-shrink: 0;
      display: block;
    }
    .vg-panel {
      pointer-events: auto;
      position: fixed;
      z-index: 2147483645;
      width: 344px;
      max-width: calc(100vw - 24px);
      max-height: min(520px, calc(100vh - 24px));
      overflow-y: auto;
      border-radius: 0;
      border: 3px solid #76583f;
      background: #110d12;
      color: #f5e9da;
      box-shadow: inset 0 0 0 2px #0b080c, 4px 4px 0 rgba(0, 0, 0, 0.85);
      padding: 12px;
      font-size: 12px;
      line-height: 1.4;
    }
    .vg-panel-head {
      display: flex;
      align-items: center;
      justify-content: space-between;
      gap: 8px;
      padding-bottom: 8px;
      margin-bottom: 10px;
      border-bottom: 2px solid #443326;
    }
    .vg-panel-title {
      font-size: 13px;
      font-weight: 800;
      text-transform: uppercase;
      letter-spacing: 0.1em;
      color: #ffe09e;
      text-shadow: 2px 2px 0 #0b080c;
      display: flex;
      align-items: center;
      gap: 7px;
    }
    .vg-head-actions {
      display: flex;
      align-items: center;
      gap: 5px;
    }
    .vg-icon-btn {
      width: 26px;
      height: 26px;
      border-radius: 0;
      border: 2px solid #443326;
      background: #181319;
      color: #cfa97c;
      font-size: 12px;
      font-weight: 800;
      display: inline-flex;
      align-items: center;
      justify-content: center;
      cursor: pointer;
    }
    .vg-mute-btn {
      height: 26px;
      padding: 0 8px;
      border-radius: 0;
      border: 2px solid #443326;
      background: #181319;
      color: #cbb9a4;
      font-size: 10px;
      font-weight: 800;
      text-transform: uppercase;
      cursor: pointer;
      white-space: nowrap;
    }
    .vg-mute-btn:hover,
    .vg-icon-btn:hover {
      background: #2c211d;
      border-color: #a98661;
      color: #ffe09e;
    }
    .vg-icon-btn:focus-visible,
    .vg-mute-btn:focus-visible {
      outline: 2px solid #ffb347;
      outline-offset: 2px;
    }
    .vg-state {
      padding: 13px 10px;
      border-radius: 0;
      border: 2px solid #443326;
      background: #181319;
      text-align: center;
      color: #cbb9a4;
      font-family: "Segoe UI", system-ui, sans-serif;
      font-size: 12px;
    }
    .vg-state-err {
      border-color: #f43f5e;
      background: #32121a;
      color: #fecdd3;
    }
    .vg-state code {
      color: #ffe09e;
      font-family: "Cascadia Mono", Consolas, monospace;
      font-size: 11px;
    }
    .vg-list {
      display: flex;
      flex-direction: column;
      gap: 10px;
    }
    .vg-card {
      border: 2px solid #76583f;
      border-radius: 0;
      background: #181319;
      box-shadow: inset 0 0 0 1px #0b080c, 2px 2px 0 #0b080c;
      overflow: hidden;
    }
    .vg-thumb-wrap {
      position: relative;
      width: 100%;
      aspect-ratio: 16 / 9;
      background: #0b080c;
      border-bottom: 2px solid #443326;
      display: flex;
      align-items: center;
      justify-content: center;
      color: #8f7e6e;
      font-size: 11.5px;
      overflow: hidden;
    }
    .vg-thumb-img {
      width: 100%;
      height: 100%;
      object-fit: cover;
      display: block;
    }
    .vg-thumb-img-contain {
      object-fit: contain;
    }
    .vg-badge {
      position: absolute;
      top: 7px;
      left: 7px;
      padding: 2px 6px;
      border-radius: 0;
      background: #0b080c;
      border: 2px solid #76583f;
      color: #ffe09e;
      font-size: 10px;
      font-weight: 800;
      text-transform: uppercase;
    }
    .vg-badge-drm {
      background: #32121a;
      border-color: #f43f5e;
      color: #fecdd3;
    }
    .vg-duration {
      position: absolute;
      right: 7px;
      bottom: 7px;
      padding: 2px 5px;
      border-radius: 0;
      background: #0b080c;
      border: 1px solid #443326;
      color: #f5e9da;
      font-size: 10px;
      font-weight: 700;
      font-variant-numeric: tabular-nums;
    }
    .vg-card-body {
      padding: 10px;
      display: flex;
      flex-direction: column;
      gap: 7px;
    }
    .vg-video-title {
      margin: 0;
      font-family: "Segoe UI", system-ui, sans-serif;
      font-size: 12.5px;
      font-weight: 700;
      color: #f5e9da;
      display: -webkit-box;
      -webkit-line-clamp: 2;
      -webkit-box-orient: vertical;
      overflow: hidden;
    }
    .vg-meta {
      font-size: 11px;
      color: #cfa97c;
    }
    .vg-note {
      margin: 0;
      font-family: "Segoe UI", system-ui, sans-serif;
      font-size: 11px;
      color: #fecdd3;
    }
    .vg-label {
      display: block;
      font-size: 10.5px;
      font-weight: 800;
      text-transform: uppercase;
      color: #cfa97c;
      margin-bottom: 3px;
    }
    .vg-select {
      width: 100%;
      height: 32px;
      padding: 0 8px;
      border-radius: 0;
      border: 2px solid #443326;
      background: #0b080c;
      color: #f5e9da;
      font-size: 11.5px;
      cursor: pointer;
    }
    .vg-select:focus-visible {
      outline: 2px solid #ffb347;
      outline-offset: 1px;
    }
    .vg-actions {
      display: flex;
      gap: 6px;
    }
    .vg-btn {
      flex: 1;
      height: 32px;
      padding: 0 10px;
      border: 2px solid #76583f;
      border-radius: 0;
      font-size: 11px;
      font-weight: 800;
      text-transform: uppercase;
      cursor: pointer;
      white-space: nowrap;
      box-shadow: 2px 2px 0 #0b080c;
    }
    .vg-btn:disabled {
      cursor: not-allowed;
      opacity: 0.45;
    }
    .vg-btn:focus-visible {
      outline: 2px solid #ffb347;
      outline-offset: 2px;
    }
    .vg-btn-primary {
      background: linear-gradient(180deg, #ff8c24 0%, #f97316 55%, #c2410c 100%);
      border-color: #ffe09e;
      color: #160a03;
    }
    .vg-btn-primary:hover:not(:disabled) {
      background: linear-gradient(180deg, #ffb347 0%, #ff8c24 55%, #f97316 100%);
    }
    .vg-btn-secondary {
      flex: 0 0 auto;
      background: #231b1a;
      border-color: #76583f;
      color: #f5e9da;
    }
    .vg-btn-secondary:hover:not(:disabled) {
      background: #30241f;
      color: #ffe09e;
    }
    .vg-btn-cancel {
      flex: 0 0 auto;
      background: #32121a;
      border-color: #f43f5e;
      color: #fecdd3;
    }
    .vg-btn-cancel:hover:not(:disabled) {
      background: #4c1724;
    }
    .vg-progress {
      display: flex;
      flex-direction: column;
      gap: 4px;
    }
    .vg-track {
      width: 100%;
      height: 10px;
      border-radius: 0;
      background: #0b080c;
      border: 2px solid #443326;
      overflow: hidden;
    }
    .vg-fill {
      height: 100%;
      width: 0%;
      background: linear-gradient(180deg, #ffe09e 0%, #f97316 50%, #c2410c 100%);
      transition: width 140ms linear;
    }
    .vg-prog-row {
      display: flex;
      justify-content: space-between;
      align-items: baseline;
      gap: 8px;
      font-size: 10.5px;
      color: #b4becc;
      font-variant-numeric: tabular-nums;
    }
    .vg-panel.vg-panel-dropdown {
      position: absolute;
      width: 560px;
      max-width: calc(100vw - 24px);
      max-height: 440px;
      border-radius: 10px;
      border: 1px solid #2c3543;
      background: #0f1115;
      box-shadow: 0 14px 34px rgba(0, 0, 0, 0.52);
      padding: 10px 12px 12px;
      transform-origin: top left;
      animation: vg-drop-in 150ms cubic-bezier(0.23, 1, 0.32, 1);
    }
    @keyframes vg-drop-in {
      from {
        opacity: 0;
        transform: translateY(-6px) scale(0.985);
      }
      to {
        opacity: 1;
        transform: translateY(0) scale(1);
      }
    }
    .vg-panel-dropdown .vg-panel-head {
      padding-bottom: 8px;
      margin-bottom: 10px;
    }
    .vg-panel-dropdown .vg-card {
      display: grid;
      grid-template-columns: 168px minmax(0, 1fr);
      gap: 0;
      align-items: stretch;
    }
    .vg-panel-dropdown .vg-thumb-wrap {
      aspect-ratio: 16 / 9;
      height: 100%;
      min-height: 104px;
      border-bottom: none;
      border-right: 1px solid #262d38;
    }
    .vg-panel-dropdown .vg-card-body {
      padding: 10px 12px;
      gap: 8px;
      justify-content: space-between;
    }
    .vg-panel-dropdown .vg-video-title {
      font-size: 13px;
      line-height: 1.32;
      -webkit-line-clamp: 2;
    }
    .vg-panel-dropdown .vg-controls-row {
      display: flex;
      gap: 7px;
      align-items: flex-end;
    }
    .vg-panel-dropdown .vg-controls-row > div {
      flex: 1;
      min-width: 0;
    }
    .vg-panel-dropdown .vg-actions {
      gap: 7px;
    }
    .vg-panel-dropdown .vg-btn {
      height: 32px;
    }
    @media (max-width: 600px) {
      .vg-panel-dropdown .vg-card {
        grid-template-columns: 1fr;
      }
      .vg-panel-dropdown .vg-thumb-wrap {
        border-right: none;
        border-bottom: 1px solid #262d38;
      }
    }
    @media (prefers-reduced-motion: reduce) {
      .vg-trigger, .vg-yt-trigger, .vg-fill { transition: none; }
      .vg-panel.vg-panel-dropdown { animation: none; }
    }
  `;

  function absoluteUrl(raw) {
    if (!raw || raw.startsWith("blob:") || raw.startsWith("data:")) return "";
    try {
      const resolved = new URL(raw, window.location.href).href;
      return resolved.startsWith("http://") || resolved.startsWith("https://") ? resolved : "";
    } catch {
      return "";
    }
  }

  function metaContent(selector) {
    const el = document.querySelector(selector);
    return el ? (el.getAttribute("content") || "").trim() : "";
  }

  function formatDuration(sec) {
    const total = Math.floor(Number(sec) || 0);
    if (total <= 0) return "";
    const h = Math.floor(total / 3600);
    const m = Math.floor((total % 3600) / 60);
    const s = total % 60;
    if (h > 0) return `${h}:${String(m).padStart(2, "0")}:${String(s).padStart(2, "0")}`;
    return `${m}:${String(s).padStart(2, "0")}`;
  }

  function formatSourceType(sourceType) {
    if (sourceType === "playlist") return "Playlist (.zip)";
    if (sourceType === "hls") return "HLS (.m3u8)";
    if (sourceType === "dash") return "DASH (.mpd)";
    if (sourceType === "ytdlp") return "Extrator universal";
    return "Video direto";
  }

  function findPostPermalink(el) {
    const cur = window.location.href;
    try {
      const parsed = new URL(cur);
      const host = parsed.hostname.toLowerCase();
      const isIG = host === "instagram.com" || host.endsWith(".instagram.com");
      if (isIG && /^\/(reel|reels|p|tv)\/[^/]+/i.test(parsed.pathname)) {
        return cur;
      }
      if (isIG && el) {
        let node = el;
        for (let i = 0; i < 10 && node && node !== document.body; i++) {
          const link = node.querySelector && node.querySelector('a[href*="/reel/"], a[href*="/reels/"], a[href*="/p/"], a[href*="/tv/"]');
          if (link) {
            const href = link.getAttribute("href") || "";
            if (/\/(reel|reels|p|tv)\/[^/?#]+/i.test(href)) {
              return new URL(href, window.location.origin).href;
            }
          }
          node = node.parentElement;
        }
      }
      const isYT = host === "youtube.com" || host.endsWith(".youtube.com");
      if (isYT && !/^\/(watch|shorts\/|live\/)/i.test(parsed.pathname) && el) {
        let node = el;
        for (let i = 0; i < 12 && node && node !== document.body; i++) {
          const link = node.querySelector && node.querySelector('a[href*="/watch?v="], a[href*="/shorts/"]');
          if (link) {
            const href = link.getAttribute("href") || "";
            if (/(\/watch\?[^#]*v=|\/shorts\/[^/?#]+)/i.test(href)) {
              return new URL(href, window.location.origin).href;
            }
          }
          node = node.parentElement;
        }
      }
    } catch {
      // Fallback to current URL.
    }
    return cur;
  }

  function collectCandidates(clickedEl) {
    const pageTitle = (metaContent('meta[property="og:title"]') || document.title || "").trim();
    const ogImage = absoluteUrl(metaContent('meta[property="og:image"]'));
    const targetPageUrl = findPostPermalink(clickedEl);
    const candidates = [];
    const seen = new Set();

    function addFromMedia(v) {
      const isAudio = v.tagName === "AUDIO";
      const poster = isAudio ? ogImage : (absoluteUrl(v.getAttribute("poster")) || ogImage);
      const width = isAudio ? 0 : (v.videoWidth || 0);
      const height = isAudio ? 0 : (v.videoHeight || 0);
      const duration = Number.isFinite(v.duration) && v.duration > 0 ? v.duration : 0;
      const hasDRM = Boolean(v.mediaKeys);
      const urls = [];
      const src = absoluteUrl(v.currentSrc || v.getAttribute("src"));
      if (src) urls.push(src);
      for (const s of Array.from(v.querySelectorAll("source"))) {
        const u = absoluteUrl(s.getAttribute("src"));
        if (u) urls.push(u);
      }
      if (hasDRM && urls.length === 0) {
        candidates.push({
          url: targetPageUrl,
          title: pageTitle || "Midia protegida",
          poster,
          width,
          height,
          duration_sec: duration,
          drm_protected: true
        });
        return;
      }
      for (const u of urls) {
        if (seen.has(u)) continue;
        seen.add(u);
        const lower = u.toLowerCase();
        candidates.push({
          url: u,
          title: pageTitle,
          poster,
          width,
          height,
          duration_sec: duration,
          drm_protected: hasDRM,
          source_type: lower.includes(".m3u8") ? "hls" : lower.includes(".mpd") ? "dash" : "direct"
        });
      }
    }

    if (clickedEl && (clickedEl.tagName === "VIDEO" || clickedEl.tagName === "AUDIO")) {
      addFromMedia(clickedEl);
    }
    for (const v of querySelectorAllDeep(document, "video, audio")) {
      if (v !== clickedEl) addFromMedia(v);
    }
    try {
      const rawBuf = document.documentElement && document.documentElement.dataset && document.documentElement.dataset.siphonDetected;
      if (rawBuf) {
        const parsed = JSON.parse(rawBuf);
        if (Array.isArray(parsed)) {
          for (const d of parsed) {
            if (!d || !d.url || seen.has(d.url)) continue;
            seen.add(d.url);
            candidates.push({
              url: d.url,
              title: d.title || pageTitle,
              poster: ogImage,
              referer: d.referer || window.location.href,
              source_type: d.source_type || "direct",
              mime_type: d.mime_type || ""
            });
          }
        }
      }
    } catch {
      // Ignore malformed dataset buffer.
    }

    return {
      page_url: targetPageUrl,
      page_title: pageTitle,
      referer: window.location.href,
      user_agent: navigator.userAgent,
      candidates
    };
  }

  function pickBestSrcset(img) {
    const raw = (img.getAttribute("srcset") || "").trim();
    if (!raw) return absoluteUrl(img.currentSrc || img.getAttribute("src"));
    let bestUrl = absoluteUrl(img.currentSrc || img.getAttribute("src"));
    let bestScore = -1;
    for (const part of raw.split(",")) {
      const tokens = part.trim().split(/\s+/);
      const u = absoluteUrl(tokens[0]);
      if (!u) continue;
      let score = 1;
      const desc = tokens[1] || "";
      if (desc.endsWith("w")) score = parseFloat(desc) || 1;
      else if (desc.endsWith("x")) score = (parseFloat(desc) || 1) * 1000;
      if (score > bestScore) {
        bestScore = score;
        bestUrl = u;
      }
    }
    return bestUrl;
  }

  function upgradePinterestUrl(rawUrl) {
    if (!rawUrl) return "";
    let parsed;
    try {
      parsed = new URL(rawUrl);
    } catch {
      return "";
    }
    if (parsed.protocol !== "https:" && parsed.protocol !== "http:") return "";
    if (parsed.hostname.toLowerCase() !== "i.pinimg.com") return "";
    if (parsed.pathname.includes("/originals/")) return "";
    const upgradedPath = parsed.pathname.replace(/\/(236x|474x|564x|736x|1200x)\//, "/originals/");
    if (upgradedPath === parsed.pathname) return "";
    parsed.pathname = upgradedPath;
    return parsed.toString();
  }

  function currentHostname() {
    return String(window.location.hostname || "").toLowerCase();
  }

  function isOverlayAllowed() {
    if (!settings.extensionEnabled || !settings.overlayEnabled) return false;
    const host = currentHostname();
    if (host && Array.isArray(settings.disabledSites) && settings.disabledSites.includes(host)) {
      return false;
    }
    return true;
  }

  function getVisibleRect(el) {
    if (!el || !el.isConnected) return null;
    const base = el.getBoundingClientRect();
    let left = Math.max(0, base.left);
    let top = Math.max(0, base.top);
    let right = Math.min(window.innerWidth, base.right);
    let bottom = Math.min(window.innerHeight, base.bottom);

    let parent = el.parentElement;
    let depth = 0;
    while (parent && parent !== document.body && parent !== document.documentElement && depth < 12) {
      const style = window.getComputedStyle(parent);
      if (style.display === "none" || style.visibility === "hidden" || parseFloat(style.opacity || "1") <= 0.05) {
        return null;
      }
      if (parent.getAttribute("aria-hidden") === "true") {
        return null;
      }
      const ox = style.overflowX;
      const oy = style.overflowY;
      const clipsX = ox === "hidden" || ox === "clip" || ox === "auto" || ox === "scroll";
      const clipsY = oy === "hidden" || oy === "clip" || oy === "auto" || oy === "scroll";
      if (clipsX || clipsY) {
        const pr = parent.getBoundingClientRect();
        if (clipsX) {
          left = Math.max(left, pr.left);
          right = Math.min(right, pr.right);
        }
        if (clipsY) {
          top = Math.max(top, pr.top);
          bottom = Math.min(bottom, pr.bottom);
        }
      }
      parent = parent.parentElement;
      depth++;
    }

    const width = right - left;
    const height = bottom - top;
    if (width <= 0 || height <= 0) return null;
    return { left, top, right, bottom, width, height, raw: base };
  }

  function isOnTopAtPoint(el, x, y) {
    if (!document.elementsFromPoint) return true;
    const clampedX = Math.max(0, Math.min(window.innerWidth - 1, x));
    const clampedY = Math.max(0, Math.min(window.innerHeight - 1, y));
    const stack = document.elementsFromPoint(clampedX, clampedY);
    for (const node of stack) {
      if (node.hasAttribute && node.hasAttribute("data-videograb-overlay")) continue;
      if (node === el || el.contains(node)) return true;
      // Ignore transparent click-capture wrappers sitting directly over the image/video
      const st = window.getComputedStyle(node);
      if (parseFloat(st.opacity || "1") <= 0.05 || st.pointerEvents === "none") continue;
      if (node.tagName === "IMG" || node.tagName === "VIDEO" || node.tagName === "AUDIO") {
        return false;
      }
      // An opaque sibling element covers the media
      const bg = st.backgroundColor;
      if (bg && bg !== "transparent" && bg !== "rgba(0, 0, 0, 0)") {
        const m = bg.match(/rgba?\([^,]+,[^,]+,[^,]+,?\s*([0-9.]*)\)/);
        if (!m || m[1] === "" || parseFloat(m[1]) > 0.75) {
          return false;
        }
      }
    }
    return true;
  }

  function getImageVisibleRect(img) {
    if (!img || !img.isConnected) return null;
    if (img.getAttribute("aria-hidden") === "true") return null;
    const natW = img.naturalWidth || 0;
    const natH = img.naturalHeight || 0;
    if (natW < MIN_IMG_NATURAL || natH < 120) return null;
    const url = absoluteUrl(img.currentSrc || img.getAttribute("src"));
    if (!url) return null;
    const style = window.getComputedStyle(img);
    if (style.display === "none" || style.visibility === "hidden" || parseFloat(style.opacity || "1") <= 0.05) {
      return null;
    }
    const vis = getVisibleRect(img);
    if (!vis) return null;
    if (vis.raw.width < MIN_IMG_WIDTH || vis.raw.height < MIN_IMG_HEIGHT) return null;
    if (vis.width < MIN_IMG_VISIBLE_W || vis.height < MIN_IMG_VISIBLE_H) return null;
    const visCenterX = vis.left + vis.width / 2;
    const visCenterY = vis.top + vis.height / 2;
    if (!isOnTopAtPoint(img, visCenterX, visCenterY)) return null;
    return vis;
  }

  function isImageEligible(img) {
    return Boolean(getImageVisibleRect(img));
  }

  function isFeaturedImage(img) {
    if (!settings.overlayFeaturedImages) return false;
    const vis = getImageVisibleRect(img);
    if (!vis) return false;
    const natW = img.naturalWidth || 0;
    const natH = img.naturalHeight || 0;
    if (window.location.pathname.includes("/pin/") && vis.width >= 260 && vis.height >= 220) {
      return true;
    }
    return vis.width >= FEATURED_IMG_WIDTH && vis.height >= FEATURED_IMG_HEIGHT && natW >= FEATURED_IMG_NATURAL && natH >= 320;
  }

  function getAudioVisibleRect(audio) {
    if (!audio || !audio.isConnected) return null;
    if (!audio.hasAttribute("controls")) return null;
    const style = window.getComputedStyle(audio);
    if (style.display === "none" || style.visibility === "hidden" || parseFloat(style.opacity || "1") <= 0.05) {
      return null;
    }
    const vis = getVisibleRect(audio);
    if (!vis) return null;
    if (vis.raw.width < MIN_AUDIO_WIDTH || vis.raw.height < MIN_AUDIO_HEIGHT) return null;
    if (vis.width < MIN_AUDIO_WIDTH || vis.height < MIN_AUDIO_HEIGHT) return null;
    return vis;
  }

  function getVideoVisibleRect(video) {
    if (!video || !video.isConnected) return null;
    const style = window.getComputedStyle(video);
    if (style.display === "none" || style.visibility === "hidden" || parseFloat(style.opacity || "1") <= 0.05) {
      return null;
    }
    const vis = getVisibleRect(video);
    if (!vis) return null;
    if (vis.raw.width < MIN_WIDTH || vis.raw.height < MIN_HEIGHT) return null;
    if (vis.width < 160 || vis.height < 100) return null;
    return vis;
  }

  function createPanel(entry) {
    const panel = document.createElement("div");
    panel.className = entry.isYouTubeSlot ? "vg-panel vg-panel-dropdown" : "vg-panel";
    panel.setAttribute("role", "dialog");
    panel.setAttribute("aria-label", "Siphon opcoes de midia");

    const head = document.createElement("div");
    head.className = "vg-panel-head";

    const title = document.createElement("div");
    title.className = "vg-panel-title";
    title.innerHTML = `<svg width="16" height="16" viewBox="0 0 24 24" aria-hidden="true"><rect x="2" y="4" width="20" height="16" rx="4" fill="#f97316"/><path d="M10 8.5L16 12L10 15.5V8.5Z" fill="#111317"/></svg><span>Siphon</span>`;

    const actions = document.createElement("div");
    actions.className = "vg-head-actions";

    const host = currentHostname();
    if (host) {
      const muteBtn = document.createElement("button");
      muteBtn.type = "button";
      muteBtn.className = "vg-mute-btn";
      muteBtn.title = isEn() ? `Disable buttons on ${host}` : `Desativar botoes em ${host}`;
      muteBtn.textContent = isEn() ? "Hide on this site" : "Ocultar neste site";
      muteBtn.addEventListener("click", async (e) => {
        if (!e.isTrusted) return;
        await sendMessage({ type: "DISABLE_SITE", host, disabled: true });
        settings = {
          ...settings,
          disabledSites: Array.from(new Set([...(settings.disabledSites || []), host]))
        };
        clearAllEntries();
      });
      actions.appendChild(muteBtn);
    }

    const refreshBtn = document.createElement("button");
    refreshBtn.type = "button";
    refreshBtn.className = "vg-icon-btn";
    refreshBtn.title = "Recarregar videos";
    refreshBtn.setAttribute("aria-label", "Recarregar videos");
    refreshBtn.textContent = "↻";

    const closeBtn = document.createElement("button");
    closeBtn.type = "button";
    closeBtn.className = "vg-icon-btn";
    closeBtn.title = "Fechar";
    closeBtn.setAttribute("aria-label", "Fechar");
    closeBtn.textContent = "×";

    actions.append(refreshBtn, closeBtn);
    head.append(title, actions);

    const content = document.createElement("div");
    panel.append(head, content);

    panel.addEventListener("click", (e) => e.stopPropagation());
    panel.addEventListener("pointerdown", (e) => e.stopPropagation());

    closeBtn.addEventListener("click", (e) => {
      if (!e.isTrusted) return;
      closePanel();
    });
    refreshBtn.addEventListener("click", (e) => {
      if (!e.isTrusted) return;
      if (entry.kind === "image") {
        void loadImageForEntry(entry, content, true);
      } else {
        void loadVideosForEntry(entry, content, true);
      }
    });

    entry.panel = panel;
    entry.panelContent = content;
    if (entry.isYouTubeSlot) {
      // Mount dropdown on documentElement so page scroll reveals it naturally below the button
      // without covering the YouTube video player.
      if (!entry.dropdownHost) {
        const dHost = document.createElement("div");
        dHost.setAttribute("data-videograb-overlay", "true");
        dHost.setAttribute("data-videograb-dropdown", "true");
        const dShadow = dHost.attachShadow({ mode: "closed" });
        const dStyle = document.createElement("style");
        dStyle.textContent = OVERLAY_CSS;
        dShadow.appendChild(dStyle);
        document.documentElement.appendChild(dHost);
        entry.dropdownHost = dHost;
        entry.dropdownShadow = dShadow;
      }
      entry.dropdownShadow.appendChild(panel);
    } else {
      entry.shadow.appendChild(panel);
    }
    positionPanel(entry);
    if (entry.kind === "image") {
      void loadImageForEntry(entry, content, false);
    } else {
      void loadVideosForEntry(entry, content, false);
    }
  }

  function positionPanel(entry) {
    if (!entry.panel) return;
    const btnRect = entry.button.getBoundingClientRect();
    if (entry.isYouTubeSlot) {
      const panelWidth = Math.min(560, window.innerWidth - 24);
      let left = btnRect.left;
      if (left < 12) left = 12;
      if (left + panelWidth > window.innerWidth - 12) {
        left = Math.max(12, window.innerWidth - panelWidth - 12);
      }
      const docLeft = Math.round(window.scrollX + left);
      const docTop = Math.round(window.scrollY + btnRect.bottom + 10);
      entry.panel.style.position = "absolute";
      entry.panel.style.left = `${docLeft}px`;
      entry.panel.style.top = `${docTop}px`;
      entry.panel.style.width = `${Math.round(panelWidth)}px`;
      entry.panel.style.maxHeight = "440px";
      return;
    }

    const panelWidth = Math.min(340, window.innerWidth - 24);
    let left = btnRect.right - panelWidth;
    if (left < 12) left = 12;
    if (left + panelWidth > window.innerWidth - 12) {
      left = window.innerWidth - panelWidth - 12;
    }
    const maxBottom = window.innerHeight - 12;
    let top = btnRect.bottom + 8;
    if (top + 280 > maxBottom && btnRect.top > 300) {
      top = Math.max(12, btnRect.top - 300);
    }
    entry.panel.style.maxHeight = `${Math.round(Math.max(220, maxBottom - top))}px`;
    entry.panel.style.left = `${Math.round(left)}px`;
    entry.panel.style.top = `${Math.round(top)}px`;
  }

  function closePanel() {
    if (!openEntry) return;
    if (openEntry.panel) {
      openEntry.panel.remove();
      openEntry.panel = null;
      openEntry.panelContent = null;
    }
    if (openEntry.dropdownHost) {
      openEntry.dropdownHost.remove();
      openEntry.dropdownHost = null;
      openEntry.dropdownShadow = null;
    }
    openEntry = null;
  }

  function contextInvalidatedError() {
    return isEn()
      ? "Extension updated — reload this tab (F5) to reconnect."
      : "Extensao atualizada — recarregue esta aba (F5) para reconectar.";
  }

  function formatRuntimeError(rawMsg) {
    const s = String(rawMsg || "");
    if (!s || /extension context invalidated|reading 'sendMessage'|cannot read properties of undefined/i.test(s)) {
      return contextInvalidatedError();
    }
    return s;
  }

  function sendMessage(msg) {
    return new Promise((resolve) => {
      if (!isExtensionContextAlive()) {
        resolve({ ok: false, error: contextInvalidatedError() });
        return;
      }
      try {
        chrome.runtime.sendMessage(msg, (response) => {
          try {
            const lastErr = chrome.runtime && chrome.runtime.lastError;
            if (lastErr) {
              resolve({ ok: false, error: formatRuntimeError(lastErr.message) });
            } else {
              resolve(response || { ok: false, error: isEn() ? "No response from extension." : "Sem resposta da extensao." });
            }
          } catch (cbErr) {
            resolve({ ok: false, error: formatRuntimeError(cbErr && cbErr.message) });
          }
        });
      } catch (err) {
        resolve({ ok: false, error: formatRuntimeError(err && err.message) });
      }
    });
  }

  async function loadImageForEntry(entry, container, forceRefresh = false) {
    const imgEl = entry.el;
    const fallbackUrl = pickBestSrcset(imgEl) || absoluteUrl(imgEl.currentSrc || imgEl.getAttribute("src"));
    const upgradedUrl = upgradePinterestUrl(fallbackUrl);
    const primaryUrl = upgradedUrl || fallbackUrl;
    const title = (imgEl.getAttribute("alt") || document.title || "imagem").trim().slice(0, 120);
    const natW = imgEl.naturalWidth || 0;
    const natH = imgEl.naturalHeight || 0;

    container.innerHTML = "";
    const card = document.createElement("div");
    card.className = "vg-card";

    const thumbWrap = document.createElement("div");
    thumbWrap.className = "vg-thumb-wrap";
    thumbWrap.textContent = "Carregando previa...";

    const badge = document.createElement("span");
    badge.className = "vg-badge";
    badge.textContent = natW > 0 && natH > 0 ? `${natW}x${natH}` : "Imagem";
    thumbWrap.appendChild(badge);

    const cachedPreviewEntry = !forceRefresh ? imgPreviewCache.get(fallbackUrl) : null;
    const cachedPreview = cachedPreviewEntry && (Date.now() - cachedPreviewEntry.cachedAt <= CACHE_TTL_MS)
      ? cachedPreviewEntry.dataUrl
      : "";
    if (cachedPreview) {
      thumbWrap.textContent = "";
      const preview = document.createElement("img");
      preview.className = "vg-thumb-img vg-thumb-img-contain";
      preview.src = cachedPreview;
      preview.alt = title;
      thumbWrap.append(preview, badge);
    } else {
      sendMessage({ type: "API_IMAGE_PREVIEW", url: fallbackUrl }).then((res) => {
        if (res.ok && res.dataUrl) {
          setBoundedMap(imgPreviewCache, fallbackUrl, { dataUrl: res.dataUrl, cachedAt: Date.now() }, MAX_PREVIEW_CACHE);
        }
        if (!thumbWrap.isConnected) return;
        if (res.ok && res.dataUrl) {
          thumbWrap.textContent = "";
          const preview = document.createElement("img");
          preview.className = "vg-thumb-img vg-thumb-img-contain";
          preview.src = res.dataUrl;
          preview.alt = title;
          thumbWrap.append(preview, badge);
        } else {
          thumbWrap.textContent = "Sem previa";
          thumbWrap.appendChild(badge);
        }
      });
    }

    const body = document.createElement("div");
    body.className = "vg-card-body";

    const titleEl = document.createElement("p");
    titleEl.className = "vg-video-title";
    titleEl.textContent = title || "Imagem detectada";
    body.appendChild(titleEl);

    const meta = document.createElement("div");
    meta.className = "vg-meta";
    meta.textContent = upgradedUrl ? "Imagem · Versao original (Pinterest)" : "Imagem · Maior resolucao detectada";
    body.appendChild(meta);

    const selectWrap = document.createElement("div");
    const label = document.createElement("label");
    label.className = "vg-label";
    label.textContent = "Formato";
    const select = document.createElement("select");
    select.className = "vg-select";
    for (const [val, lbl] of [["original", "Original (sem conversao)"], ["png", "Converter para PNG"], ["jpg", "Converter para JPG"]]) {
      const opt = document.createElement("option");
      opt.value = val;
      opt.textContent = lbl;
      select.appendChild(opt);
    }
    selectWrap.append(label, select);
    body.appendChild(selectWrap);

    const statusLine = document.createElement("div");
    statusLine.className = "vg-meta";
    statusLine.hidden = true;
    body.appendChild(statusLine);

    const actions = document.createElement("div");
    actions.className = "vg-actions";
    const dlBtn = document.createElement("button");
    dlBtn.type = "button";
    dlBtn.className = "vg-btn vg-btn-primary";
    dlBtn.textContent = "Baixar imagem";

    dlBtn.addEventListener("click", async (e) => {
      if (!e.isTrusted) return;
      const chosenFormat = select.value === "png" || select.value === "jpg" ? select.value : "original";
      dlBtn.disabled = true;
      dlBtn.textContent = isEn() ? "Sending..." : "Preparando...";
      statusLine.hidden = true;
      if (settings.routeExtensionToDesktop !== false) {
        const queued = await sendMessage({
          type: "API_ENQUEUE_DESKTOP",
          payload: {
            url: primaryUrl,
            pageUrl: window.location.href,
            title,
            kind: "image",
            source: "extension"
          }
        });
        if (queued && queued.ok) {
          statusLine.hidden = false;
          statusLine.textContent = isEn()
            ? "Sent to Siphon Desktop accelerator."
            : "Enviado para o acelerador do Siphon Desktop.";
          dlBtn.disabled = false;
          dlBtn.textContent = isEn() ? "Send again" : "Enviar novamente";
          return;
        }
      }
      const res = await sendMessage({
        type: "API_PREPARE_IMAGE",
        payload: {
          url: primaryUrl,
          fallback_url: upgradedUrl ? fallbackUrl : "",
          title,
          format: chosenFormat,
          referer: window.location.href,
          user_agent: navigator.userAgent
        }
      });
      if (!res.ok || !res.data || !res.data.file_url) {
        statusLine.hidden = false;
        statusLine.textContent = `Erro: ${res.error || "Falha ao baixar imagem"}`;
        dlBtn.disabled = false;
        dlBtn.textContent = "Tentar novamente";
        return;
      }
      await sendMessage({
        type: "TRIGGER_DOWNLOAD",
        url: res.data.file_url,
        filename: res.data.filename || undefined
      });
      statusLine.hidden = false;
      statusLine.textContent = `Salvo em Downloads: ${res.data.filename}`;
      dlBtn.disabled = false;
      dlBtn.textContent = "Baixar novamente";
    });

    actions.appendChild(dlBtn);
    body.appendChild(actions);
    card.append(thumbWrap, body);
    container.appendChild(card);
  }

  function renderVideosInContainer(container, data) {
    const videos = (data && Array.isArray(data.videos)) ? data.videos : [];
    if (videos.length === 0) {
      const msg = (data && data.warning) || "Nenhum video detectado ainda. De play no video e clique em recarregar.";
      container.innerHTML = `<div class="vg-state">${escapeHtml(msg)}</div>`;
      return;
    }
    const list = document.createElement("div");
    list.className = "vg-list";
    for (const v of videos) {
      list.appendChild(createVideoCard(v));
    }
    container.innerHTML = "";
    container.appendChild(list);
  }

  function prewarmThumbs(data) {
    const videos = (data && Array.isArray(data.videos)) ? data.videos : [];
    for (const v of videos) {
      if (!v.thumbnail_url) continue;
      const existing = thumbCache.get(v.thumbnail_url);
      if (existing && Date.now() - existing.cachedAt <= CACHE_TTL_MS) continue;
      sendMessage({ type: "API_THUMB", thumbPath: v.thumbnail_url }).then((res) => {
        if (res.ok && res.dataUrl) {
          setBoundedMap(thumbCache, v.thumbnail_url, { dataUrl: res.dataUrl, cachedAt: Date.now() }, MAX_THUMB_CACHE);
        }
      });
    }
  }

  async function loadVideosForEntry(entry, container, forceRefresh = false) {
    pruneLocalCaches();
    const payload = collectCandidates(entry.el);
    const cacheKey = normUrl(payload.page_url);

    // 1. Instant local memory cache (0ms when reopening panel on same page).
    if (!forceRefresh && inspectCache.has(cacheKey)) {
      renderVideosInContainer(container, inspectCache.get(cacheKey).data);
      return;
    }

    // 2. Instant session cache in service worker (shared with popup & prefetch).
    if (!forceRefresh) {
      const cached = await sendMessage({ type: "GET_CACHED_INSPECT", pageUrl: cacheKey });
      if (cached && cached.ok && cached.data && Array.isArray(cached.data.videos) && cached.data.videos.length > 0) {
        inspectCache.set(cacheKey, { data: cached.data, cachedAt: Date.now() });
        prewarmThumbs(cached.data);
        renderVideosInContainer(container, cached.data);
        return;
      }
    }

    container.innerHTML = `<div class="vg-state" role="status">Identificando videos e qualidades disponiveis...</div>`;

    const health = await sendMessage({ type: "API_HEALTH" });
    if (!health.ok) {
      container.innerHTML = `<div class="vg-state vg-state-err" role="alert">Backend Go offline em <code>127.0.0.1:8787</code>.<br>Inicie com <code>.\\scripts\\start-backend.ps1</code></div>`;
      return;
    }

    const res = await sendMessage({ type: "API_INSPECT", payload, force: Boolean(forceRefresh) });
    if (!res.ok) {
      container.innerHTML = `<div class="vg-state vg-state-err" role="alert">${escapeHtml(res.error || "Erro ao inspecionar pagina.")}</div>`;
      return;
    }

    if (res.data && Array.isArray(res.data.videos) && res.data.videos.length > 0) {
      inspectCache.set(cacheKey, { data: res.data, cachedAt: Date.now() });
      prewarmThumbs(res.data);
    }
    renderVideosInContainer(container, res.data);
  }

  function scheduleBackgroundPrefetch(el) {
    if (!settings.extensionEnabled || !el) return;
    const payload = collectCandidates(el);
    const cacheKey = normUrl(payload.page_url);
    if (!cacheKey || prefetchedUrls.has(cacheKey) || inspectCache.has(cacheKey)) return;
    if (prefetchTimer) clearTimeout(prefetchTimer);
    prefetchTimer = setTimeout(async () => {
      prefetchTimer = null;
      if (!settings.extensionEnabled || prefetchedUrls.has(cacheKey)) return;
      prefetchedUrls.add(cacheKey);
      const cached = await sendMessage({ type: "GET_CACHED_INSPECT", pageUrl: cacheKey });
      if (cached && cached.ok && cached.data && Array.isArray(cached.data.videos) && cached.data.videos.length > 0) {
        inspectCache.set(cacheKey, { data: cached.data, cachedAt: Date.now() });
        prewarmThumbs(cached.data);
        return;
      }
      const res = await sendMessage({ type: "API_INSPECT", payload: collectCandidates(el), force: false });
      if (res && res.ok && res.data && Array.isArray(res.data.videos) && res.data.videos.length > 0) {
        inspectCache.set(cacheKey, { data: res.data, cachedAt: Date.now() });
        prewarmThumbs(res.data);
      } else {
        prefetchedUrls.delete(cacheKey);
      }
    }, 550);
  }

  function createVideoCard(video) {
    const card = document.createElement("div");
    card.className = "vg-card";

    const thumbWrap = document.createElement("div");
    thumbWrap.className = "vg-thumb-wrap";
    thumbWrap.textContent = "Carregando miniatura...";

    const cachedThumbEntry = video.thumbnail_url ? thumbCache.get(video.thumbnail_url) : null;
    const cachedThumbUrl = cachedThumbEntry && (Date.now() - cachedThumbEntry.cachedAt <= CACHE_TTL_MS)
      ? cachedThumbEntry.dataUrl
      : "";
    if (cachedThumbUrl) {
      thumbWrap.textContent = "";
      const img = document.createElement("img");
      img.className = "vg-thumb-img";
      img.src = cachedThumbUrl;
      img.alt = video.title || "Miniatura do video";
      thumbWrap.prepend(img);
    } else if (video.thumbnail_url) {
      sendMessage({ type: "API_THUMB", thumbPath: video.thumbnail_url }).then((res) => {
        if (res.ok && res.dataUrl) {
          setBoundedMap(thumbCache, video.thumbnail_url, { dataUrl: res.dataUrl, cachedAt: Date.now() }, MAX_THUMB_CACHE);
        }
        if (!thumbWrap.isConnected) return;
        if (res.ok && res.dataUrl) {
          thumbWrap.textContent = "";
          const img = document.createElement("img");
          img.className = "vg-thumb-img";
          img.src = res.dataUrl;
          img.alt = video.title || "Miniatura do video";
          thumbWrap.prepend(img);
          thumbWrap.appendChild(badge);
          if (durEl) thumbWrap.appendChild(durEl);
        } else {
          thumbWrap.textContent = "Sem miniatura";
          thumbWrap.appendChild(badge);
          if (durEl) thumbWrap.appendChild(durEl);
        }
      });
    } else {
      thumbWrap.textContent = "Sem miniatura";
    }

    const badge = document.createElement("span");
    badge.className = video.drm_protected ? "vg-badge vg-badge-drm" : "vg-badge";
    badge.textContent = video.best_resolution || "Melhor qualidade";
    thumbWrap.appendChild(badge);

    let durEl = null;
    const dur = formatDuration(video.duration_sec);
    if (dur) {
      durEl = document.createElement("span");
      durEl.className = "vg-duration";
      durEl.textContent = dur;
      thumbWrap.appendChild(durEl);
    }

    const body = document.createElement("div");
    body.className = "vg-card-body";

    const title = document.createElement("p");
    title.className = "vg-video-title";
    title.textContent = video.title || "Video detectado";
    body.appendChild(title);

    const meta = document.createElement("div");
    meta.className = "vg-meta";
    meta.textContent = `${formatSourceType(video.source_type)} · ${String(video.ext || "mp4").toUpperCase()}`;
    body.appendChild(meta);

    if (video.note) {
      const note = document.createElement("p");
      note.className = "vg-note";
      note.textContent = video.note;
      body.appendChild(note);
    }

    const selectWrap = document.createElement("div");
    const selectId = `vg-q-${video.id}`;
    const label = document.createElement("label");
    label.className = "vg-label";
    label.setAttribute("for", selectId);
    label.textContent = "Qualidade";

    const select = document.createElement("select");
    select.id = selectId;
    select.className = "vg-select";
    const qualities = Array.isArray(video.qualities) && video.qualities.length > 0
      ? video.qualities
      : [
          { id: "best", label: `Melhor qualidade (${video.best_resolution || "auto"})` },
          { id: "audio-mp3", label: "Audio MP3", audio_only: true },
          { id: "audio-wav", label: "Audio WAV (sem perda)", audio_only: true },
          { id: "audio-flac", label: "Audio FLAC (sem perda)", audio_only: true },
          { id: "audio-m4a", label: "Audio M4A", audio_only: true },
          { id: "audio-opus", label: "Audio OPUS", audio_only: true }
        ];

    for (const q of qualities) {
      const opt = document.createElement("option");
      opt.value = q.id;
      opt.textContent = q.label;
      select.appendChild(opt);
    }
    select.disabled = Boolean(video.drm_protected);
    selectWrap.append(label, select);

    const brWrap = document.createElement("div");
    const brId = `vg-br-${video.id}`;
    const brLabel = document.createElement("label");
    brLabel.className = "vg-label";
    brLabel.setAttribute("for", brId);
    brLabel.textContent = "Taxa de bits do audio (kbps)";
    const brSelect = document.createElement("select");
    brSelect.id = brId;
    brSelect.className = "vg-select";
    for (const [val, lbl] of [
      ["0", "Melhor disponivel (VBR)"],
      ["320", "320 kbps (maxima)"],
      ["256", "256 kbps (alta)"],
      ["192", "192 kbps (media)"],
      ["128", "128 kbps (padrao)"],
      ["96", "96 kbps (leve)"],
      ["64", "64 kbps (economica)"]
    ]) {
      const opt = document.createElement("option");
      opt.value = val;
      opt.textContent = lbl;
      brSelect.appendChild(opt);
    }
    const losslessNote = document.createElement("div");
    losslessNote.className = "vg-meta";
    losslessNote.textContent = "Formato sem perda (taxa automatica).";
    brWrap.append(brLabel, brSelect, losslessNote);

    const controlsRow = document.createElement("div");
    controlsRow.className = "vg-controls-row";
    controlsRow.append(selectWrap, brWrap);
    body.appendChild(controlsRow);

    function syncBr() {
      const q = select.value || "best";
      const isLossy = q === "audio-mp3" || q === "audio-m4a" || q === "audio-opus";
      const isLossless = q === "audio-wav" || q === "audio-flac";
      brWrap.hidden = !(isLossy || isLossless);
      brSelect.hidden = !isLossy;
      losslessNote.hidden = !isLossless;
    }
    select.addEventListener("change", syncBr);
    syncBr();

    const progress = document.createElement("div");
    progress.className = "vg-progress";
    progress.hidden = true;
    const track = document.createElement("div");
    track.className = "vg-track";
    const fill = document.createElement("div");
    fill.className = "vg-fill";
    track.appendChild(fill);
    const progRow = document.createElement("div");
    progRow.className = "vg-prog-row";
    const stageSpan = document.createElement("span");
    const statsSpan = document.createElement("span");
    progRow.append(stageSpan, statsSpan);
    progress.append(track, progRow);
    body.appendChild(progress);

    const actions = document.createElement("div");
    actions.className = "vg-actions";

    const dlBtn = document.createElement("button");
    dlBtn.type = "button";
    dlBtn.className = "vg-btn vg-btn-primary";
    dlBtn.textContent = video.drm_protected
      ? "DRM nao suportado"
      : video.is_playlist
        ? "Baixar playlist (.zip)"
        : video.is_audio_only
          ? "Baixar audio"
          : "Baixar";
    dlBtn.disabled = Boolean(video.drm_protected);

    const audioBtn = document.createElement("button");
    audioBtn.type = "button";
    audioBtn.className = "vg-btn vg-btn-secondary";
    audioBtn.textContent = "Audio MP3";
    audioBtn.hidden = Boolean(video.drm_protected || video.is_audio_only || video.is_playlist);

    const cancelBtn = document.createElement("button");
    cancelBtn.type = "button";
    cancelBtn.className = "vg-btn vg-btn-cancel";
    cancelBtn.textContent = "Cancelar";
    cancelBtn.hidden = true;

    actions.append(dlBtn, audioBtn, cancelBtn);
    body.appendChild(actions);

    let jobId = null;

    async function startOverlayDownload(forcedQuality) {
      const chosenQuality = forcedQuality || select.value || "best";
      dlBtn.disabled = true;
      audioBtn.disabled = true;
      dlBtn.textContent = "Iniciando...";
      progress.hidden = false;
      fill.style.width = "0%";
      stageSpan.textContent = isEn() ? "Queued" : "Na fila";
      statsSpan.textContent = "";

      if (settings.routeExtensionToDesktop !== false && (video.id || video.url || video.source_url || video.page_url || window.location.href)) {
        const isAudioChoice = chosenQuality.startsWith("audio-") || Boolean(video.is_audio_only);
        const kind = video.is_playlist ? "playlist" : (isAudioChoice ? "audio" : "video");
        const audioFormat = chosenQuality.startsWith("audio-") ? chosenQuality.slice(6) : "";
        const queued = await sendMessage({
          type: "API_ENQUEUE_DESKTOP",
          payload: {
            video_id: video.id || "",
            url: video.url || video.source_url || video.page_url || window.location.href,
            pageUrl: video.page_url || window.location.href,
            title: video.title || "",
            kind,
            quality: chosenQuality.startsWith("audio-") ? "best" : chosenQuality,
            audioFormat,
            audioBitrate: brSelect.value || "0",
            source: "extension"
          }
        });
        if (queued && queued.ok) {
          fill.style.width = "100%";
          stageSpan.textContent = isEn() ? "Sent to Siphon Desktop" : "Enviado ao Siphon Desktop";
          statsSpan.textContent = queued.data && queued.data.targetDir ? queued.data.targetDir : "";
          dlBtn.disabled = false;
          audioBtn.disabled = false;
          dlBtn.textContent = isEn() ? "Send again" : "Enviar novamente";
          return;
        }
      }

      const start = await sendMessage({
        type: "API_START_DOWNLOAD",
        video_id: video.id,
        quality: chosenQuality,
        audio_bitrate: brSelect.value || "0"
      });
      if (!start.ok || !start.data || !start.data.id) {
        if (start.error && start.error.toLowerCase().includes("not found")) {
          const k = normUrl(findPostPermalink(null));
          inspectCache.delete(k);
          prefetchedUrls.delete(k);
          void sendMessage({ type: "CLEAR_INSPECT_CACHE", pageUrl: k });
        }
        stageSpan.textContent = isEn() ? "Error:" : "Erro:";
        statsSpan.textContent = start.error || (isEn() ? "Failed to start" : "Falha ao iniciar");
        dlBtn.disabled = false;
        audioBtn.disabled = false;
        dlBtn.textContent = "Tentar novamente";
        return;
      }

      jobId = start.data.id;
      cancelBtn.hidden = false;
      audioBtn.hidden = true;
      dlBtn.textContent = "Baixando...";
      pollJob(jobId, { fill, stageSpan, statsSpan, dlBtn, cancelBtn }, () => {
        jobId = null;
        audioBtn.disabled = false;
        audioBtn.hidden = Boolean(video.drm_protected || video.is_audio_only || video.is_playlist);
      });
    }

    dlBtn.addEventListener("click", (e) => {
      if (!e.isTrusted) return;
      void startOverlayDownload(null);
    });
    audioBtn.addEventListener("click", (e) => {
      if (!e.isTrusted) return;
      void startOverlayDownload("audio-mp3");
    });

    cancelBtn.addEventListener("click", async (e) => {
      if (!e.isTrusted || !jobId) return;
      cancelBtn.disabled = true;
      await sendMessage({ type: "API_CANCEL_DOWNLOAD", jobId });
      cancelBtn.disabled = false;
    });

    card.append(thumbWrap, body);
    return card;
  }

  function pollJob(jobId, ui, onDone) {
    const prev = activePolls.get(jobId);
    if (prev) clearTimeout(prev);

    const tick = async () => {
      const res = await sendMessage({ type: "API_GET_DOWNLOAD", jobId });
      if (!res.ok || !res.data) {
        activePolls.delete(jobId);
        ui.stageSpan.textContent = "Conexao perdida";
        ui.dlBtn.disabled = false;
        ui.dlBtn.textContent = "Tentar novamente";
        ui.cancelBtn.hidden = true;
        onDone();
        return;
      }

      const snap = res.data;
      const pct = Math.max(0, Math.min(100, Number(snap.percent) || 0));
      ui.fill.style.width = `${pct}%`;

      if (snap.stage === "queued") {
        ui.stageSpan.textContent = "Na fila";
        ui.statsSpan.textContent = "";
      } else if (snap.stage === "downloading") {
        const itemLabel = snap.is_playlist && snap.item_index > 0 && snap.item_total > 0
          ? `Item ${snap.item_index}/${snap.item_total} · `
          : "";
        ui.stageSpan.textContent = `${itemLabel}Baixando ${pct.toFixed(0)}%`;
        ui.statsSpan.textContent = [snap.speed, snap.eta ? `ETA ${snap.eta}` : ""].filter(Boolean).join(" · ");
      } else if (snap.stage === "merging") {
        ui.stageSpan.textContent = "Processando audio/video";
        ui.statsSpan.textContent = `${pct.toFixed(0)}%`;
      } else if (snap.stage === "zipping") {
        ui.stageSpan.textContent = "Compactando playlist (.zip)";
        ui.statsSpan.textContent = "98%";
      } else if (snap.stage === "ready") {
        activePolls.delete(jobId);
        ui.fill.style.width = "100%";
        ui.stageSpan.textContent = "Salvo em Downloads";
        ui.statsSpan.textContent = snap.filename || "";
        ui.dlBtn.disabled = false;
        ui.dlBtn.textContent = "Baixar novamente";
        ui.cancelBtn.hidden = true;
        onDone();
        await sendMessage({
          type: "TRIGGER_DOWNLOAD",
          url: snap.file_url,
          filename: snap.filename || undefined
        });
        return;
      } else if (snap.stage === "cancelled") {
        activePolls.delete(jobId);
        ui.stageSpan.textContent = "Cancelado";
        ui.statsSpan.textContent = "";
        ui.dlBtn.disabled = false;
        ui.dlBtn.textContent = "Baixar";
        ui.cancelBtn.hidden = true;
        onDone();
        return;
      } else if (snap.stage === "error") {
        activePolls.delete(jobId);
        ui.stageSpan.textContent = isEn() ? "Error:" : "Erro:";
        ui.statsSpan.textContent = snap.error || (isEn() ? "Download failed" : "Falha no download");
        ui.dlBtn.disabled = false;
        ui.dlBtn.textContent = "Tentar novamente";
        ui.cancelBtn.hidden = true;
        onDone();
        return;
      }

      const timer = setTimeout(tick, 600);
      activePolls.set(jobId, timer);
    };

    const timer = setTimeout(tick, 250);
    activePolls.set(jobId, timer);
  }

  function escapeHtml(text) {
    const div = document.createElement("div");
    div.textContent = String(text || "");
    return div.innerHTML;
  }

  function ensureEntry(el, kind) {
    if (entries.has(el)) return entries.get(el);

    const host = document.createElement("div");
    host.setAttribute("data-videograb-overlay", "true");
    const shadow = host.attachShadow({ mode: "closed" });

    const style = document.createElement("style");
    style.textContent = OVERLAY_CSS;

    const wrap = document.createElement("div");
    wrap.className = "vg-wrap";

    const btn = document.createElement("button");
    btn.type = "button";
    btn.className = "vg-trigger";
    const ariaLabel = kind === "image"
      ? (isEn() ? "Download high-res image with Siphon" : "Baixar imagem em alta qualidade com Siphon")
      : kind === "audio"
        ? (isEn() ? "Download audio with Siphon" : "Baixar audio com Siphon")
        : (isEn() ? "Download video with Siphon" : "Baixar video com Siphon");
    const labelText = kind === "image"
      ? (isEn() ? "Download image" : "Baixar imagem")
      : kind === "audio"
        ? (isEn() ? "Download audio" : "Baixar audio")
        : (isEn() ? "Download video" : "Baixar video");
    btn.setAttribute("aria-label", ariaLabel);
    const iconSvg = kind === "image"
      ? `<svg class="vg-dot" viewBox="0 0 24 24" aria-hidden="true"><rect x="2" y="4" width="20" height="16" rx="4" fill="#f97316"/><circle cx="9" cy="10" r="2" fill="#111317"/><path d="M5.5 17L10.5 12L14 15.5L16.5 13L19.5 17H5.5Z" fill="#111317"/></svg>`
      : kind === "audio"
        ? `<svg class="vg-dot" viewBox="0 0 24 24" aria-hidden="true"><rect x="2" y="4" width="20" height="16" rx="4" fill="#f97316"/><path d="M10 15.5a2 2 0 1 1-1.5-1.93V9.5l6.5-1.5v5.5a2 2 0 1 1-1.5-1.93V9.7l-3.5.8v5z" fill="#111317"/></svg>`
        : `<svg class="vg-dot" viewBox="0 0 24 24" aria-hidden="true"><rect x="2" y="4" width="20" height="16" rx="4" fill="#f97316"/><path d="M10 8.5L16 12L10 15.5V8.5Z" fill="#111317"/></svg>`;
    btn.innerHTML = `${iconSvg}<span>${labelText}</span>`;

    wrap.appendChild(btn);
    shadow.append(style, wrap);
    document.documentElement.appendChild(host);

    const entry = { el, kind, host, shadow, wrap, button: btn, panel: null, panelContent: null };

    btn.addEventListener("pointerdown", (e) => {
      e.stopPropagation();
    });
    btn.addEventListener("click", (e) => {
      if (!e.isTrusted) return;
      e.preventDefault();
      e.stopPropagation();
      if (openEntry === entry) {
        closePanel();
        return;
      }
      closePanel();
      openEntry = entry;
      createPanel(entry);
    });

    entries.set(el, entry);
    return entry;
  }

  function removeEntry(el) {
    const entry = entries.get(el);
    if (!entry) return;
    if (openEntry === entry) closePanel();
    entry.host.remove();
    entries.delete(el);
  }

  let ytEntry = null;

  function isYouTubeWatchPage() {
    const host = currentHostname();
    if (host !== "youtube.com" && host !== "www.youtube.com" && host !== "m.youtube.com") {
      return false;
    }
    return window.location.pathname === "/watch";
  }

  function findYouTubeBellAnchor() {
    const subscribe = document.querySelector("ytd-watch-metadata #subscribe-button") ||
      document.querySelector("ytd-video-owner-renderer #subscribe-button");
    if (subscribe && subscribe.parentElement) {
      return { parent: subscribe.parentElement, after: subscribe };
    }
    const owner = document.querySelector("ytd-watch-metadata #owner") ||
      document.querySelector("ytd-video-owner-renderer");
    if (owner) {
      return { parent: owner, after: null };
    }
    return null;
  }

  function removeYouTubeEntry() {
    if (!ytEntry) return;
    if (openEntry === ytEntry) closePanel();
    ytEntry.host.remove();
    ytEntry = null;
  }

  function syncYouTubeButton(videos) {
    if (!isYouTubeWatchPage() || (!settings.overlayVideo && !settings.overlayAudio)) {
      removeYouTubeEntry();
      return;
    }
    const anchor = findYouTubeBellAnchor();
    if (!anchor) return;

    const mainVideo = videos.find((v) => v.closest && v.closest("#movie_player")) || videos[0] || document.querySelector("video");

    if (!ytEntry) {
      const host = document.createElement("div");
      host.setAttribute("data-videograb-overlay", "true");
      host.setAttribute("data-videograb-yt-slot", "true");
      host.style.display = "inline-flex";
      host.style.alignItems = "center";
      host.style.flexShrink = "0";
      host.style.marginLeft = "8px";
      host.style.verticalAlign = "middle";

      const shadow = host.attachShadow({ mode: "closed" });
      const style = document.createElement("style");
      style.textContent = OVERLAY_CSS;

      const wrap = document.createElement("div");
      wrap.className = "vg-yt-wrap";

      const btn = document.createElement("button");
      btn.type = "button";
      btn.className = "vg-yt-trigger";
      btn.title = "Baixar video ou audio com Siphon";
      btn.setAttribute("aria-label", "Baixar video ou audio com Siphon");
      btn.innerHTML = `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"/><polyline points="7 10 12 15 17 10"/><line x1="12" y1="15" x2="12" y2="3"/></svg>`;

      wrap.appendChild(btn);
      shadow.append(style, wrap);

      ytEntry = {
        el: mainVideo || document.documentElement,
        kind: "video",
        isYouTubeSlot: true,
        host,
        shadow,
        wrap,
        button: btn,
        panel: null,
        panelContent: null
      };

      btn.addEventListener("pointerdown", (e) => e.stopPropagation());
      btn.addEventListener("click", (e) => {
        if (!e.isTrusted) return;
        e.preventDefault();
        e.stopPropagation();
        if (openEntry === ytEntry) {
          closePanel();
          return;
        }
        closePanel();
        openEntry = ytEntry;
        createPanel(ytEntry);
      });
    } else if (mainVideo) {
      ytEntry.el = mainVideo;
    }

    const needInsert = !ytEntry.host.isConnected || ytEntry.host.parentElement !== anchor.parent;
    if (needInsert) {
      if (anchor.after && anchor.after.nextSibling) {
        anchor.parent.insertBefore(ytEntry.host, anchor.after.nextSibling);
      } else if (anchor.after) {
        anchor.parent.appendChild(ytEntry.host);
      } else {
        anchor.parent.appendChild(ytEntry.host);
      }
    }

    if (openEntry === ytEntry && ytEntry.panel) {
      positionPanel(ytEntry);
    }
    if (mainVideo) {
      scheduleBackgroundPrefetch(mainVideo);
    }
  }

  function clearAllEntries() {
    closePanel();
    removeYouTubeEntry();
    hoveredImage = null;
    for (const entry of Array.from(entries.values())) {
      entry.host.remove();
    }
    entries.clear();
  }

  function hasButtonCollision(box, placedBoxes) {
    for (const other of placedBoxes) {
      const overlapX = box.left < other.right + 6 && box.right + 6 > other.left;
      const overlapY = box.top < other.bottom + 6 && box.bottom + 6 > other.top;
      if (overlapX && overlapY) return true;
    }
    return false;
  }

  const BLOCKED_IFRAME_HOST_RE = /(googlesyndication|doubleclick|googletagmanager|adservice|adnxs|taboola|outbrain|mgid|recaptcha|hcaptcha|turnstile|challenges\.cloudflare|disqus|facebook\.com\/plugins|accounts\.google|stripe\.com|paypal\.com|twitter\.com\/widgets|platform\.twitter)/i;

  function isEligiblePlayerIframe(iframe) {
    if (!iframe || !iframe.isConnected) return false;
    const rawSrc = (iframe.getAttribute("src") || iframe.getAttribute("data-src") || "").trim();
    const allow = (iframe.getAttribute("allow") || "").toLowerCase();
    const title = (iframe.getAttribute("title") || "").toLowerCase();
    const idCls = `${iframe.id || ""} ${iframe.className || ""}`.toLowerCase();
    if (rawSrc && BLOCKED_IFRAME_HOST_RE.test(rawSrc)) return false;
    if (/captcha|turnstile|adsense|banner|comment|disqus|chat|widget/i.test(`${title} ${idCls}`)) return false;

    const r = iframe.getBoundingClientRect();
    if (r.width < 320 || r.height < 180) return false;
    if (r.bottom <= 0 || r.top >= window.innerHeight || r.right <= 0 || r.left >= window.innerWidth) return false;

    // Require strong video/player hints OR a prominent 16:9-ish media frame.
    const hasPlayerHint =
      iframe.hasAttribute("allowfullscreen") ||
      allow.includes("fullscreen") ||
      allow.includes("autoplay") ||
      allow.includes("encrypted-media") ||
      /player|video|embed|stream|watch|episode|anime|film|movie|vimeo|youtube|dailymotion|ok\.ru|jwplayer|vidcloud|filemoon|dood|mixdrop/i.test(`${rawSrc} ${title} ${idCls}`);
    const ratio = r.width / Math.max(1, r.height);
    return hasPlayerHint || (r.width >= 480 && ratio >= 1.2 && ratio <= 2.4);
  }

  function syncOverlays() {
    rafPending = false;
    if (normUrl(window.location.href) !== normUrl(lastUrl)) {
      lastUrl = window.location.href;
      hoveredImage = null;
      closePanel();
    }

    if (!isOverlayAllowed()) {
      clearAllEntries();
      return;
    }

    const videos = settings.overlayVideo ? querySelectorAllDeep(document, "video") : [];
    const audios = settings.overlayAudio ? querySelectorAllDeep(document, "audio") : [];
    const onYouTubeWatch = isYouTubeWatchPage();
    if (onYouTubeWatch) {
      syncYouTubeButton(videos);
    } else {
      removeYouTubeEntry();
    }
    const activeImages = new Set();

    // Only keep an image button on hover (unless user explicitly opted into featured images).
    if (settings.overlayImages && hoveredImage && hoveredImage.isConnected && isImageEligible(hoveredImage)) {
      activeImages.add(hoveredImage);
    } else if (settings.overlayFeaturedImages) {
      // Strictly pick at most 1 largest featured image so feeds never get spammed.
      let bestImg = null;
      let bestArea = 0;
      for (const img of Array.from(document.querySelectorAll("img"))) {
        if (!isFeaturedImage(img)) continue;
        const vis = getImageVisibleRect(img);
        if (!vis) continue;
        const area = vis.width * vis.height;
        if (area > bestArea) {
          bestArea = area;
          bestImg = img;
        }
      }
      if (bestImg) activeImages.add(bestImg);
    }

    if (openEntry && openEntry.kind === "image" && openEntry.el.isConnected && settings.overlayImages) {
      activeImages.add(openEntry.el);
    }

    const iframes = (!onYouTubeWatch && settings.overlayVideo && videos.length === 0)
      ? Array.from(document.querySelectorAll("iframe")).filter(isEligiblePlayerIframe)
      : [];

    const videoSet = new Set(onYouTubeWatch ? [] : [...videos, ...iframes]);
    const audioSet = new Set(audios);
    for (const [el, entry] of Array.from(entries.entries())) {
      if (entry.kind === "video" && !videoSet.has(el)) {
        removeEntry(el);
      } else if (entry.kind === "audio" && !audioSet.has(el)) {
        removeEntry(el);
      } else if (entry.kind === "image" && !activeImages.has(el)) {
        removeEntry(el);
      }
    }

    const placedBoxes = [];
    let firstMediaEl = null;

    if (!onYouTubeWatch) {
      for (const v of videos) {
        const vis = getVideoVisibleRect(v);
        if (!vis) {
          removeEntry(v);
          continue;
        }
        if (!firstMediaEl) firstMediaEl = v;
        placeEntry(v, "video", vis, placedBoxes);
      }
      for (const f of iframes) {
        const r = f.getBoundingClientRect();
        const vis = {
          left: Math.max(0, r.left),
          top: Math.max(0, r.top),
          right: Math.min(window.innerWidth, r.right),
          bottom: Math.min(window.innerHeight, r.bottom),
          width: Math.min(window.innerWidth, r.right) - Math.max(0, r.left),
          height: Math.min(window.innerHeight, r.bottom) - Math.max(0, r.top)
        };
        if (vis.width < 220 || vis.height < 140) {
          removeEntry(f);
          continue;
        }
        if (!firstMediaEl) firstMediaEl = f;
        placeEntry(f, "video", vis, placedBoxes);
      }
    }

    for (const a of audios) {
      const vis = getAudioVisibleRect(a);
      if (!vis) {
        removeEntry(a);
        continue;
      }
      if (!firstMediaEl) firstMediaEl = a;
      placeEntry(a, "audio", vis, placedBoxes);
    }

    if (firstMediaEl) {
      scheduleBackgroundPrefetch(firstMediaEl);
    }

    for (const img of activeImages) {
      const vis = getImageVisibleRect(img);
      if (!vis) {
        if (!openEntry || openEntry.el !== img) {
          removeEntry(img);
        }
        continue;
      }
      placeEntry(img, "image", vis, placedBoxes);
    }
  }

  function placeEntry(el, kind, visRect, placedBoxes) {
    // Anchor strictly inside the clipped visible rectangle of the media element.
    // On full-viewport custom players (e.g. animefire.one), shift down 56px so we never cover
    // the player's top-right volume/settings/fullscreen controls.
    const isFullViewportPlayer =
      kind === "video" &&
      visRect.width >= window.innerWidth * 0.85 &&
      visRect.height >= window.innerHeight * 0.75 &&
      visRect.top <= 24;
    const topOffset = isFullViewportPlayer ? 56 : INSET;
    const top = Math.round(visRect.top + topOffset);
    const rightEdge = Math.round(visRect.right - INSET);
    const leftEdge = rightEdge - EST_BTN_W;
    const rightCss = Math.max(8, window.innerWidth - rightEdge);

    // Ensure the button fits within the visible media box and never floats off in empty space.
    if (leftEdge < visRect.left - 8 || top + EST_BTN_H > visRect.bottom + 8) {
      if (!openEntry || openEntry.el !== el) {
        removeEntry(el);
      }
      return;
    }

    const btnBox = { left: leftEdge, top, right: rightEdge, bottom: top + EST_BTN_H };
    if ((!openEntry || openEntry.el !== el) && hasButtonCollision(btnBox, placedBoxes)) {
      removeEntry(el);
      return;
    }

    const entry = ensureEntry(el, kind);
    entry.wrap.style.display = "block";
    entry.wrap.style.top = `${top}px`;
    entry.wrap.style.right = `${rightCss}px`;
    placedBoxes.push(btnBox);

    if (openEntry === entry && entry.panel) {
      positionPanel(entry);
    }
  }

  let lastPointerHitTestAt = 0;
  document.addEventListener("pointermove", (e) => {
    if (!e.isTrusted) return;
    if (document.hidden || !isOverlayAllowed() || !settings.overlayImages) {
      if (hoveredImage) {
        hoveredImage = null;
        scheduleSync();
      }
      return;
    }
    const now = performance.now();
    if (now - lastPointerHitTestAt < 80) return;
    lastPointerHitTestAt = now;
    const target = e.target;
    if (openEntry && e.composedPath) {
      const path = e.composedPath();
      if (path.includes(openEntry.host) || (openEntry.dropdownHost && path.includes(openEntry.dropdownHost))) {
        return;
      }
    }
    let foundImg = null;
    if (target && target.tagName === "IMG") {
      foundImg = target;
    } else if (document.elementsFromPoint) {
      const stack = document.elementsFromPoint(e.clientX, e.clientY);
      for (const el of stack) {
        if (el.hasAttribute && el.hasAttribute("data-videograb-overlay")) return;
        if (el.tagName === "IMG" && getImageVisibleRect(el)) {
          foundImg = el;
          break;
        }
      }
    }
    if (foundImg) {
      const vis = getImageVisibleRect(foundImg);
      const inside = vis && e.clientX >= vis.left && e.clientX <= vis.right && e.clientY >= vis.top && e.clientY <= vis.bottom;
      if (!inside) foundImg = null;
    }
    if (foundImg !== hoveredImage) {
      hoveredImage = foundImg;
      scheduleSync();
    }
  }, { passive: true, capture: true });

  let syncIntervalId = null;
  let observer = null;
  function stopMainWatchers() {
    if (syncIntervalId !== null) {
      clearInterval(syncIntervalId);
      syncIntervalId = null;
    }
    if (observer) {
      observer.disconnect();
      observer = null;
    }
  }

  let mutationSyncTimer = null;
  function scheduleMutationSync() {
    if (!isExtensionContextAlive()) {
      stopMainWatchers();
      return;
    }
    if (document.hidden || mutationSyncTimer !== null) return;
    mutationSyncTimer = setTimeout(() => {
      mutationSyncTimer = null;
      scheduleSync();
    }, 150);
  }

  function scheduleSync() {
    if (!isExtensionContextAlive()) {
      stopMainWatchers();
      return;
    }
    if (document.hidden || rafPending) return;
    rafPending = true;
    requestAnimationFrame(syncOverlays);
  }

  document.addEventListener("keydown", (e) => {
    if (e.key === "Escape" && openEntry) {
      closePanel();
    }
  });

  document.addEventListener("click", (e) => {
    if (!openEntry) return;
    if (e.composedPath) {
      const path = e.composedPath();
      if (path.includes(openEntry.host) || (openEntry.dropdownHost && path.includes(openEntry.dropdownHost))) {
        return;
      }
    }
    closePanel();
  });

  window.addEventListener("scroll", scheduleSync, { passive: true, capture: true });
  window.addEventListener("resize", scheduleSync, { passive: true });

  observer = new MutationObserver(scheduleMutationSync);
  observer.observe(document.documentElement, { childList: true, subtree: true, attributes: true, attributeFilter: ["src"] });

  if (typeof chrome !== "undefined" && chrome.storage && chrome.storage.onChanged) {
    chrome.storage.onChanged.addListener((changes) => {
      if (changes[SETTINGS_KEY]) {
        const next = changes[SETTINGS_KEY].newValue;
        settings = { ...DEFAULT_SETTINGS, ...(next && typeof next === "object" ? next : {}) };
        if (!isOverlayAllowed()) {
          clearAllEntries();
        } else {
          scheduleSync();
        }
      }
    });
  }

  // Auto-refresh an open empty/warning panel the moment a live stream is captured (e.g. after pressing Play).
  if (typeof chrome !== "undefined" && chrome.runtime && chrome.runtime.onMessage) {
    chrome.runtime.onMessage.addListener((msg) => {
      if (msg && msg.type === "CANDIDATE_CAPTURED" && openEntry && openEntry.kind === "video" && openEntry.panelContent) {
        const key = normUrl(findPostPermalink(openEntry.el));
        const cached = inspectCache.get(key);
        if (!cached || !cached.data || !Array.isArray(cached.data.videos) || cached.data.videos.length === 0) {
          void loadVideosForEntry(openEntry, openEntry.panelContent, true);
        }
      }
    });
  }

  sendMessage({ type: "GET_SETTINGS" }).then((res) => {
    if (res && res.settings) {
      settings = { ...DEFAULT_SETTINGS, ...res.settings };
    }
    scheduleSync();
  });

  syncIntervalId = setInterval(() => {
    if (!isExtensionContextAlive()) {
      stopMainWatchers();
      return;
    }
    if (!document.hidden) scheduleSync();
  }, 3000);
})();
