const MAX_CANDIDATES_PER_TAB = 40;
const STORAGE_PREFIX = "tab_media_";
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
    mime.startsWith("video/")
  ) {
    return { source_type: "direct", mime_type: mime || "video/mp4" };
  }
  return null;
}

function storageKey(tabId) {
  return `${STORAGE_PREFIX}${tabId}`;
}

async function recordCandidate(tabId, candidate) {
  if (typeof tabId !== "number" || tabId < 0) return;
  const key = storageKey(tabId);
  const current = await chrome.storage.session.get(key);
  const list = Array.isArray(current[key]) ? current[key] : [];
  if (list.some((item) => item.url === candidate.url)) {
    return;
  }
  list.unshift({
    url: candidate.url,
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
    const info = classifyMedia(details.url, "");
    if (info) {
      void recordCandidate(details.tabId, { url: details.url, ...info });
    }
  },
  { urls: ["<all_urls>"], types: ["media", "xmlhttprequest", "other"] }
);

chrome.webRequest.onHeadersReceived.addListener(
  (details) => {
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

chrome.tabs.onRemoved.addListener((tabId) => {
  void chrome.storage.session.remove(storageKey(tabId));
});

chrome.tabs.onUpdated.addListener((tabId, changeInfo) => {
  if (changeInfo.url) {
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

  if (message.type === "GET_TAB_MEDIA") {
    const key = storageKey(message.tabId);
    chrome.storage.session.get(key).then((data) => {
      sendResponse({ candidates: Array.isArray(data[key]) ? data[key] : [] });
    });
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
    (async () => {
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
        sendResponse({ ok: false, error: data.error || `HTTP ${res.status}` });
        return;
      }
      sendResponse({ ok: true, data });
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
