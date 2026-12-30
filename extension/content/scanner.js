(() => {
  function absoluteUrl(raw) {
    if (!raw || raw.startsWith("blob:") || raw.startsWith("data:")) {
      return "";
    }
    try {
      const resolved = new URL(raw, window.location.href).href;
      return resolved.startsWith("http://") || resolved.startsWith("https://") ? resolved : "";
    } catch {
      return "";
    }
  }

  function querySelectorAllDeep(root, selector) {
    const out = [];
    const visited = new Set();
    function walk(node) {
      if (!node || visited.has(node)) return;
      visited.add(node);
      if (node.querySelectorAll) {
        for (const el of node.querySelectorAll(selector)) {
          out.push(el);
        }
        for (const el of node.querySelectorAll("*")) {
          if (el.shadowRoot) walk(el.shadowRoot);
        }
      }
    }
    walk(root);
    return out;
  }

  function metaContent(selector) {
    const el = document.querySelector(selector);
    return el ? (el.getAttribute("content") || "").trim() : "";
  }

  const isTopFrame = window.top === window.self;
  const pageTitle = (metaContent('meta[property="og:title"]') || document.title || "").trim();
  const ogImage = absoluteUrl(metaContent('meta[property="og:image"]'));
  const ogVideo = absoluteUrl(
    metaContent('meta[property="og:video:secure_url"]') || metaContent('meta[property="og:video"]')
  );

  const candidates = [];
  const seen = new Set();

  function push(item) {
    const key = item.drm_protected ? `drm:${item.url || pageTitle}` : item.url;
    if (!key || seen.has(key)) return;
    seen.add(key);
    candidates.push({
      ...item,
      referer: item.referer || window.location.href
    });
  }

  if (ogVideo) {
    push({
      url: ogVideo,
      title: pageTitle,
      poster: ogImage,
      source_type: ogVideo.toLowerCase().includes(".m3u8") ? "hls" : "direct"
    });
  }

  // Drain streams captured by MAIN-world media_hook.js (Vidstack <media-player>, fetch/XHR #EXTM3U / <MPD).
  try {
    const rawBuf = document.documentElement && document.documentElement.dataset && document.documentElement.dataset.siphonDetected;
    if (rawBuf) {
      const parsed = JSON.parse(rawBuf);
      if (Array.isArray(parsed)) {
        for (const item of parsed) {
          if (!item || !item.url) continue;
          push({
            url: item.url,
            title: item.title || pageTitle,
            poster: ogImage,
            referer: item.referer || window.location.href,
            source_type: item.source_type || "direct",
            mime_type: item.mime_type || ""
          });
        }
      }
    }
  } catch {
    // Ignore malformed dataset buffer.
  }

  const mediaElements = querySelectorAllDeep(document, "video, audio");
  for (const media of mediaElements) {
    const isAudio = media.tagName === "AUDIO";
    const hasDRM = Boolean(media.mediaKeys);
    const poster = isAudio ? ogImage : (absoluteUrl(media.getAttribute("poster")) || ogImage);
    const width = isAudio ? 0 : (media.videoWidth || 0);
    const height = isAudio ? 0 : (media.videoHeight || 0);
    const duration = Number.isFinite(media.duration) && media.duration > 0 ? media.duration : 0;

    const urls = [];
    const directSrc = absoluteUrl(media.currentSrc || media.getAttribute("src"));
    if (directSrc) urls.push(directSrc);

    for (const source of Array.from(media.querySelectorAll("source"))) {
      const src = absoluteUrl(source.getAttribute("src"));
      if (src) urls.push(src);
    }

    if (hasDRM && urls.length === 0) {
      push({
        url: window.location.href,
        title: pageTitle || "Midia protegida",
        poster,
        width,
        height,
        duration_sec: duration,
        drm_protected: true
      });
      continue;
    }

    for (const u of urls) {
      const lower = u.toLowerCase();
      push({
        url: u,
        title: pageTitle,
        poster,
        width,
        height,
        duration_sec: duration,
        drm_protected: hasDRM,
        mime_type: isAudio ? "audio/mpeg" : "",
        source_type: lower.includes(".m3u8") ? "hls" : lower.includes(".mpd") ? "dash" : "direct"
      });
    }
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

  const images = [];
  if (isTopFrame) {
    const seenImages = new Set();
    for (const img of querySelectorAllDeep(document, "img")) {
      const rect = img.getBoundingClientRect();
      const natW = img.naturalWidth || 0;
      const natH = img.naturalHeight || 0;
      if ((rect.width < 160 || rect.height < 120) && (natW < 300 || natH < 200)) {
        continue;
      }
      const fallbackUrl = pickBestSrcset(img) || absoluteUrl(img.currentSrc || img.getAttribute("src"));
      if (!fallbackUrl || seenImages.has(fallbackUrl)) continue;
      seenImages.add(fallbackUrl);

      const upgraded = upgradePinterestUrl(fallbackUrl);
      images.push({
        url: upgraded || fallbackUrl,
        fallback_url: upgraded ? fallbackUrl : "",
        preview_url: fallbackUrl,
        title: (img.getAttribute("alt") || pageTitle || "imagem").trim().slice(0, 120),
        width: natW || Math.round(rect.width),
        height: natH || Math.round(rect.height)
      });
      if (images.length >= 24) break;
    }
  }

  return {
    is_top_frame: isTopFrame,
    page_url: window.location.href,
    page_title: pageTitle,
    referer: window.location.href,
    user_agent: navigator.userAgent,
    og_image: ogImage,
    candidates,
    images
  };
})();
