(() => {
  if (window.__siphonMediaHookInstalled) return;
  window.__siphonMediaHookInstalled = true;

  const MSG_TAG = "__siphon_media_hook__";
  const DATASET_KEY = "siphonDetected";
  const MIN_RANGE_BYTES = 512 * 1024;
  const MAX_BUFFERED = 24;
  const reported = new Set();
  const buffered = [];

  function toAbsUrl(raw) {
    try {
      const s = String(raw || "").trim();
      if (!s || s.startsWith("blob:") || s.startsWith("data:")) return "";
      const u = new URL(s, window.location.href).href;
      return u.startsWith("http://") || u.startsWith("https://") ? u : "";
    } catch {
      return "";
    }
  }

  function syncDatasetBuffer() {
    try {
      if (document.documentElement) {
        document.documentElement.dataset[DATASET_KEY] = JSON.stringify(buffered);
      }
    } catch {
      // Ignore DOM serialization issues.
    }
  }

  function emit(url, sourceType, mimeType) {
    const abs = toAbsUrl(url);
    if (!abs) return;
    const st = sourceType || "direct";
    const key = `${abs}|${st}`;
    if (reported.has(key)) return;
    if (reported.size > 150) reported.clear();
    reported.add(key);

    const entry = {
      url: abs,
      source_type: st,
      mime_type: mimeType || (st === "hls" ? "application/vnd.apple.mpegurl" : st === "dash" ? "application/dash+xml" : ""),
      referer: window.location.href,
      title: document.title || ""
    };

    const idx = buffered.findIndex((b) => b.url === abs);
    if (idx >= 0) {
      if (st === "hls" || st === "dash") buffered[idx] = entry;
    } else {
      buffered.unshift(entry);
      if (buffered.length > MAX_BUFFERED) buffered.length = MAX_BUFFERED;
    }
    syncDatasetBuffer();

    try {
      const targetOrigin = window.location.origin;
      if (targetOrigin && targetOrigin !== "null") {
        window.postMessage({ [MSG_TAG]: true, ...entry }, targetOrigin);
      }
    } catch {
      // Ignore cross-realm postMessage errors.
    }
  }

  function parseContentRangeTotal(header) {
    if (!header) return 0;
    const slash = header.lastIndexOf("/");
    if (slash < 0) return 0;
    const n = parseInt(header.slice(slash + 1).trim(), 10);
    return Number.isFinite(n) && n > 0 ? n : 0;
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

  function classifyByHeadersAndUrl(url, mime, contentRange) {
    const lowUrl = String(url || "").toLowerCase();
    const lowMime = (mime || "").toLowerCase();
    if (lowMime.includes("mpegurl") || lowUrl.includes(".m3u8")) {
      return { sourceType: "hls", mimeType: lowMime || "application/vnd.apple.mpegurl" };
    }
    if (lowMime.includes("dash+xml") || lowUrl.includes(".mpd")) {
      return { sourceType: "dash", mimeType: lowMime || "application/dash+xml" };
    }
    if (lowMime.startsWith("video/") || lowMime.startsWith("audio/")) {
      return { sourceType: "direct", mimeType: lowMime };
    }
    if (lowMime.includes("vnd.yt-ump")) {
      return null;
    }
    if (lowUrl.includes("/videoplayback")) {
      if (
        lowUrl.includes("ump=1") ||
        lowUrl.includes("sabr=1") ||
        lowUrl.includes("&range=") ||
        lowUrl.includes("?range=") ||
        lowUrl.includes("&rn=") ||
        lowUrl.includes("&rbuf=")
      ) {
        return null;
      }
      if (lowUrl.includes("mime=video") || lowUrl.includes("mime=audio") || lowUrl.includes("id=")) {
        return { sourceType: "direct", mimeType: lowUrl.includes("mime=audio") ? "audio/mp4" : "video/mp4" };
      }
    }
    const total = parseContentRangeTotal(contentRange);
    if (total >= MIN_RANGE_BYTES && !isNonMediaMime(lowMime)) {
      return { sourceType: "direct", mimeType: lowMime || "video/mp4" };
    }
    return null;
  }

  function inspectManifestSnippet(url, text, mime) {
    if (!text || typeof text !== "string") return;
    const head = text.slice(0, 768).trimStart();
    if (head.startsWith("#EXTM3U") && (head.includes("#EXT-X-STREAM-INF") || head.includes("#EXTINF") || head.includes("#EXT-X-TARGETDURATION") || head.includes("#EXT-X-MEDIA"))) {
      emit(url, "hls", mime || "application/vnd.apple.mpegurl");
    } else if (head.includes("<MPD") && (head.includes("urn:mpeg:dash") || head.includes("<Period"))) {
      emit(url, "dash", mime || "application/dash+xml");
    }
  }

  function inspectArrayBufferSnippet(url, buf, mime) {
    if (!buf || !(buf instanceof ArrayBuffer) || buf.byteLength === 0 || buf.byteLength > 1024 * 1024) return;
    try {
      const sample = new TextDecoder("utf-8", { fatal: false }).decode(buf.slice(0, 768));
      inspectManifestSnippet(url, sample, mime);
    } catch {
      // Ignore binary decode errors.
    }
  }

  // Layer 1A: Passive window.fetch observer (never alters original Response).
  const origFetch = window.fetch;
  if (typeof origFetch === "function") {
    window.fetch = function (...args) {
      const p = origFetch.apply(this, args);
      p.then((res) => {
        try {
          if (!res || !res.ok) return;
          const url = res.url || (typeof args[0] === "string" ? args[0] : (args[0] && args[0].url) || "");
          const mime = (res.headers && res.headers.get("content-type")) || "";
          const range = (res.headers && res.headers.get("content-range")) || "";
          const hit = classifyByHeadersAndUrl(url, mime, range);
          if (hit) {
            emit(url, hit.sourceType, hit.mimeType);
            return;
          }
          const cl = parseInt((res.headers && res.headers.get("content-length")) || "0", 10);
          const lowMime = mime.toLowerCase();
          const couldBeManifest =
            res.type !== "opaque" &&
            !res.bodyUsed &&
            !isNonMediaMime(lowMime) &&
            (cl === 0 || cl <= 1024 * 1024);
          if (couldBeManifest && typeof res.clone === "function") {
            res.clone().arrayBuffer().then((ab) => inspectArrayBufferSnippet(url, ab, mime)).catch(() => {});
          }
        } catch {
          // Never interfere with page fetch.
        }
      }).catch(() => {});
      return p;
    };
  }

  function readSafeXHRHeaders(xhr) {
    let mime = "";
    let range = "";
    try {
      const raw = typeof xhr.getAllResponseHeaders === "function" ? xhr.getAllResponseHeaders() : "";
      if (!raw) return { mime, range };
      const lines = raw.split(/\r?\n/);
      for (const line of lines) {
        const sep = line.indexOf(":");
        if (sep <= 0) continue;
        const name = line.slice(0, sep).trim().toLowerCase();
        if (name === "content-type") {
          mime = line.slice(sep + 1).trim();
        } else if (name === "content-range") {
          range = line.slice(sep + 1).trim();
        }
      }
    } catch {
      // Ignore inaccessible CORS headers.
    }
    return { mime, range };
  }

  // Layer 1B: Passive XMLHttpRequest observer (covers text AND arraybuffer used by hls.js / Vidstack / Shaka).
  const origOpen = XMLHttpRequest.prototype.open;
  const origSend = XMLHttpRequest.prototype.send;
  XMLHttpRequest.prototype.open = function (method, url, ...rest) {
    this.__siphonUrl = url;
    return origOpen.call(this, method, url, ...rest);
  };
  XMLHttpRequest.prototype.send = function (...args) {
    this.addEventListener("load", function () {
      try {
        if (this.readyState !== 4 || this.status < 200 || this.status >= 400) return;
        const url = this.responseURL || this.__siphonUrl || "";
        const { mime, range } = readSafeXHRHeaders(this);
        const hit = classifyByHeadersAndUrl(url, mime, range);
        if (hit) {
          emit(url, hit.sourceType, hit.mimeType);
          return;
        }
        if ((this.responseType === "" || this.responseType === "text") && typeof this.responseText === "string" && this.responseText.length <= 1024 * 1024) {
          inspectManifestSnippet(url, this.responseText, mime);
        } else if (this.responseType === "arraybuffer" && this.response instanceof ArrayBuffer) {
          inspectArrayBufferSnippet(url, this.response, mime);
        }
      } catch {
        // Never interfere with page XHR.
      }
    });
    return origSend.apply(this, args);
  };

  // Layer 2: MAIN-world player property sniffer (Vidstack <media-player>, Video.js, JWPlayer, HTMLMediaElement).
  function extractSrcValue(val) {
    if (!val) return { url: "", type: "" };
    if (typeof val === "string") return { url: val, type: "" };
    if (Array.isArray(val) && val.length > 0) return extractSrcValue(val[0]);
    if (typeof val === "object") {
      return { url: String(val.src || val.url || ""), type: String(val.type || "") };
    }
    return { url: "", type: "" };
  }

  function scanMainWorldPlayers() {
    if (document.hidden) return;
    try {
      // Vidstack / web-component media players (used by animefire.one and modern SPAs).
      const customPlayers = document.querySelectorAll("media-player, video-js, plyr, mux-player, shaka-player");
      for (const p of customPlayers) {
        const candidates = [
          extractSrcValue(p.currentSrc),
          extractSrcValue(p.src),
          extractSrcValue(p.state && p.state.source),
          extractSrcValue(p.source)
        ];
        for (const c of candidates) {
          if (!c.url) continue;
          const lowType = c.type.toLowerCase();
          const lowUrl = c.url.toLowerCase();
          const st = (lowType.includes("mpegurl") || lowUrl.includes(".m3u8"))
            ? "hls"
            : (lowType.includes("dash") || lowUrl.includes(".mpd"))
              ? "dash"
              : "direct";
          emit(c.url, st, c.type);
        }
      }
      // Standard <video>/<audio> elements in MAIN world.
      for (const el of document.querySelectorAll("video, audio")) {
        const u = el.currentSrc || el.src || "";
        if (u && !u.startsWith("blob:") && !u.startsWith("data:")) {
          const isAudio = el.tagName === "AUDIO";
          const low = u.toLowerCase();
          const st = low.includes(".m3u8") ? "hls" : low.includes(".mpd") ? "dash" : "direct";
          emit(u, st, isAudio ? "audio/mpeg" : "");
        }
      }
    } catch {
      // Ignore DOM access errors.
    }
  }

  document.addEventListener("play", scanMainWorldPlayers, true);
  document.addEventListener("loadedmetadata", scanMainWorldPlayers, true);
  document.addEventListener("DOMContentLoaded", scanMainWorldPlayers);
  setInterval(scanMainWorldPlayers, 3000);
})();
