const API_BASE = "http://127.0.0.1:8787";

const els = {
  backendStatus: document.getElementById("backend-status"),
  offlineHint: document.getElementById("offline-hint"),
  settingsToggleBtn: document.getElementById("settings-toggle-btn"),
  settingsBackBtn: document.getElementById("settings-back-btn"),
  powerToggleBtn: document.getElementById("power-toggle-btn"),
  powerToggleLabel: document.getElementById("power-toggle-label"),
  disabledBanner: document.getElementById("disabled-banner"),
  reenableBtn: document.getElementById("reenable-btn"),
  captureView: document.getElementById("capture-view"),
  settingsView: document.getElementById("settings-view"),
  quickSiteHost: document.getElementById("quick-site-host"),
  siteOverlayToggle: document.getElementById("site-overlay-toggle"),
  optLanguage: document.getElementById("opt-language"),
  lblLanguage: document.getElementById("lbl-language"),
  descLanguage: document.getElementById("desc-language"),
  optExtensionEnabled: document.getElementById("opt-extension-enabled"),
  optRouteDesktop: document.getElementById("opt-route-desktop"),
  lblRouteDesktop: document.getElementById("lbl-route-desktop"),
  descRouteDesktop: document.getElementById("desc-route-desktop"),
  optSiteEnabled: document.getElementById("opt-site-enabled"),
  optSiteDesc: document.getElementById("opt-site-desc"),
  overlaySettingsGroup: document.getElementById("overlay-settings-group"),
  overlayKindsList: document.getElementById("overlay-kinds-list"),
  optOverlayEnabled: document.getElementById("opt-overlay-enabled"),
  optOverlayVideo: document.getElementById("opt-overlay-video"),
  optOverlayAudio: document.getElementById("opt-overlay-audio"),
  optOverlayImages: document.getElementById("opt-overlay-images"),
  optOverlayFeaturedImages: document.getElementById("opt-overlay-featured-images"),
  loadForm: document.getElementById("load-form"),
  urlInput: document.getElementById("url-input"),
  loadBtn: document.getElementById("load-btn"),
  playlistToggle: document.getElementById("playlist-toggle"),
  stateLoading: document.getElementById("state-loading"),
  stateError: document.getElementById("state-error"),
  errorTitle: document.getElementById("error-title"),
  errorText: document.getElementById("error-text"),
  stateEmpty: document.getElementById("state-empty"),
  warningBanner: document.getElementById("warning-banner"),
  filterTabs: document.getElementById("filter-tabs"),
  videoList: document.getElementById("video-list")
};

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

const I18N = {
  "pt-BR": {
    urlLabel: "Pagina ou link da midia",
    loadBtn: "Carregar",
    playlistToggle: "Detectar playlist inteira (baixa em .zip)",
    active: "Ativo",
    paused: "Pausado",
    pausedTitle: "Extensao pausada",
    pausedText: "Os botoes nos sites e a captura automatica estao desligados.",
    reenable: "Ativar",
    siteLabel: "Site atual:",
    buttonsHere: "Botoes aqui",
    settingsTitle: "Configuracoes",
    back: "Voltar",
    langLabel: "Idioma / Language",
    langDesc: "Sincronizado com o aplicativo desktop",
    emptyTitle: "Pronto para identificar midias",
    loadingTitle: "Identificando midias na pagina...",
    tabAll: "Todos",
    tabVideos: "Videos",
    tabAudio: "Audio",
    tabPlaylists: "Playlists",
    tabImages: "Imagens",
    footnote: "As alteracoes sao aplicadas imediatamente e sincronizadas com o app."
  },
  en: {
    urlLabel: "Page or media URL",
    loadBtn: "Load",
    playlistToggle: "Detect full playlist (downloads as .zip)",
    active: "Active",
    paused: "Paused",
    pausedTitle: "Extension paused",
    pausedText: "On-page buttons and auto-capture are turned off.",
    reenable: "Enable",
    siteLabel: "Current site:",
    buttonsHere: "Buttons here",
    settingsTitle: "Settings",
    back: "Back",
    langLabel: "Language / Idioma",
    langDesc: "Synced with the desktop app",
    emptyTitle: "Ready to detect media",
    loadingTitle: "Detecting media on this page...",
    tabAll: "All",
    tabVideos: "Videos",
    tabAudio: "Audio",
    tabPlaylists: "Playlists",
    tabImages: "Images",
    footnote: "Changes apply immediately and sync with the desktop app."
  }
};

function t(key) {
  const lang = settings.language === "en" ? "en" : "pt-BR";
  return (I18N[lang] && I18N[lang][key]) || I18N["pt-BR"][key] || key;
}

function applyPopupLanguage() {
  const urlLbl = document.getElementById("url-label");
  if (urlLbl) urlLbl.textContent = t("urlLabel");
  els.loadBtn.textContent = t("loadBtn");
  const plSpan = els.playlistToggle && els.playlistToggle.nextElementSibling;
  if (plSpan) plSpan.textContent = t("playlistToggle");
  const disTitle = els.disabledBanner && els.disabledBanner.querySelector(".disabled-title");
  const disText = els.disabledBanner && els.disabledBanner.querySelector(".disabled-text");
  if (disTitle) disTitle.textContent = t("pausedTitle");
  if (disText) disText.textContent = t("pausedText");
  els.reenableBtn.textContent = t("reenable");
  const siteLbl = document.querySelector(".quick-site-label");
  if (siteLbl) siteLbl.textContent = t("siteLabel");
  const swText = document.querySelector(".switch-inline-text");
  if (swText) swText.textContent = t("buttonsHere");
  const settingsHeading = document.getElementById("settings-heading");
  if (settingsHeading) settingsHeading.textContent = t("settingsTitle");
  els.settingsBackBtn.textContent = t("back");
  if (els.lblLanguage) els.lblLanguage.textContent = t("langLabel");
  if (els.descLanguage) els.descLanguage.textContent = t("langDesc");
  const emptyTitle = els.stateEmpty && els.stateEmpty.querySelector(".state-title");
  if (emptyTitle) emptyTitle.textContent = t("emptyTitle");
  const loadingTitle = els.stateLoading && els.stateLoading.querySelector(".state-title");
  if (loadingTitle) loadingTitle.textContent = t("loadingTitle");
  const foot = document.querySelector(".settings-footnote");
  if (foot) foot.textContent = t("footnote");
  document.documentElement.lang = settings.language === "en" ? "en" : "pt-BR";
}

let activeTabId = null;
let activeTabUrl = "";
let activeTabHost = "";
let settings = { ...DEFAULT_SETTINGS };
let settingsOpen = false;
let lastVideos = [];
let lastImages = [];
let currentFilter = "all";
const activeStreams = new Map();

function hostFromUrl(rawUrl) {
  try {
    const parsed = new URL(String(rawUrl || ""));
    if (parsed.protocol !== "http:" && parsed.protocol !== "https:") return "";
    return parsed.hostname.toLowerCase();
  } catch {
    return "";
  }
}

function isCurrentSiteEnabled() {
  if (!activeTabHost) return true;
  return !settings.disabledSites.includes(activeTabHost);
}

function setSettingsOpen(open) {
  settingsOpen = Boolean(open);
  els.captureView.hidden = settingsOpen;
  els.settingsView.hidden = !settingsOpen;
  els.settingsToggleBtn.classList.toggle("is-active", settingsOpen);
  els.settingsToggleBtn.setAttribute("aria-expanded", String(settingsOpen));
}

function renderSettingsUI() {
  const extOn = Boolean(settings.extensionEnabled);
  const siteOn = isCurrentSiteEnabled();
  const overlayOn = Boolean(settings.overlayEnabled);

  els.powerToggleBtn.classList.toggle("is-on", extOn);
  els.powerToggleBtn.classList.toggle("is-off", !extOn);
  els.powerToggleBtn.setAttribute("aria-pressed", String(extOn));
  els.powerToggleBtn.setAttribute("aria-label", extOn ? "Desativar extensao" : "Ativar extensao");
  els.powerToggleBtn.title = extOn ? "Desativar extensao" : "Ativar extensao";
  els.powerToggleLabel.textContent = extOn ? t("active") : t("paused");
  if (els.optLanguage) els.optLanguage.value = settings.language === "en" ? "en" : "pt-BR";
  applyPopupLanguage();

  els.disabledBanner.hidden = extOn || settingsOpen;

  els.quickSiteHost.textContent = activeTabHost || "pagina interna";
  els.siteOverlayToggle.checked = extOn && overlayOn && siteOn;
  els.siteOverlayToggle.disabled = !extOn || !overlayOn || !activeTabHost;
  const quickLabel = els.siteOverlayToggle.closest(".switch-inline");
  if (quickLabel) {
    quickLabel.classList.toggle("is-disabled", els.siteOverlayToggle.disabled);
  }

  els.optExtensionEnabled.checked = extOn;
  if (els.optRouteDesktop) {
    els.optRouteDesktop.checked = settings.routeExtensionToDesktop !== false;
  }
  if (els.lblRouteDesktop && els.descRouteDesktop) {
    const isEn = settings.language === "en";
    els.lblRouteDesktop.textContent = isEn ? "Accelerate in Desktop" : "Acelerar no Desktop";
    els.descRouteDesktop.textContent = isEn
      ? "Sends downloads to the Windows app queue"
      : "Envia downloads para a fila do app Windows";
  }
  els.optSiteEnabled.checked = siteOn;
  els.optSiteEnabled.disabled = !extOn || !activeTabHost;
  els.optSiteDesc.textContent = activeTabHost
    ? `Permitir botoes em ${activeTabHost}`
    : "Indisponivel em paginas internas do navegador";

  els.optOverlayEnabled.checked = overlayOn;
  els.optOverlayEnabled.disabled = !extOn;
  els.overlaySettingsGroup.classList.toggle("is-dimmed", !extOn);

  const subDisabled = !extOn || !overlayOn;
  els.overlayKindsList.classList.toggle("is-dimmed", subDisabled);
  els.optOverlayVideo.checked = Boolean(settings.overlayVideo);
  els.optOverlayVideo.disabled = subDisabled;
  els.optOverlayAudio.checked = Boolean(settings.overlayAudio);
  els.optOverlayAudio.disabled = subDisabled;
  els.optOverlayImages.checked = Boolean(settings.overlayImages);
  els.optOverlayImages.disabled = subDisabled;
  els.optOverlayFeaturedImages.checked = Boolean(settings.overlayFeaturedImages);
  els.optOverlayFeaturedImages.disabled = subDisabled;
}

async function loadSettingsFromBackground() {
  try {
    const res = await chrome.runtime.sendMessage({ type: "GET_SETTINGS" });
    if (res && res.settings) {
      settings = { ...DEFAULT_SETTINGS, ...res.settings };
    }
  } catch {
    settings = { ...DEFAULT_SETTINGS };
  }
  renderSettingsUI();
}

async function updateSettings(patch) {
  try {
    const res = await chrome.runtime.sendMessage({ type: "SET_SETTINGS", patch });
    if (res && res.settings) {
      settings = { ...DEFAULT_SETTINGS, ...res.settings };
    } else {
      settings = { ...settings, ...patch };
    }
  } catch {
    settings = { ...settings, ...patch };
  }
  renderSettingsUI();
}

async function setSiteDisabled(disabled) {
  if (!activeTabHost) return;
  try {
    const res = await chrome.runtime.sendMessage({
      type: "DISABLE_SITE",
      host: activeTabHost,
      disabled: Boolean(disabled)
    });
    if (res && res.settings) {
      settings = { ...DEFAULT_SETTINGS, ...res.settings };
    }
  } catch {
    // Keep UI consistent with last known state.
  }
  renderSettingsUI();
}

function setView(view, payload = {}) {
  els.stateLoading.hidden = view !== "loading";
  els.stateError.hidden = view !== "error";
  els.stateEmpty.hidden = view !== "empty";
  els.videoList.hidden = view !== "results";
  els.filterTabs.hidden = view !== "results" || (lastVideos.length === 0 && lastImages.length === 0);
  els.warningBanner.hidden = !payload.warning;

  if (payload.warning) {
    els.warningBanner.textContent = payload.warning;
  }
  if (view === "error") {
    els.errorTitle.textContent = payload.title || "Nao foi possivel carregar";
    els.errorText.textContent = payload.text || "Verifique se a URL e publica e se o backend Go esta ativo.";
  }
  if (view === "empty" && payload.text) {
    const p = els.stateEmpty.querySelector(".state-text");
    if (p) p.textContent = payload.text;
  }
}

function formatDuration(sec) {
  const total = Math.floor(Number(sec) || 0);
  if (total <= 0) return "";
  const h = Math.floor(total / 3600);
  const m = Math.floor((total % 3600) / 60);
  const s = total % 60;
  if (h > 0) {
    return `${h}:${String(m).padStart(2, "0")}:${String(s).padStart(2, "0")}`;
  }
  return `${m}:${String(s).padStart(2, "0")}`;
}

function formatSourceType(sourceType) {
  switch (sourceType) {
    case "playlist":
      return "Playlist (.zip)";
    case "hls":
      return "HLS (.m3u8)";
    case "dash":
      return "DASH (.mpd)";
    case "ytdlp":
      return "Extrator universal";
    default:
      return "Video direto";
  }
}

function looksLikePlaylistUrl(rawUrl) {
  if (!rawUrl) return false;
  let parsed;
  try {
    parsed = new URL(String(rawUrl));
  } catch {
    return false;
  }
  if (parsed.protocol !== "https:" && parsed.protocol !== "http:") return false;
  const host = parsed.hostname.toLowerCase();
  const isYouTube =
    host === "youtube.com" ||
    host.endsWith(".youtube.com") ||
    host === "youtu.be";
  if (isYouTube && parsed.searchParams.has("list")) {
    return true;
  }
  const path = parsed.pathname.toLowerCase();
  return ["/playlist", "/sets/", "/album/", "/albums/", "/mixes/"].some((m) => path.includes(m));
}

async function checkBackend() {
  try {
    // nosemgrep: typescript.react.security.react-insecure-request.react-insecure-request -- local loopback backend only
    const res = await fetch(`${API_BASE}/api/v1/health`, {
      headers: { "X-Siphon-Client": "extension" }
    });
    if (!res.ok) throw new Error(`HTTP ${res.status}`);
    const data = await res.json();
    els.backendStatus.textContent = data.ytdlp && data.ffmpeg ? "Online" : "Online (deps?)";
    els.backendStatus.className = "status-pill status-online";
    els.offlineHint.hidden = data.ytdlp && data.ffmpeg;
    if (!data.ytdlp || !data.ffmpeg) {
      els.offlineHint.textContent = "yt-dlp ou ffmpeg nao encontrado no PATH do backend.";
    }
    return true;
  } catch {
    els.backendStatus.textContent = "Offline";
    els.backendStatus.className = "status-pill status-offline";
    els.offlineHint.hidden = false;
    return false;
  }
}

async function initActiveTab() {
  const [tab] = await chrome.tabs.query({ active: true, currentWindow: true });
  if (!tab) return;
  activeTabId = typeof tab.id === "number" ? tab.id : null;
  activeTabUrl = tab.url || "";
  activeTabHost = hostFromUrl(activeTabUrl);
  if (activeTabUrl.startsWith("http://") || activeTabUrl.startsWith("https://")) {
    els.urlInput.value = activeTabUrl;
    els.playlistToggle.checked = looksLikePlaylistUrl(activeTabUrl);
  }
}

async function collectTabContext(targetUrl) {
  const isSameTab = activeTabId !== null && activeTabUrl && targetUrl === activeTabUrl;
  if (!isSameTab) {
    return {
      page_url: targetUrl,
      referer: targetUrl,
      user_agent: navigator.userAgent,
      candidates: []
    };
  }

  let domData = { candidates: [], images: [], page_title: "", user_agent: navigator.userAgent };
  try {
    const results = await chrome.scripting.executeScript({
      target: { tabId: activeTabId, allFrames: true },
      files: ["content/scanner.js"]
    });
    if (Array.isArray(results)) {
      const mergedCandidates = [];
      const seenCand = new Set();
      let mergedImages = [];
      let topTitle = "";
      for (const frameRes of results) {
        const res = frameRes && frameRes.result;
        if (!res) continue;
        if (res.is_top_frame) {
          if (res.page_title) topTitle = res.page_title;
          if (Array.isArray(res.images) && res.images.length > 0) mergedImages = res.images;
          if (res.user_agent) domData.user_agent = res.user_agent;
        }
        if (Array.isArray(res.candidates)) {
          for (const c of res.candidates) {
            if (!c || !c.url || seenCand.has(c.url)) continue;
            seenCand.add(c.url);
            mergedCandidates.push(c);
          }
        }
      }
      domData = {
        candidates: mergedCandidates,
        images: mergedImages,
        page_title: topTitle,
        user_agent: domData.user_agent
      };
    }
  } catch {
    // Pages with restricted scripting still work via backend yt-dlp and webRequest sniffer.
  }

  let sniffed = [];
  try {
    const msg = await chrome.runtime.sendMessage({ type: "GET_TAB_MEDIA", tabId: activeTabId });
    if (msg && Array.isArray(msg.candidates)) {
      sniffed = msg.candidates;
    }
  } catch {
    // Service worker may not have captured media yet.
  }

  return {
    page_url: targetUrl,
    page_title: domData.page_title || "",
    referer: targetUrl,
    user_agent: domData.user_agent || navigator.userAgent,
    candidates: [...(domData.candidates || []), ...sniffed],
    images: domData.images || []
  };
}

function renderMedia(warning) {
  els.videoList.innerHTML = "";

  const playlists = lastVideos.filter((v) => v.is_playlist);
  const audioItems = lastVideos.filter((v) => !v.is_playlist && (v.is_audio_only || v.has_audio || !v.drm_protected));
  const regularVideos = lastVideos.filter((v) => !v.is_playlist && !v.is_audio_only);

  let mediaToShow = [];
  let imagesToShow = [];
  const preferAudio = currentFilter === "audio";
  if (currentFilter === "all") {
    mediaToShow = lastVideos;
    imagesToShow = lastImages;
  } else if (currentFilter === "videos") {
    mediaToShow = regularVideos;
  } else if (currentFilter === "audio") {
    mediaToShow = audioItems;
  } else if (currentFilter === "playlists") {
    mediaToShow = playlists;
  } else if (currentFilter === "images") {
    imagesToShow = lastImages;
  }

  if (lastVideos.length === 0 && lastImages.length === 0) {
    setView("empty", {
      text: warning || "Nenhum video, audio, playlist ou imagem encontrado nesta pagina. Se houver um player embutido, de play nele e clique em Carregar pagina novamente.",
      warning
    });
    return;
  }

  for (const video of mediaToShow) {
    els.videoList.appendChild(createVideoCard(video, { preferAudio }));
  }
  for (const imgItem of imagesToShow) {
    els.videoList.appendChild(createImageCard(imgItem));
  }
  updateTabLabels();
  setView("results", { warning });
}

function updateTabLabels() {
  const playlistsCount = lastVideos.filter((v) => v.is_playlist).length;
  const audioCount = lastVideos.filter((v) => !v.is_playlist && (v.is_audio_only || v.has_audio || !v.drm_protected)).length;
  const videoCount = lastVideos.filter((v) => !v.is_playlist && !v.is_audio_only).length;
  for (const btn of els.filterTabs.querySelectorAll(".filter-tab")) {
    const f = btn.dataset.filter;
    const isActive = f === currentFilter;
    btn.classList.toggle("is-active", isActive);
    btn.setAttribute("aria-selected", String(isActive));
    if (f === "all") btn.textContent = `${t("tabAll")} (${lastVideos.length + lastImages.length})`;
    if (f === "videos") btn.textContent = `${t("tabVideos")} (${videoCount})`;
    if (f === "audio") btn.textContent = `${t("tabAudio")} (${audioCount})`;
    if (f === "playlists") btn.textContent = `${t("tabPlaylists")} (${playlistsCount})`;
    if (f === "images") btn.textContent = `${t("tabImages")} (${lastImages.length})`;
  }
}

function createImageCard(image) {
  const card = document.createElement("article");
  card.className = "video-card";

  const thumbWrap = document.createElement("div");
  thumbWrap.className = "thumb-wrap";
  const ph = document.createElement("div");
  ph.className = "thumb-placeholder";
  ph.textContent = "Carregando previa...";
  thumbWrap.appendChild(ph);

  const previewUrl = String(image.preview_url || image.url || "").trim();
  if (previewUrl) {
    chrome.runtime.sendMessage({ type: "API_IMAGE_PREVIEW", url: previewUrl })
      .then((res) => {
        if (!thumbWrap.isConnected) return;
        if (res && res.ok && res.dataUrl && String(res.dataUrl).startsWith("data:image/")) {
          ph.remove();
          const img = document.createElement("img");
          img.className = "thumb-img thumb-img-contain";
          img.src = res.dataUrl;
          img.alt = image.title || "Imagem detectada";
          thumbWrap.prepend(img);
        } else {
          ph.textContent = "Sem previa";
        }
      })
      .catch(() => {
        if (ph.isConnected) ph.textContent = "Sem previa";
      });
  } else {
    ph.textContent = "Sem previa";
  }

  const badge = document.createElement("span");
  badge.className = "thumb-badge";
  badge.textContent = image.width > 0 && image.height > 0 ? `${image.width}x${image.height}` : "Imagem";
  thumbWrap.appendChild(badge);

  const body = document.createElement("div");
  body.className = "card-body";

  const title = document.createElement("h2");
  title.className = "video-title";
  title.textContent = image.title || "Imagem detectada";
  body.appendChild(title);

  const meta = document.createElement("div");
  meta.className = "video-meta";
  meta.textContent = image.fallback_url ? "Imagem · Versao original disponivel" : "Imagem";
  body.appendChild(meta);

  const fmtRow = document.createElement("div");
  fmtRow.className = "quality-row";
  const fmtLabel = document.createElement("label");
  fmtLabel.className = "field-label";
  fmtLabel.textContent = "Formato";
  const fmtSelect = document.createElement("select");
  fmtSelect.className = "quality-select";
  for (const [val, label] of [["original", "Original (maior qualidade)"], ["png", "Converter para PNG"], ["jpg", "Converter para JPG"]]) {
    const opt = document.createElement("option");
    opt.value = val;
    opt.textContent = label;
    fmtSelect.appendChild(opt);
  }
  fmtRow.append(fmtLabel, fmtSelect);
  body.appendChild(fmtRow);

  const statusNote = document.createElement("div");
  statusNote.className = "video-meta";
  statusNote.hidden = true;
  body.appendChild(statusNote);

  const actions = document.createElement("div");
  actions.className = "card-actions";
  const dlBtn = document.createElement("button");
  dlBtn.type = "button";
  dlBtn.className = "btn btn-primary";
  dlBtn.textContent = "Baixar imagem";

  dlBtn.addEventListener("click", async () => {
    dlBtn.disabled = true;
    dlBtn.textContent = "Preparando...";
    statusNote.hidden = true;
    try {
      // nosemgrep: typescript.react.security.react-insecure-request.react-insecure-request -- local loopback backend only
      if (settings.routeExtensionToDesktop !== false) {
        const queued = await chrome.runtime.sendMessage({
          type: "API_ENQUEUE_DESKTOP",
          payload: {
            url: image.url,
            pageUrl: activeTabUrl || image.url,
            title: image.title || "",
            kind: "image",
            source: "extension"
          }
        });
        if (queued && queued.ok) {
          statusNote.hidden = false;
          statusNote.textContent = settings.language === "en"
            ? "Sent to Siphon Desktop accelerator."
            : "Enviado para o acelerador do Siphon Desktop.";
          dlBtn.textContent = settings.language === "en" ? "Send again" : "Enviar novamente";
          return;
        }
      }

      // Fallback to browser download flow if desktop routing is off or unavailable.
      // nosemgrep: typescript.react.security.react-insecure-request.react-insecure-request -- local loopback backend only
      const res = await fetch(`${API_BASE}/api/v1/images/prepare`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          url: image.url,
          fallback_url: image.fallback_url || "",
          title: image.title || "",
          format: fmtSelect.value || "original",
          referer: activeTabUrl || image.url,
          user_agent: navigator.userAgent
        })
      });
      const data = await res.json();
      if (!res.ok) throw new Error(data.error || `HTTP ${res.status}`);

      await chrome.runtime.sendMessage({
        type: "TRIGGER_DOWNLOAD",
        url: `${API_BASE}${data.file_url}`,
        filename: data.filename || undefined
      });
      statusNote.hidden = false;
      statusNote.textContent = `Enviado para Downloads: ${data.filename}`;
      dlBtn.textContent = "Baixar novamente";
    } catch (err) {
      statusNote.hidden = false;
      statusNote.textContent = `Erro: ${err.message || "Falha ao baixar imagem"}`;
      dlBtn.textContent = "Tentar novamente";
    } finally {
      dlBtn.disabled = false;
    }
  });

  actions.appendChild(dlBtn);
  body.appendChild(actions);
  card.append(thumbWrap, body);
  return card;
}

function createVideoCard(video, opts = {}) {
  const preferAudio = Boolean(opts.preferAudio);
  const card = document.createElement("article");
  card.className = "video-card";

  const thumbWrap = document.createElement("div");
  thumbWrap.className = "thumb-wrap";

  const safeThumbPath = typeof video.thumbnail_url === "string" && /^\/api\/v1\/thumb\/[0-9a-f]{16}$/.test(video.thumbnail_url)
    ? video.thumbnail_url
    : "";
  if (safeThumbPath) {
    const img = document.createElement("img");
    img.className = "thumb-img";
    img.src = `${API_BASE}${safeThumbPath}`;
    img.alt = video.title || "Miniatura do video";
    img.loading = "eager";
    img.addEventListener("error", () => {
      img.remove();
      const ph = document.createElement("div");
      ph.className = "thumb-placeholder";
      ph.textContent = "Sem miniatura";
      thumbWrap.prepend(ph);
    });
    thumbWrap.appendChild(img);
  } else {
    const ph = document.createElement("div");
    ph.className = "thumb-placeholder";
    ph.textContent = "Sem miniatura";
    thumbWrap.appendChild(ph);
  }

  const badge = document.createElement("span");
  badge.className = video.drm_protected ? "thumb-badge thumb-badge-drm" : "thumb-badge";
  badge.textContent = video.best_resolution || "Melhor qualidade";
  thumbWrap.appendChild(badge);

  const dur = formatDuration(video.duration_sec);
  if (dur) {
    const durEl = document.createElement("span");
    durEl.className = "thumb-duration";
    durEl.textContent = dur;
    thumbWrap.appendChild(durEl);
  }

  const body = document.createElement("div");
  body.className = "card-body";

  const title = document.createElement("h2");
  title.className = "video-title";
  title.textContent = video.title || "Video detectado";
  body.appendChild(title);

  const meta = document.createElement("div");
  meta.className = "video-meta";
  meta.textContent = `${formatSourceType(video.source_type)} · ${String(video.ext || "mp4").toUpperCase()}`;
  body.appendChild(meta);

  if (video.note) {
    const note = document.createElement("p");
    note.className = "card-note";
    note.textContent = video.note;
    body.appendChild(note);
  }

  const qualityRow = document.createElement("div");
  qualityRow.className = "quality-row";
  const qualityId = `quality-${video.id}`;
  const qualityLabel = document.createElement("label");
  qualityLabel.className = "field-label";
  qualityLabel.setAttribute("for", qualityId);
  qualityLabel.textContent = "Qualidade";
  const qualitySelect = document.createElement("select");
  qualitySelect.id = qualityId;
  qualitySelect.className = "quality-select";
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
    qualitySelect.appendChild(opt);
  }
  if (preferAudio && qualities.some((q) => q.id === "audio-mp3")) {
    qualitySelect.value = "audio-mp3";
  }
  qualitySelect.disabled = Boolean(video.drm_protected);
  qualityRow.append(qualityLabel, qualitySelect);
  body.appendChild(qualityRow);

  const bitrateRow = document.createElement("div");
  bitrateRow.className = "quality-row";
  const bitrateId = `bitrate-${video.id}`;
  const bitrateLabel = document.createElement("label");
  bitrateLabel.className = "field-label";
  bitrateLabel.setAttribute("for", bitrateId);
  bitrateLabel.textContent = "Taxa de bits do audio (kbps)";
  const bitrateSelect = document.createElement("select");
  bitrateSelect.id = bitrateId;
  bitrateSelect.className = "quality-select";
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
    bitrateSelect.appendChild(opt);
  }
  const losslessNote = document.createElement("div");
  losslessNote.className = "video-meta";
  losslessNote.textContent = "Formato sem perda (taxa de bits automatica).";
  bitrateRow.append(bitrateLabel, bitrateSelect, losslessNote);
  body.appendChild(bitrateRow);

  function syncBitrateVisibility() {
    const q = qualitySelect.value || "best";
    const isLossyAudio = q === "audio-mp3" || q === "audio-m4a" || q === "audio-opus";
    const isLosslessAudio = q === "audio-wav" || q === "audio-flac";
    bitrateRow.hidden = !(isLossyAudio || isLosslessAudio);
    bitrateSelect.hidden = !isLossyAudio;
    losslessNote.hidden = !isLosslessAudio;
  }
  qualitySelect.addEventListener("change", syncBitrateVisibility);
  syncBitrateVisibility();

  const progressBlock = document.createElement("div");
  progressBlock.className = "progress-block";
  progressBlock.hidden = true;

  const track = document.createElement("div");
  track.className = "progress-track";
  const fill = document.createElement("div");
  fill.className = "progress-fill";
  track.appendChild(fill);

  const labelRow = document.createElement("div");
  labelRow.className = "progress-label";
  const stageText = document.createElement("span");
  const statsText = document.createElement("span");
  labelRow.append(stageText, statsText);
  progressBlock.append(track, labelRow);
  body.appendChild(progressBlock);

  const actions = document.createElement("div");
  actions.className = "card-actions";

  const dlBtn = document.createElement("button");
  dlBtn.type = "button";
  dlBtn.className = "btn btn-primary";
  const isAudioMode = preferAudio || video.is_audio_only;
  dlBtn.textContent = video.drm_protected
    ? "DRM nao suportado"
    : video.is_playlist
      ? "Baixar playlist (.zip)"
      : isAudioMode
        ? "Baixar audio"
        : "Baixar";
  dlBtn.disabled = Boolean(video.drm_protected);

  const audioBtn = document.createElement("button");
  audioBtn.type = "button";
  audioBtn.className = "btn btn-secondary";
  audioBtn.textContent = "Audio MP3";
  audioBtn.hidden = Boolean(video.drm_protected || isAudioMode || video.is_playlist);

  const cancelBtn = document.createElement("button");
  cancelBtn.type = "button";
  cancelBtn.className = "btn btn-danger";
  cancelBtn.textContent = "Cancelar";
  cancelBtn.hidden = true;

  actions.append(dlBtn, audioBtn, cancelBtn);
  body.appendChild(actions);

  let currentJobId = null;

  async function triggerStart(forcedQuality) {
    const chosenQuality = forcedQuality || qualitySelect.value || "best";
    dlBtn.disabled = true;
    audioBtn.disabled = true;
    dlBtn.textContent = "Iniciando...";
    progressBlock.hidden = false;
    fill.style.width = "0%";
    stageText.textContent = "Na fila";
    statsText.textContent = "";

    try {
      if (settings.routeExtensionToDesktop !== false && (video.id || video.url || video.source_url || video.page_url || activeTabUrl)) {
        const isAudioChoice = chosenQuality.startsWith("audio-") || isAudioMode;
        const kind = video.is_playlist ? "playlist" : (isAudioChoice ? "audio" : "video");
        const audioFormat = chosenQuality.startsWith("audio-") ? chosenQuality.slice(6) : "";
        const queued = await chrome.runtime.sendMessage({
          type: "API_ENQUEUE_DESKTOP",
          payload: {
            video_id: video.id || "",
            url: video.url || video.source_url || video.page_url || activeTabUrl,
            pageUrl: video.page_url || activeTabUrl || "",
            title: video.title || "",
            kind,
            quality: chosenQuality.startsWith("audio-") ? "best" : chosenQuality,
            audioFormat,
            audioBitrate: bitrateSelect.value || "0",
            source: "extension"
          }
        });
        if (queued && queued.ok) {
          fill.style.width = "100%";
          stageText.textContent = settings.language === "en"
            ? "Sent to Siphon Desktop"
            : "Enviado ao Siphon Desktop";
          statsText.textContent = queued.data && queued.data.targetDir ? queued.data.targetDir : "";
          dlBtn.disabled = false;
          audioBtn.disabled = false;
          dlBtn.textContent = settings.language === "en" ? "Send again" : "Enviar novamente";
          cancelBtn.hidden = true;
          return;
        }
      }

      // nosemgrep: typescript.react.security.react-insecure-request.react-insecure-request -- local loopback backend only
      const res = await fetch(`${API_BASE}/api/v1/downloads`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          video_id: video.id,
          quality: chosenQuality,
          audio_bitrate: bitrateSelect.value || "0"
        })
      });
      const data = await res.json();
      if (!res.ok) {
        throw new Error(data.error || `HTTP ${res.status}`);
      }
      currentJobId = data.id;
      cancelBtn.hidden = false;
      audioBtn.hidden = true;
      dlBtn.textContent = "Baixando...";
      listenDownloadEvents(data.id, {
        fill,
        stageText,
        statsText,
        dlBtn,
        cancelBtn,
        onDone: () => {
          currentJobId = null;
          cancelBtn.hidden = true;
          audioBtn.disabled = false;
          audioBtn.hidden = Boolean(video.drm_protected || isAudioMode || video.is_playlist);
        }
      });
    } catch (err) {
      stageText.textContent = "Erro";
      statsText.textContent = err.message || "Falha ao iniciar download";
      dlBtn.disabled = false;
      audioBtn.disabled = false;
      dlBtn.textContent = "Tentar novamente";
      cancelBtn.hidden = true;
    }
  }

  dlBtn.addEventListener("click", () => void triggerStart(null));
  audioBtn.addEventListener("click", () => void triggerStart("audio-mp3"));

  cancelBtn.addEventListener("click", async () => {
    if (!currentJobId) return;
    cancelBtn.disabled = true;
    try {
      // nosemgrep: typescript.react.security.react-insecure-request.react-insecure-request -- local loopback backend only
      await fetch(`${API_BASE}/api/v1/downloads/${encodeURIComponent(currentJobId)}`, {
        method: "DELETE"
      });
    } finally {
      cancelBtn.disabled = false;
    }
  });

  card.append(thumbWrap, body);
  return card;
}

function listenDownloadEvents(jobId, ui) {
  const prev = activeStreams.get(jobId);
  if (prev) prev.close();

  const source = new EventSource(`${API_BASE}/api/v1/downloads/${encodeURIComponent(jobId)}/events`);
  activeStreams.set(jobId, source);

  source.onmessage = async (event) => {
    let snap;
    try {
      snap = JSON.parse(event.data);
    } catch {
      return;
    }

    const pct = Math.max(0, Math.min(100, Number(snap.percent) || 0));
    ui.fill.style.width = `${pct}%`;

    if (snap.stage === "queued") {
      ui.stageText.textContent = "Na fila";
      ui.statsText.textContent = "";
    } else if (snap.stage === "downloading") {
      const itemLabel = snap.is_playlist && snap.item_index > 0 && snap.item_total > 0
        ? `Item ${snap.item_index}/${snap.item_total} · `
        : "";
      ui.stageText.textContent = `${itemLabel}Baixando ${pct.toFixed(0)}%`;
      const parts = [snap.speed, snap.eta ? `ETA ${snap.eta}` : ""].filter(Boolean);
      ui.statsText.textContent = parts.join(" · ");
    } else if (snap.stage === "merging") {
      ui.stageText.textContent = "Processando audio/video";
      ui.statsText.textContent = `${pct.toFixed(0)}%`;
    } else if (snap.stage === "zipping") {
      ui.stageText.textContent = "Compactando playlist (.zip)";
      ui.statsText.textContent = "98%";
    } else if (snap.stage === "ready") {
      source.close();
      activeStreams.delete(jobId);
      ui.fill.style.width = "100%";
      ui.stageText.textContent = "Enviando para Downloads";
      ui.statsText.textContent = snap.filename || "";
      ui.dlBtn.disabled = false;
      ui.dlBtn.textContent = "Baixar novamente";
      ui.onDone();

      await chrome.runtime.sendMessage({
        type: "TRIGGER_DOWNLOAD",
        url: `${API_BASE}${snap.file_url}`,
        filename: snap.filename || undefined
      });
    } else if (snap.stage === "cancelled") {
      source.close();
      activeStreams.delete(jobId);
      ui.stageText.textContent = "Cancelado";
      ui.statsText.textContent = "";
      ui.dlBtn.disabled = false;
      ui.dlBtn.textContent = "Baixar";
      ui.onDone();
    } else if (snap.stage === "error") {
      source.close();
      activeStreams.delete(jobId);
      ui.stageText.textContent = "Erro";
      ui.statsText.textContent = snap.error || "Falha no download";
      ui.dlBtn.disabled = false;
      ui.dlBtn.textContent = "Tentar novamente";
      ui.onDone();
    }
  };

  source.onerror = () => {
    source.close();
    activeStreams.delete(jobId);
    ui.stageText.textContent = "Conexao interrompida";
    ui.dlBtn.disabled = false;
    ui.dlBtn.textContent = "Tentar novamente";
    ui.onDone();
  };
}

async function runInspect(targetUrl, { force = false } = {}) {
  if (!targetUrl.startsWith("http://") && !targetUrl.startsWith("https://")) {
    setView("error", {
      title: "URL invalida",
      text: "Informe um link completo com http:// ou https://."
    });
    return;
  }

  const isSameTab = activeTabId !== null && activeTabUrl && targetUrl === activeTabUrl;

  if (!force && isSameTab) {
    try {
      const cached = await chrome.runtime.sendMessage({
        type: "GET_CACHED_INSPECT",
        tabId: activeTabId,
        pageUrl: targetUrl
      });
      // Only short-circuit from cache when real videos/audio were cached; never freeze an
      // SPA page (like animefire.one) on an image-only catalog snapshot.
      if (cached && cached.ok && cached.data && (cached.data.videos || []).length > 0) {
        lastVideos = cached.data.videos || [];
        lastImages = Array.isArray(cached.images) ? cached.images : [];
        currentFilter = "all";
        renderMedia(cached.data.warning || "");
        return;
      }
    } catch {
      // Fall through to live inspect.
    }
  }

  const online = await checkBackend();
  if (!online) {
    setView("error", {
      title: "Motor Siphon offline",
      text: "Abra o aplicativo Siphon Desktop (ele inicia o motor automaticamente em segundo plano) e tente novamente."
    });
    return;
  }

  els.loadBtn.disabled = true;
  setView("loading");

  try {
    const payload = await collectTabContext(targetUrl);
    const { images: capturedImages, ...inspectPayload } = payload;
    inspectPayload.include_playlist = Boolean(els.playlistToggle.checked || looksLikePlaylistUrl(targetUrl));

    const res = await chrome.runtime.sendMessage({
      type: "API_INSPECT",
      tabId: isSameTab ? activeTabId : undefined,
      payload: inspectPayload,
      images: Array.isArray(capturedImages) ? capturedImages : [],
      force: Boolean(force)
    });
    if (!res || !res.ok) {
      throw new Error((res && res.error) || "Falha ao identificar midias.");
    }
    const data = res.data || {};
    lastVideos = data.videos || [];
    lastImages = Array.isArray(capturedImages) && capturedImages.length > 0
      ? capturedImages
      : (Array.isArray(res.images) ? res.images : []);
    currentFilter = lastVideos.length > 0 ? "all" : (lastImages.length > 0 ? "images" : "all");
    if (isSameTab && (lastVideos.length > 0 || lastImages.length > 0)) {
      void chrome.runtime.sendMessage({
        type: "SAVE_INSPECT_CACHE",
        tabId: activeTabId,
        pageUrl: targetUrl,
        data,
        images: lastImages
      });
    }
    renderMedia(data.warning || "");
  } catch (err) {
    setView("error", {
      title: "Erro ao identificar videos",
      text: err.message || "Falha na comunicacao com o backend."
    });
  } finally {
    els.loadBtn.disabled = false;
  }
}

els.loadForm.addEventListener("submit", async (event) => {
  event.preventDefault();
  await runInspect(els.urlInput.value.trim(), { force: true });
});

els.filterTabs.addEventListener("click", (event) => {
  const btn = event.target.closest(".filter-tab");
  if (!btn || !btn.dataset.filter) return;
  currentFilter = btn.dataset.filter;
  renderMedia(els.warningBanner.hidden ? "" : els.warningBanner.textContent);
});

els.settingsToggleBtn.addEventListener("click", () => {
  setSettingsOpen(!settingsOpen);
  renderSettingsUI();
});

els.settingsBackBtn.addEventListener("click", () => {
  setSettingsOpen(false);
  renderSettingsUI();
});

els.powerToggleBtn.addEventListener("click", () => {
  void updateSettings({ extensionEnabled: !settings.extensionEnabled });
});

els.reenableBtn.addEventListener("click", () => {
  void updateSettings({ extensionEnabled: true });
});

els.siteOverlayToggle.addEventListener("change", () => {
  void setSiteDisabled(!els.siteOverlayToggle.checked);
});

els.optLanguage.addEventListener("change", () => {
  void updateSettings({ language: els.optLanguage.value === "en" ? "en" : "pt-BR" });
});

els.optExtensionEnabled.addEventListener("change", () => {
  void updateSettings({ extensionEnabled: els.optExtensionEnabled.checked });
});

if (els.optRouteDesktop) {
  els.optRouteDesktop.addEventListener("change", () => {
    void updateSettings({ routeExtensionToDesktop: els.optRouteDesktop.checked });
  });
}

els.optSiteEnabled.addEventListener("change", () => {
  void setSiteDisabled(!els.optSiteEnabled.checked);
});

els.optOverlayEnabled.addEventListener("change", () => {
  void updateSettings({ overlayEnabled: els.optOverlayEnabled.checked });
});

els.optOverlayVideo.addEventListener("change", () => {
  void updateSettings({ overlayVideo: els.optOverlayVideo.checked });
});

els.optOverlayAudio.addEventListener("change", () => {
  void updateSettings({ overlayAudio: els.optOverlayAudio.checked });
});

els.optOverlayImages.addEventListener("change", () => {
  void updateSettings({ overlayImages: els.optOverlayImages.checked });
});

els.optOverlayFeaturedImages.addEventListener("change", () => {
  void updateSettings({ overlayFeaturedImages: els.optOverlayFeaturedImages.checked });
});

window.addEventListener("unload", () => {
  for (const source of activeStreams.values()) {
    source.close();
  }
  activeStreams.clear();
});

void (async () => {
  await initActiveTab();
  const [online] = await Promise.all([checkBackend(), loadSettingsFromBackground()]);
  if (!activeTabUrl.startsWith("http://") && !activeTabUrl.startsWith("https://")) {
    return;
  }
  // 1. Only restore cached media instantaneously when real videos/audio were already found;
  // if only images were cached (e.g. SPA home page), re-inspect live so newly opened videos show up.
  try {
    const cached = await chrome.runtime.sendMessage({
      type: "GET_CACHED_INSPECT",
      tabId: activeTabId,
      pageUrl: activeTabUrl
    });
    if (cached && cached.ok && cached.data && (cached.data.videos || []).length > 0) {
      lastVideos = cached.data.videos || [];
      lastImages = Array.isArray(cached.images) ? cached.images : [];
      currentFilter = "all";
      renderMedia(cached.data.warning || "");
      return;
    }
  } catch {
    // Proceed to auto-detect below.
  }
  // 2. Automatically detect videos, audio, playlists & images if extension & backend are active.
  if (settings.extensionEnabled && online) {
    void runInspect(activeTabUrl, { force: true });
  }
})();

if (chrome.runtime && chrome.runtime.onMessage) {
  chrome.runtime.onMessage.addListener((msg) => {
    if (
      msg &&
      msg.type === "CANDIDATE_CAPTURED" &&
      activeTabId !== null &&
      msg.tabId === activeTabId &&
      lastVideos.length === 0 &&
      activeTabUrl &&
      !els.loadBtn.disabled
    ) {
      void runInspect(activeTabUrl, { force: true });
    }
  });
}
