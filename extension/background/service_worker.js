const MAX_CANDIDATES_PER_TAB = 40;
const STORAGE_PREFIX = "tab_media_";
const URL_CACHE_KEY = "url_inspect_cache";
const INSPECT_TTL_MS = 10 * 60 * 1000; // 10 minutes
const MAX_CACHED_URLS = 25;
const SETTINGS_KEY = "siphon_settings";
const inFlightInspects = new Map();
const lastTabUrls = new Map();
const DEFAULT_SETTINGS = {
  language: "pt-BR",
  extensionEnabled: true,
  routeExtensionToDesktop: true,
  disabledSites: [],
  overlayEnabled: true,
  overlayVideo: true,
  overlayAudio: true,
  overlayImages: true,
  overlayFeaturedImages: false,
  updatedAt: 0
};
let cachedSettings = { ...DEFAULT_SETTINGS };

function normalizeSettings(raw) {
  const src = raw && typeof raw === "object" ? raw : {};
  const disabledSites = Array.isArray(src.disabledSites)
    ? Array.from(new Set(src.disabledSites.map((h) => String(h || "").trim().toLowerCase()).filter(Boolean)))
    : [];
  const rawLang = String(src.language || "pt-BR").toLowerCase();
  const language = rawLang === "en" || rawLang.startsWith("en-") ? "en" : "pt-BR";
  return {
    language,
    extensionEnabled: src.extensionEnabled !== false,
    routeExtensionToDesktop: src.routeExtensionToDesktop !== false,
    disabledSites,
    overlayEnabled: src.overlayEnabled !== false,
    overlayVideo: src.overlayVideo !== false,
    overlayAudio: src.overlayAudio !== false,
    overlayImages: src.overlayImages !== false,
    overlayFeaturedImages: Boolean(src.overlayFeaturedImages),
    updatedAt: Number(src.updatedAt) || 0
  };
}

function getSettingsStore() {
  return chrome.storage && chrome.storage.sync ? chrome.storage.sync : chrome.storage.local;
}

async function loadSettings() {
  try {
    const store = getSettingsStore();
    const data = await store.get(SETTINGS_KEY);
    cachedSettings = normalizeSettings(data[SETTINGS_KEY]);
  } catch {
    cachedSettings = { ...DEFAULT_SETTINGS };
  }
  updateActionBadge(cachedSettings);
  return cachedSettings;
}

async function pushSettingsToBackend(settings) {
  try {
    // nosemgrep: typescript.react.security.react-insecure-request.react-insecure-request -- local loopback backend only
    await fetch(`${API_BASE}/api/v1/settings`, {
      method: "PUT",
      headers: { "Content-Type": "application/json", "X-Siphon-Client": "extension" },
      body: JSON.stringify(settings)
    });
  } catch {
    // Offline backend is fine; chrome.storage keeps local settings.
  }
}

async function pullSettingsFromBackend() {
  try {
    // nosemgrep: typescript.react.security.react-insecure-request.react-insecure-request -- local loopback backend only
    const res = await fetch(`${API_BASE}/api/v1/settings`, {
      headers: { "X-Siphon-Client": "extension" }
    });
    if (!res.ok) return;
    const remote = normalizeSettings(await res.json());
    if (remote.updatedAt > (cachedSettings.updatedAt || 0)) {
      const store = getSettingsStore();
      await store.set({ [SETTINGS_KEY]: remote });
      cachedSettings = remote;
      updateActionBadge(remote);
    }
  } catch {
    // Backend may not be running yet.
  }
}

async function pingBackendHealth() {
  try {
    // nosemgrep: typescript.react.security.react-insecure-request.react-insecure-request -- local loopback backend only
    const res = await fetch(`${API_BASE}/api/v1/health`, {
      headers: { "X-Siphon-Client": "extension" }
    });
    return Boolean(res && res.ok);
  } catch {
    // Ignore when desktop app/backend is closed.
    return false;
  }
}

async function saveSettings(patch) {
  const current = await loadSettings();
  const next = normalizeSettings({ ...current, ...(patch || {}), updatedAt: Date.now() });
  const store = getSettingsStore();
  await store.set({ [SETTINGS_KEY]: next });
  cachedSettings = next;
  updateActionBadge(next);
  void pushSettingsToBackend(next);
  return next;
}

setInterval(async () => {
  const alive = await pingBackendHealth();
  if (alive) {
    await pullSettingsFromBackend();
  }
}, 25000);

function updateActionBadge(settings) {
  if (!chrome.action || !chrome.action.setBadgeText) return;
  if (!settings.extensionEnabled) {
    void chrome.action.setBadgeText({ text: "OFF" });
    if (chrome.action.setBadgeBackgroundColor) {
      void chrome.action.setBadgeBackgroundColor({ color: "#4b5563" });
    }
  } else {
    void chrome.action.setBadgeText({ text: "" });
  }
}

void loadSettings();
if (chrome.runtime.onInstalled) {
  chrome.runtime.onInstalled.addListener(() => {
    void loadSettings();
  });
}
if (chrome.runtime.onStartup) {
  chrome.runtime.onStartup.addListener(() => {
    void loadSettings();
  });
}
if (chrome.storage && chrome.storage.onChanged) {
  chrome.storage.onChanged.addListener((changes) => {
    if (changes[SETTINGS_KEY]) {
      cachedSettings = normalizeSettings(changes[SETTINGS_KEY].newValue);
      updateActionBadge(cachedSettings);
    }
  });
}
const IGNORED_EXTENSIONS = [
  ".ts",
  ".m4s",
  ".cmfv",
  ".cmfa",
  ".key",
  ".vtt",
  ".srt",
  ".jpg",
  ".jpeg",
  ".png",
  ".webp",
  ".gif",
  ".svg",
  ".css",
  ".js",
  ".woff",
  ".woff2"
];

function stripQuery(rawUrl) {
  const idx = rawUrl.search(/[?#]/);
  return idx >= 0 ? rawUrl.slice(0, idx) : rawUrl;
}

const AUDIO_EXTENSIONS = [".mp3", ".wav", ".flac", ".m4a", ".ogg", ".opus", ".aac"];
const VIDEO_EXTENSIONS = [".mp4", ".webm", ".mov", ".m4v"];
const MIN_RANGE_MEDIA_BYTES = 512 * 1024;
const requestReferers = new Map();

function rememberReferer(requestId, referer) {
  if (!requestId || !referer) return;
  if (requestReferers.size > 300) {
    const firstKey = requestReferers.keys().next().value;
    if (firstKey !== undefined) requestReferers.delete(firstKey);
  }
  requestReferers.set(requestId, referer);
}

function parseContentRangeTotal(header) {
  if (!header) return 0;
  const slash = String(header).lastIndexOf("/");
  if (slash < 0) return 0;
  const total = parseInt(String(header).slice(slash + 1).trim(), 10);
  return Number.isFinite(total) && total > 0 ? total : 0;
}

function isNonMediaMime(mime) {
  const m = (mime || "").toLowerCase();
  return (
    m.includes("text/html") ||
    m.includes("application/xhtml") ||
    m.includes("text/css") ||
    m.includes("javascript") ||
    m.includes("application/json") ||
    m.startsWith("image/") ||
    m.startsWith("font/")
  );
}

function classifyMedia(rawUrl, contentType, contentRange = "", statusCode = 0) {
  if (!rawUrl || (!rawUrl.startsWith("http://") && !rawUrl.startsWith("https://"))) {
    return null;
  }
  const clean = stripQuery(rawUrl).toLowerCase();
  const fullLower = rawUrl.toLowerCase();
  const mime = (contentType || "").toLowerCase();

  for (const ext of IGNORED_EXTENSIONS) {
    if (clean.endsWith(ext) && !mime.includes("mpegurl") && !mime.includes("dash+xml") && !mime.startsWith("video/") && !mime.startsWith("audio/")) {
      return null;
    }
  }
  if (clean.includes("init.mp4") || clean.includes("/seg-") || clean.includes("segment_")) {
    return null;
  }
  if (isNonMediaMime(mime)) {
    return null;
  }

  if (
    clean.endsWith(".m3u8") ||
    fullLower.includes(".m3u8?") ||
    mime.includes("application/vnd.apple.mpegurl") ||
    mime.includes("application/x-mpegurl") ||
    mime.includes("audio/mpegurl")
  ) {
    return { source_type: "hls", mime_type: mime || "application/vnd.apple.mpegurl" };
  }
  if (clean.endsWith(".mpd") || fullLower.includes(".mpd?") || mime.includes("application/dash+xml")) {
    return { source_type: "dash", mime_type: mime || "application/dash+xml" };
  }
  if (VIDEO_EXTENSIONS.some((ext) => clean.endsWith(ext)) || mime.startsWith("video/")) {
    return { source_type: "direct", mime_type: mime || "video/mp4" };
  }
  if (AUDIO_EXTENSIONS.some((ext) => clean.endsWith(ext)) || mime.startsWith("audio/")) {
    return { source_type: "direct", mime_type: mime || "audio/mpeg" };
  }
  // Skip YouTube SABR/UMP control chunks (return ~31 B application/vnd.yt-ump on plain GET);
  // keep progressive Blogger / Google Video /videoplayback streams used on anime sites.
  if (mime.includes("vnd.yt-ump")) {
    return null;
  }
  if (fullLower.includes("/videoplayback")) {
    if (
      fullLower.includes("ump=1") ||
      fullLower.includes("sabr=1") ||
      fullLower.includes("&range=") ||
      fullLower.includes("?range=") ||
      fullLower.includes("&rn=") ||
      fullLower.includes("&rbuf=")
    ) {
      return null;
    }
    if (fullLower.includes("mime=video") || fullLower.includes("mime=audio") || fullLower.includes("id=")) {
      const isAudio = fullLower.includes("mime=audio");
      return { source_type: "direct", mime_type: mime || (isAudio ? "audio/mp4" : "video/mp4") };
    }
  }
  // Large 206 Partial Content streams (e.g. HTML5/MSE media served as application/octet-stream).
  if (statusCode === 206 || contentRange) {
    const total = parseContentRangeTotal(contentRange);
    if (total >= MIN_RANGE_MEDIA_BYTES) {
      return { source_type: "direct", mime_type: mime || "video/mp4" };
    }
  }
  return null;
}

function storageKey(tabId) {
  return `${STORAGE_PREFIX}${tabId}`;
}

function stripByteRange(rawUrl) {
  try {
    const parsed = new URL(rawUrl);
    if (!parsed.searchParams.has("bytestart") && !parsed.searchParams.has("byteend")) {
      return rawUrl;
    }
    parsed.searchParams.delete("bytestart");
    parsed.searchParams.delete("byteend");
    return parsed.toString();
  } catch {
    return rawUrl;
  }
}

function recordUrlOrCleaned(rawUrl) {
  return stripByteRange(rawUrl);
}

async function invalidateEmptyVideoCacheForTab(tabId) {
  try {
    const tab = await chrome.tabs.get(tabId);
    const norm = normalizeCacheUrl(tab && tab.url ? tab.url : "");
    if (!norm) return;
    const stored = await chrome.storage.session.get(URL_CACHE_KEY);
    const { map } = pruneUrlCacheMap(stored[URL_CACHE_KEY]);
    const entry = map[norm];
    if (entry && (!entry.data || !Array.isArray(entry.data.videos) || entry.data.videos.length === 0)) {
      delete map[norm];
      await chrome.storage.session.set({ [URL_CACHE_KEY]: map });
    }
  } catch {
    // Best-effort cache invalidation.
  }
}

async function recordCandidate(tabId, candidate) {
  if (typeof tabId !== "number" || tabId < 0) return;
  const cleanUrl = recordUrlOrCleaned(candidate.url);
  const key = storageKey(tabId);
  const current = await chrome.storage.session.get(key);
  const list = Array.isArray(current[key]) ? current[key] : [];
  const existingIdx = list.findIndex((item) => item.url === cleanUrl);
  if (existingIdx >= 0) {
    // Upgrade existing candidate if better headers/referer/source_type just arrived.
    const prev = list[existingIdx];
    const upgraded = {
      ...prev,
      referer: candidate.referer || prev.referer || "",
      title: candidate.title || prev.title || "",
      source_type: (candidate.source_type === "hls" || candidate.source_type === "dash") ? candidate.source_type : (prev.source_type || candidate.source_type),
      mime_type: (candidate.mime_type && candidate.mime_type !== "application/octet-stream") ? candidate.mime_type : (prev.mime_type || candidate.mime_type)
    };
    const changed =
      upgraded.referer !== prev.referer ||
      upgraded.source_type !== prev.source_type ||
      upgraded.mime_type !== prev.mime_type;
    if (!changed) return;
    list[existingIdx] = upgraded;
    await chrome.storage.session.set({ [key]: list });
    return;
  }
  list.unshift({
    url: cleanUrl,
    referer: candidate.referer || "",
    title: candidate.title || "",
    source_type: candidate.source_type,
    mime_type: candidate.mime_type,
    captured_at: Date.now()
  });
  if (list.length > MAX_CANDIDATES_PER_TAB) {
    list.length = MAX_CANDIDATES_PER_TAB;
  }
  await chrome.storage.session.set({ [key]: list });
  void invalidateEmptyVideoCacheForTab(tabId);
  if (chrome.tabs && chrome.tabs.sendMessage) {
    try {
      chrome.tabs.sendMessage(tabId, { type: "CANDIDATE_CAPTURED", url: cleanUrl }, { frameId: 0 }, () => {
        void chrome.runtime.lastError;
      });
    } catch {
      // Tab may not have listener ready yet.
    }
  }
  try {
    chrome.runtime.sendMessage({ type: "CANDIDATE_CAPTURED", tabId, url: cleanUrl }, () => {
      void chrome.runtime.lastError;
    });
  } catch {
    // Popup may not be open.
  }
}

if (chrome.webRequest && chrome.webRequest.onBeforeSendHeaders) {
  chrome.webRequest.onBeforeSendHeaders.addListener(
    (details) => {
      if (!cachedSettings.extensionEnabled) return;
      const refHeader = (details.requestHeaders || []).find(
        (h) => h.name && h.name.toLowerCase() === "referer"
      );
      if (refHeader && refHeader.value) {
        rememberReferer(details.requestId, refHeader.value);
      }
    },
    { urls: ["<all_urls>"], types: ["media", "xmlhttprequest", "other"] },
    ["requestHeaders", "extraHeaders"]
  );
}

chrome.webRequest.onBeforeRequest.addListener(
  (details) => {
    if (!cachedSettings.extensionEnabled) return;
    const info = classifyMedia(details.url, "", "", 0);
    if (info) {
      const ref = details.documentUrl || details.initiator || "";
      void recordCandidate(details.tabId, { url: details.url, referer: ref, ...info });
    }
  },
  { urls: ["<all_urls>"], types: ["media", "xmlhttprequest", "other"] }
);

chrome.webRequest.onHeadersReceived.addListener(
  (details) => {
    if (!cachedSettings.extensionEnabled) return;
    const hdrs = details.responseHeaders || [];
    const ctHeader = hdrs.find((h) => h.name && h.name.toLowerCase() === "content-type");
    const crHeader = hdrs.find((h) => h.name && h.name.toLowerCase() === "content-range");
    const info = classifyMedia(
      details.url,
      ctHeader ? ctHeader.value : "",
      crHeader ? crHeader.value : "",
      details.statusCode || 0
    );
    if (info) {
      const ref = requestReferers.get(details.requestId) || details.documentUrl || details.initiator || "";
      requestReferers.delete(details.requestId);
      void recordCandidate(details.tabId, { url: details.url, referer: ref, ...info });
    } else if (details.requestId) {
      requestReferers.delete(details.requestId);
    }
  },
  { urls: ["<all_urls>"], types: ["media", "xmlhttprequest", "other"] },
  ["responseHeaders"]
);

function normalizeCacheUrl(rawUrl) {
  if (!rawUrl) return "";
  try {
    const parsed = new URL(String(rawUrl));
    parsed.hash = "";
    return parsed.toString();
  } catch {
    return String(rawUrl);
  }
}

function pruneUrlCacheMap(rawMap, now = Date.now()) {
  const map = rawMap && typeof rawMap === "object" ? { ...rawMap } : {};
  let changed = false;
  for (const [urlKey, entry] of Object.entries(map)) {
    if (!entry || typeof entry !== "object" || now - (entry.cachedAt || 0) > INSPECT_TTL_MS) {
      delete map[urlKey];
      changed = true;
    }
  }
  const keys = Object.keys(map);
  if (keys.length > MAX_CACHED_URLS) {
    keys.sort((a, b) => (map[a].cachedAt || 0) - (map[b].cachedAt || 0));
    const excess = keys.length - MAX_CACHED_URLS;
    for (let i = 0; i < excess; i++) {
      delete map[keys[i]];
      changed = true;
    }
  }
  return { map, changed };
}

async function sweepExpiredUrlCache() {
  try {
    const stored = await chrome.storage.session.get(URL_CACHE_KEY);
    const { map, changed } = pruneUrlCacheMap(stored[URL_CACHE_KEY]);
    if (changed) {
      await chrome.storage.session.set({ [URL_CACHE_KEY]: map });
    }
  } catch {
    // Best-effort cleanup.
  }
}

setInterval(() => {
  void sweepExpiredUrlCache();
}, INSPECT_TTL_MS);

async function getCachedInspect(pageUrl) {
  const wantUrl = normalizeCacheUrl(pageUrl);
  if (!wantUrl) return null;
  const stored = await chrome.storage.session.get(URL_CACHE_KEY);
  const { map, changed } = pruneUrlCacheMap(stored[URL_CACHE_KEY]);
  if (changed) {
    await chrome.storage.session.set({ [URL_CACHE_KEY]: map });
  }
  const entry = map[wantUrl];
  if (!entry) return null;
  return entry;
}

async function setCachedInspect(pageUrl, data, images) {
  const wantUrl = normalizeCacheUrl(pageUrl);
  if (!wantUrl) return;
  const videos = data && Array.isArray(data.videos) ? data.videos : [];
  const imgs = Array.isArray(images) ? images : [];
  if (videos.length === 0 && imgs.length === 0) return;
  const stored = await chrome.storage.session.get(URL_CACHE_KEY);
  const { map } = pruneUrlCacheMap(stored[URL_CACHE_KEY]);
  const existing = map[wantUrl];
  const mergedImages = imgs.length > 0 ? imgs : (existing && Array.isArray(existing.images) ? existing.images : []);
  map[wantUrl] = {
    pageUrl: wantUrl,
    data: data || (existing ? existing.data : { page_url: wantUrl, videos: [] }),
    images: mergedImages,
    cachedAt: Date.now()
  };
  const finalPruned = pruneUrlCacheMap(map);
  await chrome.storage.session.set({ [URL_CACHE_KEY]: finalPruned.map });
}

async function deleteCachedInspect(pageUrl) {
  const wantUrl = normalizeCacheUrl(pageUrl);
  const stored = await chrome.storage.session.get(URL_CACHE_KEY);
  const { map } = pruneUrlCacheMap(stored[URL_CACHE_KEY]);
  if (wantUrl && map[wantUrl]) {
    delete map[wantUrl];
  } else if (!wantUrl) {
    await chrome.storage.session.remove(URL_CACHE_KEY);
    return;
  }
  await chrome.storage.session.set({ [URL_CACHE_KEY]: map });
}

chrome.tabs.onRemoved.addListener((tabId) => {
  lastTabUrls.delete(tabId);
  void chrome.storage.session.remove(storageKey(tabId));
});

chrome.tabs.onUpdated.addListener((tabId, changeInfo) => {
  if (changeInfo.url) {
    const nextNorm = normalizeCacheUrl(changeInfo.url);
    const prevNorm = lastTabUrls.get(tabId);
    if (prevNorm && prevNorm === nextNorm) {
      return;
    }
    lastTabUrls.set(tabId, nextNorm);
    void chrome.storage.session.remove(storageKey(tabId));
  }
});

const API_BASE = "http://127.0.0.1:8787";

async function fetchThumbAsDataUrl(thumbPath) {
  // nosemgrep: typescript.react.security.react-insecure-request.react-insecure-request -- local loopback backend only
  const res = await fetch(`${API_BASE}${thumbPath}`);
  if (!res.ok) return "";
  const blob = await res.blob();
  const buffer = await blob.arrayBuffer();
  const bytes = new Uint8Array(buffer);
  let binary = "";
  const chunk = 0x8000;
  for (let i = 0; i < bytes.length; i += chunk) {
    binary += String.fromCharCode(...bytes.subarray(i, i + chunk));
  }
  const mime = blob.type || "image/jpeg";
  return `data:${mime};base64,${btoa(binary)}`;
}

chrome.runtime.onMessage.addListener((message, sender, sendResponse) => {
  if (!message || !message.type) return false;

  if (message.type === "GET_SETTINGS") {
    loadSettings()
      .then((settings) => sendResponse({ ok: true, settings }))
      .catch((err) => sendResponse({ ok: false, settings: { ...DEFAULT_SETTINGS }, error: err.message }));
    return true;
  }

  if (message.type === "SET_SETTINGS") {
    saveSettings(message.patch)
      .then((settings) => sendResponse({ ok: true, settings }))
      .catch((err) => sendResponse({ ok: false, error: err.message }));
    return true;
  }

  if (message.type === "DISABLE_SITE") {
    const host = String(message.host || "").trim().toLowerCase();
    loadSettings()
      .then((current) => {
        const set = new Set(current.disabledSites);
        if (host) {
          if (message.disabled === false) set.delete(host);
          else set.add(host);
        }
        return saveSettings({ disabledSites: Array.from(set) });
      })
      .then((settings) => sendResponse({ ok: true, settings }))
      .catch((err) => sendResponse({ ok: false, error: err.message }));
    return true;
  }

  if (message.type === "ADD_FRAME_CANDIDATE") {
    const tabId = sender.tab && typeof sender.tab.id === "number" ? sender.tab.id : message.tabId;
    const rawUrl = String(message.url || "").trim();
    if (typeof tabId === "number" && tabId >= 0 && (rawUrl.startsWith("http://") || rawUrl.startsWith("https://"))) {
      const explicitType = message.source_type === "hls" || message.source_type === "dash" ? message.source_type : "";
      const classified = classifyMedia(rawUrl, message.mime_type || "", "", 0);
      const sourceType = explicitType || (classified && classified.source_type) || "direct";
      const mimeType = String(message.mime_type || "") || (classified && classified.mime_type) || (sourceType === "hls" ? "application/vnd.apple.mpegurl" : "video/mp4");
      void recordCandidate(tabId, {
        url: rawUrl,
        referer: String(message.referer || ""),
        title: String(message.title || ""),
        source_type: sourceType,
        mime_type: mimeType
      });
    }
    sendResponse({ ok: true });
    return false;
  }

  if (message.type === "GET_TAB_MEDIA") {
    const key = storageKey(message.tabId);
    chrome.storage.session.get(key).then((data) => {
      sendResponse({ candidates: Array.isArray(data[key]) ? data[key] : [] });
    });
    return true;
  }

  if (message.type === "GET_CACHED_INSPECT") {
    getCachedInspect(message.pageUrl || "")
      .then((entry) => {
        if (!entry) {
          sendResponse({ ok: false, cached: false });
          return;
        }
        sendResponse({ ok: true, cached: true, data: entry.data, images: entry.images || [], pageUrl: entry.pageUrl });
      })
      .catch(() => sendResponse({ ok: false, cached: false }));
    return true;
  }

  if (message.type === "SAVE_INSPECT_CACHE") {
    setCachedInspect(message.pageUrl || "", message.data || null, message.images || [])
      .then(() => sendResponse({ ok: true }))
      .catch((err) => sendResponse({ ok: false, error: err.message }));
    return true;
  }

  if (message.type === "CLEAR_INSPECT_CACHE") {
    deleteCachedInspect(message.pageUrl || "")
      .then(() => sendResponse({ ok: true }))
      .catch(() => sendResponse({ ok: false }));
    return true;
  }

  if (message.type === "API_HEALTH") {
    // nosemgrep: typescript.react.security.react-insecure-request.react-insecure-request -- local loopback backend only
    fetch(`${API_BASE}/api/v1/health`, {
      headers: { "X-Siphon-Client": "extension" }
    })
      .then(async (res) => {
        const data = await res.json().catch(() => ({}));
        sendResponse({ ok: res.ok, data });
      })
      .catch((err) => sendResponse({ ok: false, error: err.message }));
    return true;
  }

  if (message.type === "API_INSPECT") {
    const tabId = sender.tab && typeof sender.tab.id === "number" ? sender.tab.id : message.tabId;
    const rawPageUrl = message.payload && message.payload.page_url ? message.payload.page_url : "";
    const normPageUrl = normalizeCacheUrl(rawPageUrl);
    const force = Boolean(message.force);
    const flightKey = normPageUrl || `${tabId}`;

    (async () => {
      if (!force) {
        const cached = await getCachedInspect(normPageUrl);
        if (cached && cached.data && Array.isArray(cached.data.videos) && cached.data.videos.length > 0) {
          sendResponse({ ok: true, cached: true, data: cached.data, images: cached.images || [] });
          return;
        }
        if (inFlightInspects.has(flightKey)) {
          const shared = await inFlightInspects.get(flightKey);
          sendResponse(shared);
          return;
        }
      }

      const work = (async () => {
        let sniffed = [];
        if (typeof tabId === "number" && tabId >= 0) {
          const key = storageKey(tabId);
          const stored = await chrome.storage.session.get(key);
          sniffed = Array.isArray(stored[key]) ? stored[key] : [];
        }
        const payload = {
          ...message.payload,
          candidates: [...((message.payload && message.payload.candidates) || []), ...sniffed]
        };
        // nosemgrep: typescript.react.security.react-insecure-request.react-insecure-request -- local loopback backend only
        const res = await fetch(`${API_BASE}/api/v1/inspect`, {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify(payload)
        });
        const data = await res.json().catch(() => ({}));
        if (!res.ok) {
          return { ok: false, error: data.error || `HTTP ${res.status}` };
        }
        await setCachedInspect(normPageUrl, data, message.images || []);
        return { ok: true, cached: false, data };
      })();

      inFlightInspects.set(flightKey, work);
      try {
        const result = await work;
        sendResponse(result);
      } finally {
        inFlightInspects.delete(flightKey);
      }
    })().catch((err) => sendResponse({ ok: false, error: err.message }));
    return true;
  }

  if (message.type === "API_THUMB") {
    if (!message.thumbPath || !String(message.thumbPath).startsWith("/api/v1/thumb/")) {
      sendResponse({ ok: false, dataUrl: "" });
      return false;
    }
    fetchThumbAsDataUrl(message.thumbPath)
      .then((dataUrl) => sendResponse({ ok: Boolean(dataUrl), dataUrl }))
      .catch(() => sendResponse({ ok: false, dataUrl: "" }));
    return true;
  }

  if (message.type === "API_ENQUEUE_DESKTOP") {
    const payload = {
      ...(message.payload || {}),
      source: "extension"
    };
    // nosemgrep: typescript.react.security.react-insecure-request.react-insecure-request -- local loopback backend only
    fetch(`${API_BASE}/api/v1/queue`, {
      method: "POST",
      headers: { "Content-Type": "application/json", "X-Siphon-Client": "extension" },
      body: JSON.stringify(payload)
    })
      .then(async (res) => {
        const data = await res.json().catch(() => ({}));
        sendResponse({ ok: res.ok, data, error: res.ok ? "" : data.error || `HTTP ${res.status}` });
      })
      .catch((err) => sendResponse({ ok: false, error: err.message }));
    return true;
  }

  if (message.type === "API_START_DOWNLOAD") {
    // nosemgrep: typescript.react.security.react-insecure-request.react-insecure-request -- local loopback backend only
    fetch(`${API_BASE}/api/v1/downloads`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        video_id: message.video_id,
        quality: message.quality || "best",
        audio_bitrate: message.audio_bitrate || "0"
      })
    })
      .then(async (res) => {
        const data = await res.json().catch(() => ({}));
        sendResponse({ ok: res.ok, data, error: res.ok ? "" : data.error || `HTTP ${res.status}` });
      })
      .catch((err) => sendResponse({ ok: false, error: err.message }));
    return true;
  }

  if (message.type === "API_GET_DOWNLOAD") {
    // nosemgrep: typescript.react.security.react-insecure-request.react-insecure-request -- local loopback backend only
    fetch(`${API_BASE}/api/v1/downloads/${encodeURIComponent(message.jobId)}`)
      .then(async (res) => {
        const data = await res.json().catch(() => ({}));
        sendResponse({ ok: res.ok, data, error: res.ok ? "" : data.error || `HTTP ${res.status}` });
      })
      .catch((err) => sendResponse({ ok: false, error: err.message }));
    return true;
  }

  if (message.type === "API_CANCEL_DOWNLOAD") {
    // nosemgrep: typescript.react.security.react-insecure-request.react-insecure-request -- local loopback backend only
    fetch(`${API_BASE}/api/v1/downloads/${encodeURIComponent(message.jobId)}`, {
      method: "DELETE"
    })
      .then(async (res) => {
        const data = await res.json().catch(() => ({}));
        sendResponse({ ok: res.ok, data });
      })
      .catch((err) => sendResponse({ ok: false, error: err.message }));
    return true;
  }

  if (message.type === "API_PREPARE_IMAGE") {
    // nosemgrep: typescript.react.security.react-insecure-request.react-insecure-request -- local loopback backend only
    fetch(`${API_BASE}/api/v1/images/prepare`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(message.payload || {})
    })
      .then(async (res) => {
        const data = await res.json().catch(() => ({}));
        sendResponse({ ok: res.ok, data, error: res.ok ? "" : data.error || `HTTP ${res.status}` });
      })
      .catch((err) => sendResponse({ ok: false, error: err.message }));
    return true;
  }

  if (message.type === "API_IMAGE_PREVIEW") {
    const raw = String(message.url || "");
    if (!raw.startsWith("http://") && !raw.startsWith("https://")) {
      sendResponse({ ok: false, dataUrl: "" });
      return false;
    }
    fetch(raw)
      .then(async (res) => {
        if (!res.ok) throw new Error(`HTTP ${res.status}`);
        const blob = await res.blob();
        const buffer = await blob.arrayBuffer();
        const bytes = new Uint8Array(buffer);
        let binary = "";
        const chunk = 0x8000;
        for (let i = 0; i < bytes.length; i += chunk) {
          binary += String.fromCharCode(...bytes.subarray(i, i + chunk));
        }
        sendResponse({ ok: true, dataUrl: `data:${blob.type || "image/jpeg"};base64,${btoa(binary)}` });
      })
      .catch(() => sendResponse({ ok: false, dataUrl: "" }));
    return true;
  }

  if (message.type === "TRIGGER_DOWNLOAD") {
    const targetUrl = String(message.url || "").startsWith("http")
      ? message.url
      : `${API_BASE}${message.url}`;
    chrome.downloads.download(
      {
        url: targetUrl,
        filename: message.filename || undefined,
        saveAs: false
      },
      (downloadId) => {
        if (chrome.runtime.lastError) {
          sendResponse({ ok: false, error: chrome.runtime.lastError.message });
        } else {
          sendResponse({ ok: true, downloadId });
        }
      }
    );
    return true;
  }

  return false;
});
