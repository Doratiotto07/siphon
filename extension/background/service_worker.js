const MAX_CANDIDATES_PER_TAB = 40;
const STORAGE_PREFIX = "tab_media_";
const URL_CACHE_KEY = "url_inspect_cache";
const INSPECT_TTL_MS = 10 * 60 * 1000; // 10 minutes
const MAX_CACHED_URLS = 25;
const SETTINGS_KEY = "siphon_settings";
const inFlightInspects = new Map();
const lastTabUrls = new Map();
const DEFAULT_SETTINGS = {
  extensionEnabled: true,
  disabledSites: [],
  overlayEnabled: true,
  overlayVideo: true,
  overlayAudio: true,
  overlayImages: true,
  overlayFeaturedImages: false
};
let cachedSettings = { ...DEFAULT_SETTINGS };

function normalizeSettings(raw) {
  const src = raw && typeof raw === "object" ? raw : {};
  const disabledSites = Array.isArray(src.disabledSites)
    ? Array.from(new Set(src.disabledSites.map((h) => String(h || "").trim().toLowerCase()).filter(Boolean)))
    : [];
  return {
    extensionEnabled: src.extensionEnabled !== false,
    disabledSites,
    overlayEnabled: src.overlayEnabled !== false,
    overlayVideo: src.overlayVideo !== false,
    overlayAudio: src.overlayAudio !== false,
    overlayImages: src.overlayImages !== false,
    overlayFeaturedImages: Boolean(src.overlayFeaturedImages)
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

async function saveSettings(patch) {
  const current = await loadSettings();
  const next = normalizeSettings({ ...current, ...(patch || {}) });
  const store = getSettingsStore();
  await store.set({ [SETTINGS_KEY]: next });
  cachedSettings = next;
  updateActionBadge(next);
  return next;
}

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

function classifyMedia(rawUrl, contentType) {
  if (!rawUrl || (!rawUrl.startsWith("http://") && !rawUrl.startsWith("https://"))) {
    return null;
  }
  const clean = stripQuery(rawUrl).toLowerCase();
  const mime = (contentType || "").toLowerCase();

  for (const ext of IGNORED_EXTENSIONS) {
    if (clean.endsWith(ext)) {
      return null;
    }
  }
  if (clean.includes("init.mp4") || clean.includes("/seg-") || clean.includes("segment_")) {
    return null;
  }

  if (clean.endsWith(".m3u8") || mime.includes("application/vnd.apple.mpegurl") || mime.includes("application/x-mpegurl")) {
    return { source_type: "hls", mime_type: mime || "application/vnd.apple.mpegurl" };
  }
  if (clean.endsWith(".mpd") || mime.includes("application/dash+xml")) {
    return { source_type: "dash", mime_type: mime || "application/dash+xml" };
  }
  if (
    clean.endsWith(".mp4") ||
    clean.endsWith(".webm") ||
    clean.endsWith(".mov") ||
    clean.endsWith(".m4v") ||
    clean.endsWith(".m4a") ||
    mime.startsWith("video/") ||
    mime.startsWith("audio/")
  ) {
    return { source_type: "direct", mime_type: mime || "video/mp4" };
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

async function recordCandidate(tabId, candidate) {
  if (typeof tabId !== "number" || tabId < 0) return;
  const cleanUrl = recordUrlOrCleaned(candidate.url);
  const key = storageKey(tabId);
  const current = await chrome.storage.session.get(key);
  const list = Array.isArray(current[key]) ? current[key] : [];
  if (list.some((item) => item.url === cleanUrl)) {
    return;
  }
  list.unshift({
    url: cleanUrl,
    source_type: candidate.source_type,
    mime_type: candidate.mime_type,
    captured_at: Date.now()
  });
  if (list.length > MAX_CANDIDATES_PER_TAB) {
    list.length = MAX_CANDIDATES_PER_TAB;
  }
  await chrome.storage.session.set({ [key]: list });
}

chrome.webRequest.onBeforeRequest.addListener(
  (details) => {
    if (!cachedSettings.extensionEnabled) return;
    const info = classifyMedia(details.url, "");
    if (info) {
      void recordCandidate(details.tabId, { url: details.url, ...info });
    }
  },
  { urls: ["<all_urls>"], types: ["media", "xmlhttprequest", "other"] }
);

chrome.webRequest.onHeadersReceived.addListener(
  (details) => {
    if (!cachedSettings.extensionEnabled) return;
    const header = (details.responseHeaders || []).find(
      (h) => h.name && h.name.toLowerCase() === "content-type"
    );
    const info = classifyMedia(details.url, header ? header.value : "");
    if (info) {
      void recordCandidate(details.tabId, { url: details.url, ...info });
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
    fetch(`${API_BASE}/api/v1/health`)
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
