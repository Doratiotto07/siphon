const MAX_CANDIDATES_PER_TAB = 30;
const MAX_URL_LEN = 2048;
const MAX_TITLE_LEN = 256;
const MAX_MIME_LEN = 128;
const MAX_PREVIEW_BYTES = 5 * 1024 * 1024; // 5 MiB
const MAX_PREVIEW_REDIRECTS = 3;
const PREVIEW_TIMEOUT_MS = 8000;
const MAX_CONCURRENT_INSPECTS = 2;
const INSPECT_CONTENT_COOLDOWN_MS = 2500;
const MAX_FRAME_CANDIDATES_PER_WINDOW = 30;
const FRAME_CANDIDATE_WINDOW_MS = 10000;
const STORAGE_PREFIX = "tab_media_";
const URL_CACHE_KEY = "url_inspect_cache";
const INSPECT_TTL_MS = 10 * 60 * 1000; // 10 minutes
const MAX_CACHED_URLS = 25;
const SETTINGS_KEY = "siphon_settings";
const API_BASE = "http://127.0.0.1:8787";

const ALLOWED_PREVIEW_MIMES = new Set([
  "image/jpeg",
  "image/jpg",
  "image/png",
  "image/webp",
  "image/gif",
  "image/avif"
]);

const ALLOWED_DOWNLOAD_EXTS = new Set([
  "mp4", "mkv", "webm", "mov", "m4v",
  "m4a", "mp3", "wav", "opus", "flac", "ogg", "aac",
  "zip",
  "jpg", "jpeg", "png", "webp", "gif", "avif"
]);

const ALLOWED_SETTINGS_KEYS = new Set([
  "language",
  "extensionEnabled",
  "routeExtensionToDesktop",
  "disabledSites",
  "overlayEnabled",
  "overlayVideo",
  "overlayAudio",
  "overlayImages",
  "overlayFeaturedImages"
]);

const HEX_ID_RE = /^[0-9a-f]{16}$/;
const SAFE_JOB_ID_RE = /^[A-Za-z0-9_-]{8,64}$/;
const THUMB_PATH_RE = /^\/api\/v1\/thumb\/[0-9a-f]{16}$/;
const DOWNLOAD_FILE_PATH_RE = /^\/api\/v1\/(downloads|images)\/[0-9a-f]{16}\/file$/;

const inFlightInspects = new Map();
const lastTabUrls = new Map();
const tabGenerations = new Map();
const tabWriteChains = new Map();
const tabInspectCooldowns = new Map();
const tabCandidateRates = new Map();
let activeInspectCount = 0;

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
let settingsLock = Promise.resolve();

function withSettingsLock(fn) {
  const run = settingsLock.then(fn, fn);
  settingsLock = run.catch(() => {});
  return run;
}

function normalizeSettings(raw) {
  const src = raw && typeof raw === "object" ? raw : {};
  const disabledSites = Array.isArray(src.disabledSites)
    ? Array.from(new Set(src.disabledSites.map((h) => String(h || "").trim().toLowerCase()).filter(Boolean))).slice(0, 500)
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

function filterSettingsPatch(rawPatch) {
  const out = {};
  if (!rawPatch || typeof rawPatch !== "object") return out;
  for (const [k, v] of Object.entries(rawPatch)) {
    if (!ALLOWED_SETTINGS_KEYS.has(k)) continue;
    if (k === "disabledSites") {
      if (Array.isArray(v)) {
        out.disabledSites = Array.from(
          new Set(v.map((h) => String(h || "").trim().toLowerCase()).filter(Boolean))
        ).slice(0, 500);
      }
    } else if (k === "language") {
      const s = String(v || "").toLowerCase();
      out.language = s === "en" || s.startsWith("en-") ? "en" : "pt-BR";
    } else {
      out[k] = Boolean(v);
    }
  }
  return out;
}

function getSettingsStore() {
  return chrome.storage && chrome.storage.sync ? chrome.storage.sync : chrome.storage.local;
}

async function readStoredSettingsUnlocked() {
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

function loadSettings() {
  return withSettingsLock(() => readStoredSettingsUnlocked());
}

async function clearAllCapturedMedia() {
  requestReferers.clear();
  try {
    const all = await chrome.storage.session.get(null);
    const keys = Object.keys(all || {}).filter((k) => k.startsWith(STORAGE_PREFIX));
    if (keys.length > 0) {
      await chrome.storage.session.remove(keys);
    }
  } catch {
    // Best-effort cleanup.
  }
}

async function pushSettingsPatchToBackend(patch, baseUpdatedAt, nextSettings) {
  try {
    const body = {
      ...patch,
      updatedAt: nextSettings.updatedAt,
      baseUpdatedAt
    };
    // nosemgrep: typescript.react.security.react-insecure-request.react-insecure-request -- local loopback backend only
    const res = await fetch(`${API_BASE}/api/v1/settings`, {
      method: "PUT",
      headers: { "Content-Type": "application/json", "X-Siphon-Client": "extension" },
      body: JSON.stringify(body)
    });
    if (res.status === 409) {
      const conflictData = await res.json().catch(() => null);
      const serverSettings = conflictData && conflictData.settings ? normalizeSettings(conflictData.settings) : null;
      if (serverSettings) {
        await withSettingsLock(async () => {
          const merged = normalizeSettings({
            ...serverSettings,
            ...patch,
            updatedAt: Math.max(Date.now(), (serverSettings.updatedAt || 0) + 1)
          });
          const store = getSettingsStore();
          await store.set({ [SETTINGS_KEY]: merged });
          cachedSettings = merged;
          updateActionBadge(merged);
          // nosemgrep: typescript.react.security.react-insecure-request.react-insecure-request -- local loopback backend only
          await fetch(`${API_BASE}/api/v1/settings`, {
            method: "PUT",
            headers: { "Content-Type": "application/json", "X-Siphon-Client": "extension" },
            body: JSON.stringify({
              ...patch,
              updatedAt: merged.updatedAt,
              baseUpdatedAt: serverSettings.updatedAt || 0
            })
          }).catch(() => {});
        });
      }
    }
  } catch {
    // Offline backend is fine; chrome.storage keeps local settings.
  }
}

function pullSettingsFromBackend() {
  return withSettingsLock(async () => {
    try {
      const current = await readStoredSettingsUnlocked();
      // nosemgrep: typescript.react.security.react-insecure-request.react-insecure-request -- local loopback backend only
      const res = await fetch(`${API_BASE}/api/v1/settings`, {
        headers: { "X-Siphon-Client": "extension" }
      });
      if (!res.ok) return;
      const remote = normalizeSettings(await res.json());
      if (remote.updatedAt <= (current.updatedAt || 0)) return;

      // Fail closed against unauthenticated local settings tampering: a background HTTP pull
      // may tighten/revoke policy (disable extension/overlay or add blocked sites), but never
      // silently reinstate locally revoked capture/overlay or remove locally muted sites.
      const merged = normalizeSettings({
        ...remote,
        extensionEnabled: current.extensionEnabled === false ? false : remote.extensionEnabled,
        overlayEnabled: current.overlayEnabled === false ? false : remote.overlayEnabled,
        disabledSites: Array.from(new Set([...(current.disabledSites || []), ...(remote.disabledSites || [])])),
        updatedAt: remote.updatedAt
      });

      const store = getSettingsStore();
      await store.set({ [SETTINGS_KEY]: merged });
      cachedSettings = merged;
      updateActionBadge(merged);
      if (!merged.extensionEnabled) {
        await clearAllCapturedMedia();
      }
    } catch {
      // Backend may not be running yet.
    }
  });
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

function saveSettings(rawPatch) {
  const patch = filterSettingsPatch(rawPatch);
  return withSettingsLock(async () => {
    const current = await readStoredSettingsUnlocked();
    const baseUpdatedAt = current.updatedAt || 0;
    const nextUpdatedAt = Math.max(Date.now(), baseUpdatedAt + 1);
    const next = normalizeSettings({ ...current, ...patch, updatedAt: nextUpdatedAt });
    const store = getSettingsStore();
    await store.set({ [SETTINGS_KEY]: next });
    cachedSettings = next;
    updateActionBadge(next);
    if (!next.extensionEnabled) {
      await clearAllCapturedMedia();
    }
    if (Object.keys(patch).length > 0) {
      void pushSettingsPatchToBackend(patch, baseUpdatedAt, next);
    }
    return next;
  });
}

function mutateDisabledSite(host, disable) {
  const cleanHost = String(host || "").trim().toLowerCase();
  if (!cleanHost) return loadSettings();
  return withSettingsLock(async () => {
    const current = await readStoredSettingsUnlocked();
    const baseUpdatedAt = current.updatedAt || 0;
    const set = new Set(current.disabledSites);
    if (disable === false) set.delete(cleanHost);
    else set.add(cleanHost);
    const disabledSites = Array.from(set).slice(0, 500);
    const nextUpdatedAt = Math.max(Date.now(), baseUpdatedAt + 1);
    const next = normalizeSettings({ ...current, disabledSites, updatedAt: nextUpdatedAt });
    const store = getSettingsStore();
    await store.set({ [SETTINGS_KEY]: next });
    cachedSettings = next;
    updateActionBadge(next);
    void pushSettingsPatchToBackend({ disabledSites }, baseUpdatedAt, next);
    return next;
  });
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

const settingsReady = loadSettings();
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
      if (!cachedSettings.extensionEnabled) {
        void clearAllCapturedMedia();
      }
    }
  });
}

// --- Sender & URL security helpers ---

function isPrivilegedExtensionSender(sender) {
  return Boolean(sender && sender.id === chrome.runtime.id && !sender.tab);
}

function isContentSender(sender) {
  return Boolean(
    sender &&
    sender.id === chrome.runtime.id &&
    sender.tab &&
    typeof sender.tab.id === "number" &&
    sender.tab.id >= 0
  );
}

function isTopFrameContentSender(sender) {
  return isContentSender(sender) && sender.frameId === 0;
}

function isAuthorizedControlSender(sender) {
  return isPrivilegedExtensionSender(sender) || isTopFrameContentSender(sender);
}

function originOfHttpUrl(rawUrl) {
  if (!rawUrl || typeof rawUrl !== "string") return "";
  try {
    const parsed = new URL(rawUrl);
    if (parsed.protocol !== "http:" && parsed.protocol !== "https:") return "";
    return parsed.origin;
  } catch {
    return "";
  }
}

function hostnameOfHttpUrl(rawUrl) {
  if (!rawUrl || typeof rawUrl !== "string") return "";
  try {
    const parsed = new URL(rawUrl);
    if (parsed.protocol !== "http:" && parsed.protocol !== "https:") return "";
    return parsed.hostname.toLowerCase().replace(/\.$/, "");
  } catch {
    return "";
  }
}

function isSiteDisabled(settings, rawUrl) {
  const host = hostnameOfHttpUrl(rawUrl);
  if (!host || !settings || !Array.isArray(settings.disabledSites)) return false;
  return settings.disabledSites.includes(host);
}

function isHttpUrl(rawUrl) {
  if (!rawUrl || typeof rawUrl !== "string" || rawUrl.length > MAX_URL_LEN) return false;
  try {
    const parsed = new URL(rawUrl);
    return parsed.protocol === "http:" || parsed.protocol === "https:";
  } catch {
    return false;
  }
}

function isBlockedIPv4(host) {
  const parts = host.split(".");
  if (parts.length !== 4) return false;
  const nums = [];
  for (const p of parts) {
    if (!/^\d{1,3}$/.test(p)) return false;
    const n = Number(p);
    if (n < 0 || n > 255) return false;
    nums.push(n);
  }
  const [a, b, c] = nums;
  if (a === 0 || a === 10 || a === 127) return true;
  if (a === 100 && b >= 64 && b <= 127) return true; // CGNAT 100.64.0.0/10
  if (a === 169 && b === 254) return true; // Link-local / cloud metadata
  if (a === 172 && b >= 16 && b <= 31) return true; // RFC1918
  if (a === 192 && b === 168) return true; // RFC1918
  if (a === 192 && b === 0 && (c === 0 || c === 2)) return true; // IETF / TEST-NET-1
  if (a === 192 && b === 88 && c === 99) return true; // 6to4 relay
  if (a === 198 && (b === 18 || b === 19)) return true; // Benchmarking
  if (a === 198 && b === 51 && c === 100) return true; // TEST-NET-2
  if (a === 203 && b === 0 && c === 113) return true; // TEST-NET-3
  if (a >= 224) return true; // Multicast & reserved 240.0.0.0/4
  return false;
}

function isBlockedPreviewHostname(rawHost) {
  const host = String(rawHost || "").trim().toLowerCase().replace(/^\[|\]$/g, "").replace(/\.+$/, "");
  if (!host) return true;
  if (host.includes(":")) return true; // Block all IPv6 literals (::1, fe80::, fc00::, ::ffff:..., 64:ff9b::)
  if (
    host === "localhost" ||
    host.endsWith(".localhost") ||
    host.endsWith(".local") ||
    host.endsWith(".internal") ||
    host.endsWith(".arpa") ||
    host === "metadata" ||
    host === "metadata.google.internal" ||
    host === "instance-data"
  ) {
    return true;
  }
  if (/^\d+$/.test(host)) return true; // Bare integer IP
  if (isBlockedIPv4(host)) return true;
  return false;
}

function validatePublicPreviewUrl(rawUrl) {
  if (!rawUrl || typeof rawUrl !== "string" || rawUrl.length > MAX_URL_LEN) return null;
  let parsed;
  try {
    parsed = new URL(rawUrl);
  } catch {
    return null;
  }
  if (parsed.protocol !== "http:" && parsed.protocol !== "https:") return null;
  if (parsed.username || parsed.password) return null;
  if (parsed.port && parsed.port !== "80" && parsed.port !== "443") return null;
  if (isBlockedPreviewHostname(parsed.hostname)) return null;
  return parsed;
}

function validateThumbPath(rawPath) {
  const s = String(rawPath || "").trim();
  if (!s || s.includes("..") || s.includes("\\") || !s.startsWith("/api/v1/thumb/")) return null;
  let parsed;
  try {
    parsed = new URL(s, API_BASE);
  } catch {
    return null;
  }
  if (parsed.origin !== API_BASE || parsed.username || parsed.password || parsed.search || parsed.hash) {
    return null;
  }
  if (!THUMB_PATH_RE.test(parsed.pathname)) return null;
  return parsed;
}

function validateDownloadFileUrl(rawUrl) {
  const s = String(rawUrl || "").trim();
  if (!s || s.includes("..") || s.includes("\\")) return null;
  let parsed;
  try {
    parsed = new URL(s, API_BASE);
  } catch {
    return null;
  }
  if (parsed.origin !== API_BASE || parsed.username || parsed.password || parsed.search || parsed.hash) {
    return null;
  }
  if (!DOWNLOAD_FILE_PATH_RE.test(parsed.pathname)) return null;
  return parsed;
}

function sanitizeDownloadFilename(rawName) {
  const s = String(rawName || "").trim();
  if (!s || s.length > 180) return undefined;
  if (s.includes("/") || s.includes("\\") || s.includes("..") || s.includes("\0")) return undefined;
  const cleaned = s.replace(/[\x00-\x1f<>:"|?*]/g, "_").replace(/^\.+/, "").trim();
  if (!cleaned) return undefined;
  const dot = cleaned.lastIndexOf(".");
  if (dot <= 0 || dot === cleaned.length - 1) return undefined;
  const ext = cleaned.slice(dot + 1).toLowerCase();
  if (!ALLOWED_DOWNLOAD_EXTS.has(ext)) return undefined;
  return cleaned;
}

function detectRasterImageMagic(bytes) {
  if (!bytes || bytes.length < 12) return "";
  // JPEG: FF D8 FF
  if (bytes[0] === 0xff && bytes[1] === 0xd8 && bytes[2] === 0xff) return "image/jpeg";
  // PNG: 89 50 4E 47 0D 0A 1A 0A
  if (
    bytes[0] === 0x89 && bytes[1] === 0x50 && bytes[2] === 0x4e && bytes[3] === 0x47 &&
    bytes[4] === 0x0d && bytes[5] === 0x0a && bytes[6] === 0x1a && bytes[7] === 0x0a
  ) return "image/png";
  // GIF: GIF87a / GIF89a
  if (
    bytes[0] === 0x47 && bytes[1] === 0x49 && bytes[2] === 0x46 && bytes[3] === 0x38 &&
    (bytes[4] === 0x37 || bytes[4] === 0x39) && bytes[5] === 0x61
  ) return "image/gif";
  // WEBP: RIFF....WEBP
  if (
    bytes[0] === 0x52 && bytes[1] === 0x49 && bytes[2] === 0x46 && bytes[3] === 0x46 &&
    bytes[8] === 0x57 && bytes[9] === 0x45 && bytes[10] === 0x42 && bytes[11] === 0x50
  ) return "image/webp";
  // AVIF/HEIF box: ....ftyp(avif|avis|mif1|msf1)
  if (bytes[4] === 0x66 && bytes[5] === 0x74 && bytes[6] === 0x79 && bytes[7] === 0x70) {
    const brand = String.fromCharCode(bytes[8], bytes[9], bytes[10], bytes[11]);
    if (brand === "avif" || brand === "avis" || brand === "mif1" || brand === "msf1") {
      return "image/avif";
    }
  }
  return "";
}

async function readLimitedBytes(res, maxBytes) {
  const clHeader = res.headers && res.headers.get ? res.headers.get("content-length") : null;
  if (clHeader) {
    const cl = parseInt(clHeader, 10);
    if (Number.isFinite(cl) && cl > maxBytes) {
      throw new Error("response exceeds byte limit");
    }
  }
  if (!res.body || typeof res.body.getReader !== "function") {
    const buf = new Uint8Array(await res.arrayBuffer());
    if (buf.byteLength > maxBytes) throw new Error("response exceeds byte limit");
    return buf;
  }
  const reader = res.body.getReader();
  const chunks = [];
  let total = 0;
  try {
    while (true) {
      const { done, value } = await reader.read();
      if (done) break;
      if (!value) continue;
      total += value.byteLength;
      if (total > maxBytes) {
        try { await reader.cancel(); } catch {}
        throw new Error("response exceeds byte limit");
      }
      chunks.push(value);
    }
  } finally {
    try { reader.releaseLock(); } catch {}
  }
  const out = new Uint8Array(total);
  let offset = 0;
  for (const c of chunks) {
    out.set(c, offset);
    offset += c.byteLength;
  }
  return out;
}

function bytesToBase64(bytes) {
  let binary = "";
  const chunk = 0x8000;
  for (let i = 0; i < bytes.length; i += chunk) {
    binary += String.fromCharCode(...bytes.subarray(i, i + chunk));
  }
  return btoa(binary);
}

async function fetchSafeImagePreview(rawUrl) {
  let current = validatePublicPreviewUrl(rawUrl);
  if (!current) return "";

  const controller = new AbortController();
  const timer = setTimeout(() => controller.abort(), PREVIEW_TIMEOUT_MS);
  try {
    for (let hop = 0; hop <= MAX_PREVIEW_REDIRECTS; hop++) {
      const res = await fetch(current.href, {
        method: "GET",
        redirect: "manual",
        credentials: "omit",
        referrerPolicy: "no-referrer",
        signal: controller.signal
      });

      if (res.status >= 300 && res.status < 400) {
        const loc = res.headers.get("location");
        if (!loc || hop === MAX_PREVIEW_REDIRECTS) return "";
        let resolved;
        try {
          resolved = new URL(loc, current.href).href;
        } catch {
          return "";
        }
        current = validatePublicPreviewUrl(resolved);
        if (!current) return "";
        continue;
      }

      if (!res.ok) return "";
      const rawCt = (res.headers.get("content-type") || "").split(";")[0].trim().toLowerCase();
      if (rawCt && !ALLOWED_PREVIEW_MIMES.has(rawCt)) {
        return "";
      }
      const bytes = await readLimitedBytes(res, MAX_PREVIEW_BYTES);
      const detectedMime = detectRasterImageMagic(bytes);
      if (!detectedMime || !ALLOWED_PREVIEW_MIMES.has(detectedMime)) {
        return "";
      }
      return `data:${detectedMime};base64,${bytesToBase64(bytes)}`;
    }
    return "";
  } catch {
    return "";
  } finally {
    clearTimeout(timer);
  }
}

async function fetchThumbAsDataUrl(parsedThumbUrl) {
  const controller = new AbortController();
  const timer = setTimeout(() => controller.abort(), PREVIEW_TIMEOUT_MS);
  try {
    // nosemgrep: typescript.react.security.react-insecure-request.react-insecure-request -- local loopback backend only
    const res = await fetch(parsedThumbUrl.href, {
      redirect: "error",
      signal: controller.signal
    });
    if (!res.ok) return "";
    const rawCt = (res.headers.get("content-type") || "").split(";")[0].trim().toLowerCase();
    if (!ALLOWED_PREVIEW_MIMES.has(rawCt)) return "";
    const bytes = await readLimitedBytes(res, MAX_PREVIEW_BYTES);
    const detectedMime = detectRasterImageMagic(bytes);
    if (!detectedMime) return "";
    return `data:${detectedMime};base64,${bytesToBase64(bytes)}`;
  } catch {
    return "";
  } finally {
    clearTimeout(timer);
  }
}

// --- Media sniffer & per-tab candidate storage ---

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
  requestReferers.set(requestId, String(referer).slice(0, MAX_URL_LEN));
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

function getTabGeneration(tabId) {
  return tabGenerations.get(tabId) || 0;
}

function bumpTabGeneration(tabId) {
  const next = getTabGeneration(tabId) + 1;
  tabGenerations.set(tabId, next);
  return next;
}

function enqueueTabWrite(tabId, fn) {
  const prev = tabWriteChains.get(tabId) || Promise.resolve();
  const next = prev.then(fn, fn);
  tabWriteChains.set(tabId, next.catch(() => {}));
  return next;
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

async function recordCandidate(tabId, candidate, expectedGen) {
  if (typeof tabId !== "number" || tabId < 0) return;
  const gen = typeof expectedGen === "number" ? expectedGen : getTabGeneration(tabId);

  await settingsReady;
  if (!cachedSettings.extensionEnabled) return;

  const rawUrl = String((candidate && candidate.url) || "").trim();
  if (!isHttpUrl(rawUrl)) return;
  const cleanUrl = recordUrlOrCleaned(rawUrl);
  if (!isHttpUrl(cleanUrl)) return;

  let tabUrl = lastTabUrls.get(tabId) || "";
  if (!tabUrl) {
    try {
      const tab = await chrome.tabs.get(tabId);
      tabUrl = tab && tab.url ? tab.url : "";
      if (tabUrl) lastTabUrls.set(tabId, normalizeCacheUrl(tabUrl));
    } catch {
      return;
    }
  }
  if (isSiteDisabled(cachedSettings, tabUrl)) return;

  const safeSourceType =
    candidate.source_type === "hls" || candidate.source_type === "dash"
      ? candidate.source_type
      : "direct";
  const safeReferer = String(candidate.referer || "").trim().slice(0, MAX_URL_LEN);
  const safeTitle = String(candidate.title || "").trim().slice(0, MAX_TITLE_LEN);
  const safeMime = String(candidate.mime_type || "").trim().slice(0, MAX_MIME_LEN);

  await enqueueTabWrite(tabId, async () => {
    if (getTabGeneration(tabId) !== gen || !cachedSettings.extensionEnabled) return;
    const key = storageKey(tabId);
    const current = await chrome.storage.session.get(key);
    if (getTabGeneration(tabId) !== gen || !cachedSettings.extensionEnabled) return;

    const list = Array.isArray(current[key]) ? current[key] : [];
    const existingIdx = list.findIndex((item) => item.url === cleanUrl);
    if (existingIdx >= 0) {
      const prev = list[existingIdx];
      const upgraded = {
        ...prev,
        referer: safeReferer || prev.referer || "",
        title: safeTitle || prev.title || "",
        source_type: (safeSourceType === "hls" || safeSourceType === "dash") ? safeSourceType : (prev.source_type || safeSourceType),
        mime_type: (safeMime && safeMime !== "application/octet-stream") ? safeMime : (prev.mime_type || safeMime)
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
      referer: safeReferer,
      title: safeTitle,
      source_type: safeSourceType,
      mime_type: safeMime,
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
  });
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
      const gen = getTabGeneration(details.tabId);
      void recordCandidate(details.tabId, { url: details.url, referer: ref, ...info }, gen);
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
      const gen = getTabGeneration(details.tabId);
      void recordCandidate(details.tabId, { url: details.url, referer: ref, ...info }, gen);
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
    if (parsed.protocol !== "http:" && parsed.protocol !== "https:") return "";
    parsed.hash = "";
    return parsed.toString();
  } catch {
    return "";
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

async function deleteCachedInspect(pageUrl, allowClearAll = false) {
  const wantUrl = normalizeCacheUrl(pageUrl);
  const stored = await chrome.storage.session.get(URL_CACHE_KEY);
  const { map } = pruneUrlCacheMap(stored[URL_CACHE_KEY]);
  if (wantUrl && map[wantUrl]) {
    delete map[wantUrl];
  } else if (!wantUrl) {
    if (!allowClearAll) return;
    await chrome.storage.session.remove(URL_CACHE_KEY);
    return;
  }
  await chrome.storage.session.set({ [URL_CACHE_KEY]: map });
}

chrome.tabs.onRemoved.addListener((tabId) => {
  bumpTabGeneration(tabId);
  lastTabUrls.delete(tabId);
  tabInspectCooldowns.delete(tabId);
  tabCandidateRates.delete(tabId);
  void enqueueTabWrite(tabId, () => chrome.storage.session.remove(storageKey(tabId)));
});

chrome.tabs.onUpdated.addListener((tabId, changeInfo) => {
  if (changeInfo.url) {
    const nextNorm = normalizeCacheUrl(changeInfo.url);
    const prevNorm = lastTabUrls.get(tabId);
    if (prevNorm && prevNorm === nextNorm) {
      return;
    }
    bumpTabGeneration(tabId);
    if (nextNorm) lastTabUrls.set(tabId, nextNorm);
    else lastTabUrls.delete(tabId);
    void enqueueTabWrite(tabId, () => chrome.storage.session.remove(storageKey(tabId)));
  }
});

function sanitizeInspectCandidates(rawList, fallbackReferer) {
  if (!Array.isArray(rawList)) return [];
  const out = [];
  const seen = new Set();
  for (const item of rawList) {
    if (out.length >= MAX_CANDIDATES_PER_TAB) break;
    if (!item || typeof item !== "object") continue;
    const u = String(item.url || "").trim();
    if (!isHttpUrl(u) || seen.has(u)) continue;
    seen.add(u);
    const st = item.source_type === "hls" || item.source_type === "dash" ? item.source_type : "direct";
    out.push({
      url: u,
      referer: isHttpUrl(String(item.referer || "")) ? String(item.referer).slice(0, MAX_URL_LEN) : fallbackReferer,
      title: String(item.title || "").trim().slice(0, MAX_TITLE_LEN),
      poster: isHttpUrl(String(item.poster || "")) ? String(item.poster).slice(0, MAX_URL_LEN) : "",
      source_type: st,
      mime_type: String(item.mime_type || "").trim().slice(0, MAX_MIME_LEN),
      width: Number(item.width) || 0,
      height: Number(item.height) || 0,
      duration_sec: Number(item.duration_sec) || 0,
      drm_protected: Boolean(item.drm_protected)
    });
  }
  return out;
}

function allowFrameCandidateRate(tabId) {
  const now = Date.now();
  let bucket = tabCandidateRates.get(tabId);
  if (!bucket || now - bucket.windowStart > FRAME_CANDIDATE_WINDOW_MS) {
    bucket = { windowStart: now, count: 0 };
    tabCandidateRates.set(tabId, bucket);
  }
  if (bucket.count >= MAX_FRAME_CANDIDATES_PER_WINDOW) return false;
  bucket.count++;
  return true;
}

chrome.runtime.onMessage.addListener((message, sender, sendResponse) => {
  if (!message || !message.type) return false;
  if (!sender || sender.id !== chrome.runtime.id) {
    sendResponse({ ok: false, error: "unauthorized sender" });
    return false;
  }

  if (message.type === "GET_SETTINGS") {
    if (!isAuthorizedControlSender(sender)) {
      sendResponse({ ok: false, error: "unauthorized sender" });
      return false;
    }
    loadSettings()
      .then((settings) => sendResponse({ ok: true, settings }))
      .catch((err) => sendResponse({ ok: false, settings: { ...DEFAULT_SETTINGS }, error: err.message }));
    return true;
  }

  if (message.type === "SET_SETTINGS") {
    if (!isPrivilegedExtensionSender(sender)) {
      sendResponse({ ok: false, error: "unauthorized sender" });
      return false;
    }
    saveSettings(message.patch)
      .then((settings) => sendResponse({ ok: true, settings }))
      .catch((err) => sendResponse({ ok: false, error: err.message }));
    return true;
  }

  if (message.type === "DISABLE_SITE") {
    if (isPrivilegedExtensionSender(sender)) {
      const host = String(message.host || "").trim().toLowerCase();
      mutateDisabledSite(host, message.disabled !== false)
        .then((settings) => sendResponse({ ok: true, settings }))
        .catch((err) => sendResponse({ ok: false, error: err.message }));
      return true;
    }
    if (isTopFrameContentSender(sender)) {
      // Content scripts may only mute their own top-frame hostname (never un-mute or modify other hosts).
      const ownHost = hostnameOfHttpUrl(sender.tab.url || "");
      if (!ownHost) {
        sendResponse({ ok: false, error: "invalid tab host" });
        return false;
      }
      mutateDisabledSite(ownHost, true)
        .then((settings) => sendResponse({ ok: true, settings }))
        .catch((err) => sendResponse({ ok: false, error: err.message }));
      return true;
    }
    sendResponse({ ok: false, error: "unauthorized sender" });
    return false;
  }

  if (message.type === "ADD_FRAME_CANDIDATE") {
    if (!isContentSender(sender)) {
      sendResponse({ ok: false, error: "unauthorized sender" });
      return false;
    }
    const tabId = sender.tab.id;
    const rawUrl = String(message.url || "").trim();
    if (!allowFrameCandidateRate(tabId)) {
      sendResponse({ ok: false, error: "rate limited" });
      return false;
    }
    if (isHttpUrl(rawUrl)) {
      const gen = getTabGeneration(tabId);
      const explicitType = message.source_type === "hls" || message.source_type === "dash" ? message.source_type : "";
      const classified = classifyMedia(rawUrl, String(message.mime_type || "").slice(0, MAX_MIME_LEN), "", 0);
      const sourceType = explicitType || (classified && classified.source_type) || "direct";
      const mimeType =
        String(message.mime_type || "").slice(0, MAX_MIME_LEN) ||
        (classified && classified.mime_type) ||
        (sourceType === "hls" ? "application/vnd.apple.mpegurl" : "video/mp4");
      const boundReferer = isHttpUrl(sender.url || "")
        ? sender.url.slice(0, MAX_URL_LEN)
        : (isHttpUrl(sender.tab.url || "") ? sender.tab.url.slice(0, MAX_URL_LEN) : "");
      void recordCandidate(tabId, {
        url: rawUrl,
        referer: boundReferer,
        title: String(message.title || "").slice(0, MAX_TITLE_LEN),
        source_type: sourceType,
        mime_type: mimeType
      }, gen);
    }
    sendResponse({ ok: true });
    return false;
  }

  if (message.type === "GET_TAB_MEDIA") {
    if (!isPrivilegedExtensionSender(sender)) {
      sendResponse({ ok: false, candidates: [], error: "unauthorized sender" });
      return false;
    }
    if (typeof message.tabId !== "number" || message.tabId < 0) {
      sendResponse({ ok: false, candidates: [] });
      return false;
    }
    const key = storageKey(message.tabId);
    chrome.storage.session.get(key).then((data) => {
      sendResponse({ candidates: Array.isArray(data[key]) ? data[key] : [] });
    });
    return true;
  }

  if (message.type === "GET_CACHED_INSPECT") {
    if (!isAuthorizedControlSender(sender)) {
      sendResponse({ ok: false, cached: false, error: "unauthorized sender" });
      return false;
    }
    const requestedUrl = normalizeCacheUrl(message.pageUrl || "");
    if (!requestedUrl) {
      sendResponse({ ok: false, cached: false });
      return false;
    }
    if (sender.tab) {
      const tabOrigin = originOfHttpUrl(sender.tab.url || "");
      if (!tabOrigin || originOfHttpUrl(requestedUrl) !== tabOrigin) {
        sendResponse({ ok: false, cached: false, error: "cross-origin cache read denied" });
        return false;
      }
    }
    getCachedInspect(requestedUrl)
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
    if (!isPrivilegedExtensionSender(sender)) {
      sendResponse({ ok: false, error: "unauthorized sender" });
      return false;
    }
    setCachedInspect(message.pageUrl || "", message.data || null, message.images || [])
      .then(() => sendResponse({ ok: true }))
      .catch((err) => sendResponse({ ok: false, error: err.message }));
    return true;
  }

  if (message.type === "CLEAR_INSPECT_CACHE") {
    if (!isAuthorizedControlSender(sender)) {
      sendResponse({ ok: false, error: "unauthorized sender" });
      return false;
    }
    const allowAll = isPrivilegedExtensionSender(sender);
    const requestedUrl = normalizeCacheUrl(message.pageUrl || "");
    if (sender.tab) {
      const tabOrigin = originOfHttpUrl(sender.tab.url || "");
      if (!requestedUrl || !tabOrigin || originOfHttpUrl(requestedUrl) !== tabOrigin) {
        sendResponse({ ok: false, error: "cross-origin cache clear denied" });
        return false;
      }
    }
    deleteCachedInspect(requestedUrl, allowAll)
      .then(() => sendResponse({ ok: true }))
      .catch(() => sendResponse({ ok: false }));
    return true;
  }

  if (message.type === "API_HEALTH") {
    if (!isAuthorizedControlSender(sender)) {
      sendResponse({ ok: false, error: "unauthorized sender" });
      return false;
    }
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
    if (!isAuthorizedControlSender(sender)) {
      sendResponse({ ok: false, error: "unauthorized sender" });
      return false;
    }
    const isFromTab = Boolean(sender.tab);
    const tabId = isFromTab ? sender.tab.id : message.tabId;
    const rawPageUrl = message.payload && message.payload.page_url ? message.payload.page_url : "";
    const normPageUrl = normalizeCacheUrl(rawPageUrl);
    if (!normPageUrl) {
      sendResponse({ ok: false, error: "invalid page_url" });
      return false;
    }
    if (isFromTab) {
      const tabOrigin = originOfHttpUrl(sender.tab.url || "");
      if (!tabOrigin || originOfHttpUrl(normPageUrl) !== tabOrigin) {
        sendResponse({ ok: false, error: "cross-origin inspect denied" });
        return false;
      }
    }
    const force = Boolean(message.force);
    const flightKey = normPageUrl;

    (async () => {
      await settingsReady;
      if (isFromTab) {
        if (!cachedSettings.extensionEnabled || isSiteDisabled(cachedSettings, sender.tab.url || "")) {
          sendResponse({ ok: false, error: "extension disabled" });
          return;
        }
      }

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
      } else if (isFromTab) {
        const now = Date.now();
        const lastAt = tabInspectCooldowns.get(tabId) || 0;
        if (now - lastAt < INSPECT_CONTENT_COOLDOWN_MS) {
          sendResponse({ ok: false, error: "inspect rate limited" });
          return;
        }
        tabInspectCooldowns.set(tabId, now);
      }

      if (activeInspectCount >= MAX_CONCURRENT_INSPECTS) {
        sendResponse({ ok: false, error: "too many concurrent inspections" });
        return;
      }

      const work = (async () => {
        activeInspectCount++;
        try {
          let sniffed = [];
          if (typeof tabId === "number" && tabId >= 0) {
            const key = storageKey(tabId);
            const stored = await chrome.storage.session.get(key);
            sniffed = Array.isArray(stored[key]) ? stored[key] : [];
          }
          const rawPayload = message.payload && typeof message.payload === "object" ? message.payload : {};
          const fallbackRef = isFromTab ? String(sender.tab.url || normPageUrl).slice(0, MAX_URL_LEN) : normPageUrl;
          const sanitizedCandidates = sanitizeInspectCandidates(
            [...(Array.isArray(rawPayload.candidates) ? rawPayload.candidates : []), ...sniffed],
            fallbackRef
          );
          const payload = {
            page_url: normPageUrl,
            page_title: String(rawPayload.page_title || "").trim().slice(0, MAX_TITLE_LEN),
            referer: isFromTab ? fallbackRef : (isHttpUrl(String(rawPayload.referer || "")) ? String(rawPayload.referer).slice(0, MAX_URL_LEN) : normPageUrl),
            user_agent: String(rawPayload.user_agent || "").slice(0, 512),
            og_image: isHttpUrl(String(rawPayload.og_image || "")) ? String(rawPayload.og_image).slice(0, MAX_URL_LEN) : "",
            include_playlist: Boolean(rawPayload.include_playlist),
            candidates: sanitizedCandidates
          };
          // nosemgrep: typescript.react.security.react-insecure-request.react-insecure-request -- local loopback backend only
          const res = await fetch(`${API_BASE}/api/v1/inspect`, {
            method: "POST",
            headers: { "Content-Type": "application/json", "X-Siphon-Client": "extension" },
            body: JSON.stringify(payload)
          });
          const data = await res.json().catch(() => ({}));
          if (!res.ok) {
            return { ok: false, error: data.error || `HTTP ${res.status}` };
          }
          const imagesToCache = isFromTab ? [] : (Array.isArray(message.images) ? message.images.slice(0, 24) : []);
          await setCachedInspect(normPageUrl, data, imagesToCache);
          return { ok: true, cached: false, data };
        } finally {
          activeInspectCount = Math.max(0, activeInspectCount - 1);
        }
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
    if (!isAuthorizedControlSender(sender)) {
      sendResponse({ ok: false, dataUrl: "", error: "unauthorized sender" });
      return false;
    }
    const parsedThumb = validateThumbPath(message.thumbPath);
    if (!parsedThumb) {
      sendResponse({ ok: false, dataUrl: "" });
      return false;
    }
    fetchThumbAsDataUrl(parsedThumb)
      .then((dataUrl) => sendResponse({ ok: Boolean(dataUrl), dataUrl }))
      .catch(() => sendResponse({ ok: false, dataUrl: "" }));
    return true;
  }

  if (message.type === "API_ENQUEUE_DESKTOP") {
    if (!isAuthorizedControlSender(sender)) {
      sendResponse({ ok: false, error: "unauthorized sender" });
      return false;
    }
    (async () => {
      await settingsReady;
      if (sender.tab) {
        if (
          !cachedSettings.extensionEnabled ||
          cachedSettings.routeExtensionToDesktop === false ||
          isSiteDisabled(cachedSettings, sender.tab.url || "")
        ) {
          sendResponse({ ok: false, error: "desktop routing disabled" });
          return;
        }
      }
      const src = message.payload && typeof message.payload === "object" ? message.payload : {};
      const videoId = HEX_ID_RE.test(String(src.video_id || "")) ? String(src.video_id) : "";
      const rawUrl = String(src.url || "").trim();
      if (!videoId && !isHttpUrl(rawUrl)) {
        sendResponse({ ok: false, error: "invalid download url" });
        return;
      }
      let pageUrl = isHttpUrl(String(src.pageUrl || "")) ? String(src.pageUrl).slice(0, MAX_URL_LEN) : "";
      if (sender.tab) {
        const tabUrl = String(sender.tab.url || "");
        const tabOrigin = originOfHttpUrl(tabUrl);
        if (!pageUrl || originOfHttpUrl(pageUrl) !== tabOrigin) {
          pageUrl = tabUrl.slice(0, MAX_URL_LEN);
        }
      }
      const allowedKinds = new Set(["auto", "video", "audio", "playlist", "image", "direct"]);
      const kind = allowedKinds.has(String(src.kind || "").toLowerCase()) ? String(src.kind).toLowerCase() : "auto";
      const payload = {
        video_id: videoId,
        url: isHttpUrl(rawUrl) ? rawUrl.slice(0, MAX_URL_LEN) : "",
        pageUrl,
        title: String(src.title || "").trim().slice(0, MAX_TITLE_LEN),
        kind,
        quality: String(src.quality || "best").slice(0, 64),
        audioFormat: String(src.audioFormat || "").slice(0, 16),
        audioBitrate: String(src.audioBitrate || "0").slice(0, 16),
        source: "extension"
      };
      // nosemgrep: typescript.react.security.react-insecure-request.react-insecure-request -- local loopback backend only
      const res = await fetch(`${API_BASE}/api/v1/queue`, {
        method: "POST",
        headers: { "Content-Type": "application/json", "X-Siphon-Client": "extension" },
        body: JSON.stringify(payload)
      });
      const data = await res.json().catch(() => ({}));
      sendResponse({ ok: res.ok, data, error: res.ok ? "" : data.error || `HTTP ${res.status}` });
    })().catch((err) => sendResponse({ ok: false, error: err.message }));
    return true;
  }

  if (message.type === "API_START_DOWNLOAD") {
    if (!isAuthorizedControlSender(sender)) {
      sendResponse({ ok: false, error: "unauthorized sender" });
      return false;
    }
    const videoId = String(message.video_id || "").trim();
    if (!HEX_ID_RE.test(videoId)) {
      sendResponse({ ok: false, error: "invalid video_id" });
      return false;
    }
    // nosemgrep: typescript.react.security.react-insecure-request.react-insecure-request -- local loopback backend only
    fetch(`${API_BASE}/api/v1/downloads`, {
      method: "POST",
      headers: { "Content-Type": "application/json", "X-Siphon-Client": "extension" },
      body: JSON.stringify({
        video_id: videoId,
        quality: String(message.quality || "best").slice(0, 64),
        audio_bitrate: String(message.audio_bitrate || "0").slice(0, 16)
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
    if (!isAuthorizedControlSender(sender)) {
      sendResponse({ ok: false, error: "unauthorized sender" });
      return false;
    }
    const jobId = String(message.jobId || "").trim();
    if (!SAFE_JOB_ID_RE.test(jobId)) {
      sendResponse({ ok: false, error: "invalid jobId" });
      return false;
    }
    // nosemgrep: typescript.react.security.react-insecure-request.react-insecure-request -- local loopback backend only
    fetch(`${API_BASE}/api/v1/downloads/${encodeURIComponent(jobId)}`)
      .then(async (res) => {
        const data = await res.json().catch(() => ({}));
        sendResponse({ ok: res.ok, data, error: res.ok ? "" : data.error || `HTTP ${res.status}` });
      })
      .catch((err) => sendResponse({ ok: false, error: err.message }));
    return true;
  }

  if (message.type === "API_CANCEL_DOWNLOAD") {
    if (!isAuthorizedControlSender(sender)) {
      sendResponse({ ok: false, error: "unauthorized sender" });
      return false;
    }
    const jobId = String(message.jobId || "").trim();
    if (!SAFE_JOB_ID_RE.test(jobId)) {
      sendResponse({ ok: false, error: "invalid jobId" });
      return false;
    }
    // nosemgrep: typescript.react.security.react-insecure-request.react-insecure-request -- local loopback backend only
    fetch(`${API_BASE}/api/v1/downloads/${encodeURIComponent(jobId)}`, {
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
    if (!isAuthorizedControlSender(sender)) {
      sendResponse({ ok: false, error: "unauthorized sender" });
      return false;
    }
    (async () => {
      await settingsReady;
      if (sender.tab) {
        if (!cachedSettings.extensionEnabled || isSiteDisabled(cachedSettings, sender.tab.url || "")) {
          sendResponse({ ok: false, error: "extension disabled" });
          return;
        }
      }
      const src = message.payload && typeof message.payload === "object" ? message.payload : {};
      const imgUrl = String(src.url || "").trim();
      if (!isHttpUrl(imgUrl)) {
        sendResponse({ ok: false, error: "invalid image url" });
        return;
      }
      const fallbackUrl = isHttpUrl(String(src.fallback_url || "").trim())
        ? String(src.fallback_url).trim().slice(0, MAX_URL_LEN)
        : "";
      const fmt = String(src.format || "original").toLowerCase();
      const safeFormat = fmt === "png" || fmt === "jpg" || fmt === "jpeg" ? fmt : "original";
      const referer = sender.tab
        ? String(sender.tab.url || "").slice(0, MAX_URL_LEN)
        : (isHttpUrl(String(src.referer || "")) ? String(src.referer).slice(0, MAX_URL_LEN) : "");

      // nosemgrep: typescript.react.security.react-insecure-request.react-insecure-request -- local loopback backend only
      const res = await fetch(`${API_BASE}/api/v1/images/prepare`, {
        method: "POST",
        headers: { "Content-Type": "application/json", "X-Siphon-Client": "extension" },
        body: JSON.stringify({
          url: imgUrl.slice(0, MAX_URL_LEN),
          fallback_url: fallbackUrl,
          title: String(src.title || "").trim().slice(0, MAX_TITLE_LEN),
          format: safeFormat,
          referer,
          user_agent: String(src.user_agent || "").slice(0, 512)
        })
      });
      const data = await res.json().catch(() => ({}));
      sendResponse({ ok: res.ok, data, error: res.ok ? "" : data.error || `HTTP ${res.status}` });
    })().catch((err) => sendResponse({ ok: false, error: err.message }));
    return true;
  }

  if (message.type === "API_IMAGE_PREVIEW") {
    if (!isAuthorizedControlSender(sender)) {
      sendResponse({ ok: false, dataUrl: "", error: "unauthorized sender" });
      return false;
    }
    const raw = String(message.url || "").trim();
    if (!validatePublicPreviewUrl(raw)) {
      sendResponse({ ok: false, dataUrl: "" });
      return false;
    }
    fetchSafeImagePreview(raw)
      .then((dataUrl) => sendResponse({ ok: Boolean(dataUrl), dataUrl }))
      .catch(() => sendResponse({ ok: false, dataUrl: "" }));
    return true;
  }

  if (message.type === "TRIGGER_DOWNLOAD") {
    if (!isAuthorizedControlSender(sender)) {
      sendResponse({ ok: false, error: "unauthorized sender" });
      return false;
    }
    const parsedTarget = validateDownloadFileUrl(message.url);
    if (!parsedTarget) {
      sendResponse({ ok: false, error: "invalid download endpoint url" });
      return false;
    }
    const safeFilename = sanitizeDownloadFilename(message.filename);
    chrome.downloads.download(
      {
        url: parsedTarget.href,
        filename: safeFilename,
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
