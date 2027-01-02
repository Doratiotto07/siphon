const I18N = {
  "pt-BR": {
    navOverview: "Visao geral",
    navDownloads: "Downloads",
    navExtension: "Extensao",
    navSettings: "Configuracoes",
    langShort: "Idioma",
    overviewTitle: "Visao geral",
    overviewSubtitle: "Motor local em Go rodando em segundo plano para a extensao Siphon.",
    refresh: "Atualizar",
    extRequiredTitle: "Extensao necessaria",
    extRequiredBody: "Sem a extensao instalada no navegador, o Siphon nao consegue capturar videos, audios ou imagens das paginas.",
    installExtBtn: "Instalar extensao",
    cardBackend: "Motor Go local",
    cardExtension: "Extensao do navegador",
    ytdlpMeta: "Extrator de videos e playlists",
    ffmpegMeta: "Audio MP3/WAV/FLAC + FFprobe + MP4",
    nodeMeta: "Runtime JS para YouTube (PATH)",
    depsPanelTitle: "Motor de midia (YouTube, 4K e Audio)",
    depsPanelDesc: "Instala ou atualiza yt-dlp, FFmpeg, FFprobe e Node.js com verificacao SHA-256 no PATH do usuario (0 MB RAM em repouso).",
    installDepsBtn: "Instalar / Atualizar motor",
    installingDepsBtn: "Instalando...",
    depsBannerTitle: "Preparando motor YouTube / 4K / Audio",
    depsBannerDesc: "Instalando ferramentas ausentes (yt-dlp, FFmpeg, FFprobe, Node.js) no PATH do usuario — 0 MB RAM em repouso.",
    quickStartupTitle: "Iniciar com o Windows",
    quickStartupDesc: "Inicia o motor Siphon automaticamente ao entrar no Windows.",
    quickExtTitle: "Extensao ativa",
    quickExtDesc: "Sincronizado com a extensao no navegador em tempo real.",
    dlTitle: "Downloads acelerados",
    dlSubtitle: "Cole qualquer link ou envie videos, audios e imagens direto da extensao.",
    kindAuto: "Auto",
    kindVideo: "Video",
    kindAudio: "Audio",
    kindPlaylist: "Playlist",
    kindImage: "Imagem",
    kindFile: "Arquivo",
    addDownloadBtn: "Baixar",
    savingTo: "Salvando em:",
    filterAll: "Todos",
    filterActive: "Ativos",
    filterPaused: "Pausados",
    filterDone: "Concluidos",
    filterFailed: "Erros",
    pauseAll: "Pausar tudo",
    resumeAll: "Retomar tudo",
    clearDone: "Limpar concluidos",
    emptyDownloads: "Nenhum download nesta lista. Cole um link acima ou baixe pela extensao.",
    stateQueued: "Na fila",
    stateDownloading: "Baixando",
    stateMerging: "Processando",
    statePaused: "Pausado",
    stateCompleted: "Concluido",
    stateFailed: "Erro",
    stateCanceled: "Cancelado",
    pause: "Pausar",
    resume: "Retomar",
    retry: "Repetir",
    openFile: "Abrir",
    folder: "Pasta",
    remove: "Remover",
    unlimited: "Ilimitado",
    custom: "Custom",
    save: "Salvar",
    extTitle: "Instalar extensao no navegador",
    extSubtitle: "Baixe o pacote da extensao para o seu PC e carregue em qualquer navegador compativel com Manifest V3.",
    extDirLabel: "Pasta onde salvar e extrair",
    browse: "Procurar...",
    downloadExtractBtn: "Baixar e extrair extensao",
    openFolder: "Abrir pasta",
    stepsTitle: "Como instalar (passo a passo)",
    step1: "Clique em \"Baixar e extrair extensao\" acima. O arquivo Siphon-Extension.zip sera salvo e extraido na pasta escolhida.",
    step2: "Abra seu navegador (Chrome, Brave, Edge, Opera ou Vivaldi) e acesse a pagina de extensoes:",
    step3: "Ative o \"Modo do desenvolvedor\" (Developer mode) no canto superior direito.",
    step4: "Clique em \"Carregar sem compactacao\" (Load unpacked) e selecione a pasta Siphon-Extension extraida (onde esta manifest.json).",
    settingsTitle: "Configuracoes",
    settingsSubtitle: "Todas as opcoes abaixo sao sincronizadas automaticamente com a extensao no navegador.",
    optLangTitle: "Idioma / Language",
    optLangDesc: "Define o idioma do aplicativo desktop e da extensao.",
    optAutostartTitle: "Iniciar com o Windows",
    optAutostartDesc: "Adiciona ou remove o Siphon da inicializacao do usuario atual.",
    optStartMinTitle: "Iniciar minimizado na bandeja",
    optStartMinDesc: "Ao entrar no Windows, abre direto em segundo plano sem abrir janela.",
    optBgTitle: "Rodar em segundo plano ao fechar",
    optBgDesc: "Fechar o X mantem o acelerador e o motor ativo na bandeja do Windows.",
    optNotifyTitle: "Notificar ao concluir",
    optNotifyDesc: "Mostra aviso discreto do Windows quando um download terminar.",
    optExtTitle: "Extensao ativa",
    optExtDesc: "Ativa ou pausa os botoes nos sites e a captura automatica.",
    optRouteDesktopTitle: "Enviar downloads da extensao para o Desktop",
    optRouteDesktopDesc: "Usa o acelerador multi-conexao e salva direto na pasta escolhida abaixo.",
    accelSectionTitle: "Downloads e acelerador",
    optDownloadDirLabel: "Pasta e disco para salvar downloads",
    optOrganizeTitle: "Organizar em subpastas por tipo",
    optOrganizeDesc: "Separa automaticamente em Videos, Audio, Images, Playlists e Files.",
    optBandTitle: "Limite de banda (MB/s)",
    optConnsTitle: "Conexoes por download",
    optConnsDesc: "Mais conexoes aceleram arquivos grandes e segmentos HLS/DASH (1 a 16).",
    optMaxConcTitle: "Downloads simultaneos",
    optMaxConcDesc: "Quantidade maxima de arquivos baixando ao mesmo tempo (1 a 6).",
    optEncoderTitle: "Aceleracao de video (GPU / CPU)",
    optEncoderDesc: "Testa automaticamente NVIDIA, Intel e AMD; usa CPU caso nao haja GPU compativel.",
    encAuto: "Auto (recomendado)",
    reprobeBtn: "Testar",
    hwAvailable: "Disponivel",
    hwUnavailable: "Indisponivel",
    overlaySectionTitle: "Botoes nos sites",
    optOverlayTitle: "Mostrar botoes flutuantes",
    optOverlayDesc: "Exibe controles discretos diretamente nas paginas.",
    optVideoTitle: "Videos",
    optVideoDesc: "Players de video e botao redondo ao lado do sino no YouTube.",
    optAudioTitle: "Audio",
    optAudioDesc: "Players de audio com controles na pagina.",
    optImagesTitle: "Imagens (ao passar o mouse)",
    optImagesDesc: "Mostra o botao apenas na imagem sob o cursor.",
    optFeaturedTitle: "Fixar em imagem em destaque",
    optFeaturedDesc: "Mantem o botao visivel apenas na foto principal (ex.: /pin/).",
    disabledSitesTitle: "Sites silenciados",
    addSiteBtn: "Adicionar",
    online: "Online",
    offline: "Offline",
    connected: "Conectada",
    waiting: "Aguardando",
    installed: "Instalado",
    missing: "Ausente",
    noSites: "Nenhum site silenciado.",
    extWaitingMeta: "Instale e abra o navegador com a extensao Siphon",
    extConnectedMeta: "Extensao respondendo ao motor local",
    checkUpdatesBtn: "Verificar atualizacoes",
    checkingUpdates: "Verificando...",
    updateAvailableTitle: "Nova atualizacao disponivel",
    updateAvailableDesc: "Uma nova versao do Siphon foi publicada no GitHub Releases. Suas configuracoes serao preservadas.",
    seeWhatsNew: "Ver novidades",
    updateNowBtn: "Atualizar agora",
    laterBtn: "Depois",
    updatesSectionTitle: "Atualizacoes do aplicativo",
    updatesStatusLabel: "Versao instalada",
    updatesStatusDesc: "Verifica automaticamente novas versoes no GitHub Releases.",
    updatesUpToDate: "Voce ja esta na versao mais recente.",
    updatesFoundPrefix: "Nova versao disponivel no GitHub Releases:",
    whatsNewCurrentBtn: "Novidades",
    viewOnGithub: "Ver no GitHub",
    gotItBtn: "Entendi",
    modalBadgeUpdated: "Atualizado",
    modalBadgeAvailable: "Nova versao",
    modalBadgeCurrent: "Versao atual",
    modalTitleUpdated: "Siphon atualizado com sucesso!",
    modalTitleAvailable: "Novidades da nova versao",
    modalTitleCurrent: "Novidades desta versao",
    modalSubUpgraded: "Voce atualizou de v{from} para v{to}. Veja o que mudou:",
    modalSubAvailable: "Versao v{to} disponivel no GitHub Releases.",
    modalSubCurrent: "Resumo das melhorias incluidas na v{to}.",
    categoriesHeading: "CATEGORIAS",
    catVideos: "Videos",
    catAudio: "Audio",
    catPlaylists: "Playlists",
    catImages: "Imagens",
    catFiles: "Arquivos",
    speedLimitTitle: "LIMITE DE BANDA",
    addLinkHeroBtn: "+ ADD LINK",
    inspectorDetails: "DETALHES",
    inspectorActivity: "ATIVIDADE",
    factStatus: "STATUS:",
    factSize: "TAMANHO:",
    factSpeed: "VELOCIDADE:",
    factConn: "CONEXOES:",
    factGpu: "GPU:",
    factFolder: "PASTA:"
  },
  en: {
    navOverview: "Overview",
    navDownloads: "Downloads",
    navExtension: "Extension",
    navSettings: "Settings",
    langShort: "Language",
    overviewTitle: "Overview",
    overviewSubtitle: "Local Go engine running in the background for the Siphon extension.",
    refresh: "Refresh",
    extRequiredTitle: "Extension required",
    extRequiredBody: "Without the browser extension installed, Siphon cannot capture videos, audio or images from pages.",
    installExtBtn: "Install extension",
    cardBackend: "Local Go engine",
    cardExtension: "Browser extension",
    ytdlpMeta: "Video and playlist extractor",
    ffmpegMeta: "MP3/WAV/FLAC audio + FFprobe + MP4",
    nodeMeta: "JS runtime for YouTube (PATH)",
    depsPanelTitle: "Media engine (YouTube, 4K & Audio)",
    depsPanelDesc: "Installs or updates yt-dlp, FFmpeg, FFprobe and Node.js with SHA-256 verification to user PATH (0 MB idle RAM).",
    installDepsBtn: "Install / Update engine",
    installingDepsBtn: "Installing...",
    depsBannerTitle: "Setting up YouTube / 4K / Audio engine",
    depsBannerDesc: "Installing missing tools (yt-dlp, FFmpeg, FFprobe, Node.js) to user PATH — 0 MB idle RAM.",
    quickStartupTitle: "Start with Windows",
    quickStartupDesc: "Launch Siphon automatically when signing into Windows.",
    quickExtTitle: "Extension active",
    quickExtDesc: "Synced live with the browser extension.",
    dlTitle: "Accelerated downloads",
    dlSubtitle: "Paste any link or send videos, audio and images straight from the extension.",
    kindAuto: "Auto",
    kindVideo: "Video",
    kindAudio: "Audio",
    kindPlaylist: "Playlist",
    kindImage: "Image",
    kindFile: "File",
    addDownloadBtn: "Download",
    savingTo: "Saving to:",
    filterAll: "All",
    filterActive: "Active",
    filterPaused: "Paused",
    filterDone: "Completed",
    filterFailed: "Failed",
    pauseAll: "Pause all",
    resumeAll: "Resume all",
    clearDone: "Clear completed",
    emptyDownloads: "No downloads in this view. Paste a link above or download from the extension.",
    stateQueued: "Queued",
    stateDownloading: "Downloading",
    stateMerging: "Processing",
    statePaused: "Paused",
    stateCompleted: "Completed",
    stateFailed: "Failed",
    stateCanceled: "Canceled",
    pause: "Pause",
    resume: "Resume",
    retry: "Retry",
    openFile: "Open",
    folder: "Folder",
    remove: "Remove",
    unlimited: "Unlimited",
    custom: "Custom",
    save: "Save",
    extTitle: "Install browser extension",
    extSubtitle: "Extract the extension bundle to your PC and load it into any Manifest V3 browser.",
    extDirLabel: "Folder to save and extract",
    browse: "Browse...",
    downloadExtractBtn: "Download & extract extension",
    openFolder: "Open folder",
    stepsTitle: "How to install (step by step)",
    step1: "Click \"Download & extract extension\" above. Siphon-Extension.zip will be saved and extracted to your chosen folder.",
    step2: "Open your browser (Chrome, Brave, Edge, Opera or Vivaldi) and go to the extensions page:",
    step3: "Enable \"Developer mode\" in the top-right corner.",
    step4: "Click \"Load unpacked\" and select the extracted Siphon-Extension folder (containing manifest.json).",
    settingsTitle: "Settings",
    settingsSubtitle: "All options below stay automatically synced with your browser extension.",
    optLangTitle: "Language / Idioma",
    optLangDesc: "Sets the language for both the desktop app and the extension.",
    optAutostartTitle: "Start with Windows",
    optAutostartDesc: "Adds or removes Siphon from the current user's startup items.",
    optStartMinTitle: "Start minimized to tray",
    optStartMinDesc: "When starting with Windows, stay hidden in the tray without opening a window.",
    optBgTitle: "Keep running in background on close",
    optBgDesc: "Closing the window keeps the accelerator and local engine running in the tray.",
    optNotifyTitle: "Notify on completion",
    optNotifyDesc: "Show a Windows notification when a download finishes.",
    optExtTitle: "Extension active",
    optExtDesc: "Enables or pauses on-page buttons and automatic capture.",
    optRouteDesktopTitle: "Route extension downloads to Desktop",
    optRouteDesktopDesc: "Uses the multi-connection accelerator and saves directly to your chosen folder.",
    accelSectionTitle: "Downloads & accelerator",
    optDownloadDirLabel: "Download folder & drive",
    optOrganizeTitle: "Organize into subfolders by type",
    optOrganizeDesc: "Automatically sorts into Videos, Audio, Images, Playlists and Files.",
    optBandTitle: "Bandwidth limit (MB/s)",
    optConnsTitle: "Connections per download",
    optConnsDesc: "More connections speed up large files and HLS/DASH segments (1 to 16).",
    optMaxConcTitle: "Simultaneous downloads",
    optMaxConcDesc: "Maximum number of concurrent downloads (1 to 6).",
    optEncoderTitle: "Video acceleration (GPU / CPU)",
    optEncoderDesc: "Auto-probes NVIDIA, Intel and AMD; falls back to CPU when no GPU matches.",
    encAuto: "Auto (recommended)",
    reprobeBtn: "Test",
    hwAvailable: "Available",
    hwUnavailable: "Unavailable",
    overlaySectionTitle: "On-page buttons",
    optOverlayTitle: "Show floating buttons",
    optOverlayDesc: "Displays subtle controls directly on websites.",
    optVideoTitle: "Videos",
    optVideoDesc: "Video players and the round button beside YouTube's bell.",
    optAudioTitle: "Audio",
    optAudioDesc: "Audio players with on-page controls.",
    optImagesTitle: "Images (on hover)",
    optImagesDesc: "Shows the button only on the hovered image.",
    optFeaturedTitle: "Pin on featured image",
    optFeaturedDesc: "Keep the button visible on the main photo only (e.g. /pin/).",
    disabledSitesTitle: "Muted sites",
    addSiteBtn: "Add",
    online: "Online",
    offline: "Offline",
    connected: "Connected",
    waiting: "Waiting",
    installed: "Installed",
    missing: "Missing",
    noSites: "No muted sites.",
    extWaitingMeta: "Install and open a browser with the Siphon extension",
    extConnectedMeta: "Extension is responding to the local engine",
    checkUpdatesBtn: "Check for updates",
    checkingUpdates: "Checking...",
    updateAvailableTitle: "New update available",
    updateAvailableDesc: "A new Siphon release is available on GitHub Releases. Your settings will be preserved.",
    seeWhatsNew: "What's new",
    updateNowBtn: "Update now",
    laterBtn: "Later",
    updatesSectionTitle: "Application updates",
    updatesStatusLabel: "Installed version",
    updatesStatusDesc: "Automatically checks GitHub Releases for new versions.",
    updatesUpToDate: "You are already on the latest version.",
    updatesFoundPrefix: "New release available on GitHub Releases:",
    whatsNewCurrentBtn: "What's new",
    viewOnGithub: "View on GitHub",
    gotItBtn: "Got it",
    modalBadgeUpdated: "Updated",
    modalBadgeAvailable: "New version",
    modalBadgeCurrent: "Current version",
    modalTitleUpdated: "Siphon updated successfully!",
    modalTitleAvailable: "What's new in this update",
    modalTitleCurrent: "What's new in this version",
    modalSubUpgraded: "Upgraded from v{from} to v{to}. Here is what changed:",
    modalSubAvailable: "Version v{to} is ready on GitHub Releases.",
    modalSubCurrent: "Highlights included in v{to}.",
    categoriesHeading: "CATEGORIES",
    catVideos: "Videos",
    catAudio: "Audio",
    catPlaylists: "Playlists",
    catImages: "Images",
    catFiles: "Files",
    speedLimitTitle: "SPEED LIMIT",
    addLinkHeroBtn: "+ ADD LINK",
    inspectorDetails: "DETAILS",
    inspectorActivity: "ACTIVITY",
    factStatus: "STATUS:",
    factSize: "SIZE:",
    factSpeed: "SPEED:",
    factConn: "CONN:",
    factGpu: "GPU:",
    factFolder: "FOLDER:"
  }
};

const api = window.go && window.go.main && window.go.main.App;

let state = {
  language: "pt-BR",
  startWithWindows: false,
  startMinimized: true,
  runInBackground: true,
  notifyOnComplete: true,
  extensionEnabled: true,
  routeExtensionToDesktop: true,
  disabledSites: [],
  overlayEnabled: true,
  overlayVideo: true,
  overlayAudio: true,
  overlayImages: true,
  overlayFeaturedImages: false,
  downloadDir: "",
  organizeByType: true,
  maxConcurrentDownloads: 3,
  connectionsPerDownload: 8,
  bandwidthLimitKBps: 0,
  videoEncoder: "auto"
};

let queueSnap = { items: [], activeCount: 0, totalSpeedBytesPerS: 0, bandwidthLimitKBps: 0, downloadDir: "" };
let drives = [];
let hwCaps = null;
let dlFilter = "all";
let dlCategory = ""; // "" | video | audio | playlist | image | file
let dlSearch = "";
let selectedDownloadId = "";
let speedHistory = new Array(36).fill(0);
let orbPhase = 0;
let orbFillRatio = 0.42;
let lastExportDir = "";
let latestUpdateInfo = null;
let updateBannerDismissedFor = "";
let activeModalMode = ""; // "post-update" | "available" | "current"
let activeModalReleaseUrl = "";
let postUpdateChecked = false;
let activeView = "downloads";
let trayHidden = false;
let uiVisible = !document.hidden;
let orbTimerId = null;
let statusTimerId = null;
let lastAppliedLang = "";
let lastSettingsSig = "";
let lastDrivesSig = "";
let lastHwSig = "";
let lastDrivesFetchAt = 0;
let lastRosePct = -1;
let lastSparklineSig = "";
let roseWheelRefs = null;
let orbBufferCache = null;
const downloadCardMap = new Map();

function t(key) {
  const dict = I18N[state.language] || I18N["pt-BR"];
  return dict[key] || I18N["pt-BR"][key] || key;
}

function formatBytes(bytes) {
  const b = Number(bytes) || 0;
  if (b <= 0) return "0 B";
  if (b >= 1024 * 1024 * 1024) return `${(b / (1024 * 1024 * 1024)).toFixed(2)} GB`;
  if (b >= 1024 * 1024) return `${(b / (1024 * 1024)).toFixed(1)} MB`;
  if (b >= 1024) return `${(b / 1024).toFixed(0)} KB`;
  return `${b} B`;
}

function formatSpeed(bps) {
  const v = Number(bps) || 0;
  if (v >= 1024 * 1024) return `${(v / (1024 * 1024)).toFixed(2)} MB/s`;
  if (v >= 1024) return `${(v / 1024).toFixed(0)} KB/s`;
  return "0,0 MB/s";
}

function formatLimitBadge(kbps) {
  const k = Number(kbps) || 0;
  if (k <= 0) return t("unlimited");
  const mb = k / 1024;
  return `${mb % 1 === 0 ? mb.toFixed(0) : mb.toFixed(1)} MB/s (${(mb * 8).toFixed(0)} Mbps)`;
}

function switchView(viewName) {
  activeView = viewName || "downloads";
  for (const btn of document.querySelectorAll(".nav-item")) {
    btn.classList.toggle("is-active", btn.dataset.view === activeView);
  }
  for (const sec of document.querySelectorAll(".view")) {
    sec.hidden = sec.id !== `view-${activeView}`;
  }
  if (activeView === "settings" && (Date.now() - lastDrivesFetchAt > 30000 || drives.length === 0)) {
    void refreshDrivesOnly();
  }
  if (activeView === "downloads" && uiVisible) {
    drawPixelOrb();
    drawSparkline(true);
  }
  syncBackgroundTimers();
}

function applyLanguage(force = false, skipDownloads = false) {
  const lang = state.language === "en" ? "en" : "pt-BR";
  const langChanged = force || lang !== lastAppliedLang;
  if (langChanged) {
    lastAppliedLang = lang;
    document.documentElement.lang = lang;
    for (const el of document.querySelectorAll("[data-i18n]")) {
      const key = el.getAttribute("data-i18n");
      if (key) el.textContent = t(key);
    }
    renderUpdateBanner();
  }
  renderBandwidthHint();
  if (langChanged && !skipDownloads) {
    renderDownloads(false);
  }
}

function renderBandwidthHint() {
  const k = Number(state.bandwidthLimitKBps) || 0;
  const el = document.getElementById("opt-band-hint");
  if (!el) return;
  if (k <= 0) {
    el.textContent = state.language === "en"
      ? "0 = unlimited (uses full available bandwidth)"
      : "0 = sem limite (usa toda a banda disponivel)";
  } else {
    const mb = k / 1024;
    const mbps = (mb * 8).toFixed(1);
    el.textContent = state.language === "en"
      ? `Active cap: ${mb.toFixed(1)} MB/s (~${mbps} Mbps)`
      : `Limite ativo: ${mb.toFixed(1)} MB/s (~${mbps} Mbps)`;
  }
}

function renderDrives(force = false) {
  const row = document.getElementById("settings-drives-row");
  if (!row) return;
  const curVol = (state.downloadDir || "").slice(0, 2).toUpperCase();
  const sig = `${curVol}|${drives.map((d) => `${d.root}:${d.freeGB.toFixed(0)}`).join(",")}`;
  if (!force && sig === lastDrivesSig) return;
  lastDrivesSig = sig;
  row.innerHTML = "";
  for (const d of drives) {
    const btn = document.createElement("button");
    btn.type = "button";
    btn.className = "drive-chip" + (d.root.slice(0, 2).toUpperCase() === curVol ? " is-active" : "");
    btn.textContent = `${d.root} ${d.freeGB.toFixed(0)} GB`;
    btn.title = `${d.label || d.root} (${d.freeGB.toFixed(1)} / ${d.totalGB.toFixed(0)} GB)`;
    btn.addEventListener("click", () => {
      const nextDir = `${d.root}Siphon Downloads`;
      document.getElementById("opt-download-dir").value = nextDir;
      void savePatch({ downloadDir: nextDir });
    });
    row.appendChild(btn);
  }
}

function renderSettings(force = false, skipDownloads = false) {
  const sig = JSON.stringify(state);
  if (!force && sig === lastSettingsSig) {
    return;
  }
  lastSettingsSig = sig;
  document.getElementById("sidebar-lang").value = state.language;
  document.getElementById("opt-lang").value = state.language;
  document.getElementById("quick-autostart").checked = Boolean(state.startWithWindows);
  document.getElementById("opt-autostart").checked = Boolean(state.startWithWindows);
  document.getElementById("opt-start-minimized").checked = Boolean(state.startMinimized);
  document.getElementById("opt-run-bg").checked = Boolean(state.runInBackground);
  document.getElementById("opt-notify").checked = Boolean(state.notifyOnComplete);
  document.getElementById("quick-ext-enabled").checked = Boolean(state.extensionEnabled);
  document.getElementById("opt-ext-enabled").checked = Boolean(state.extensionEnabled);
  document.getElementById("opt-route-desktop").checked = Boolean(state.routeExtensionToDesktop);
  document.getElementById("opt-overlay-enabled").checked = Boolean(state.overlayEnabled);
  document.getElementById("opt-overlay-video").checked = Boolean(state.overlayVideo);
  document.getElementById("opt-overlay-audio").checked = Boolean(state.overlayAudio);
  document.getElementById("opt-overlay-images").checked = Boolean(state.overlayImages);
  document.getElementById("opt-overlay-featured").checked = Boolean(state.overlayFeaturedImages);
  document.getElementById("opt-organize").checked = Boolean(state.organizeByType);
  document.getElementById("opt-conns").value = String(state.connectionsPerDownload || 8);
  document.getElementById("opt-max-conc").value = String(state.maxConcurrentDownloads || 3);

  const dlDirInput = document.getElementById("opt-download-dir");
  if (document.activeElement !== dlDirInput && state.downloadDir) {
    dlDirInput.value = state.downloadDir;
  }
  const destEl = document.getElementById("dl-dest-path");
  if (destEl && state.downloadDir) {
    destEl.textContent = state.downloadDir;
  }

  const kbps = Number(state.bandwidthLimitKBps) || 0;
  const preset = document.getElementById("opt-band-preset");
  const presetValues = ["0", "1024", "2048", "5120", "10240", "25600"];
  preset.value = presetValues.includes(String(kbps)) ? String(kbps) : "custom";
  const mbInput = document.getElementById("opt-band-mb");
  if (document.activeElement !== mbInput) {
    mbInput.value = kbps > 0 ? String(Number((kbps / 1024).toFixed(2))) : "0";
  }

  // Sync sidebar pixel speed-limit slider + toggle
  const speedSteps = [0, 1024, 2048, 5120, 10240, 25600, 51200];
  const sbToggle = document.getElementById("sidebar-limit-toggle");
  const sbRange = document.getElementById("sidebar-limit-range");
  const sbLabel = document.getElementById("sidebar-limit-label");
  if (sbToggle) sbToggle.checked = kbps > 0;
  if (sbRange && document.activeElement !== sbRange) {
    let idx = 0;
    for (let i = 0; i < speedSteps.length; i++) {
      if (kbps >= speedSteps[i]) idx = i;
    }
    sbRange.value = String(idx);
  }
  if (sbLabel) {
    sbLabel.textContent = kbps > 0 ? `${(kbps / 1024).toFixed(kbps % 1024 === 0 ? 0 : 1)} MB/s` : t("unlimited");
  }

  const sitesList = document.getElementById("disabled-sites-list");
  sitesList.innerHTML = "";
  const sites = Array.isArray(state.disabledSites) ? state.disabledSites : [];
  if (sites.length === 0) {
    const empty = document.createElement("span");
    empty.className = "card-meta";
    empty.textContent = t("noSites");
    sitesList.appendChild(empty);
  } else {
    for (const host of sites) {
      const tag = document.createElement("span");
      tag.className = "site-tag";
      const label = document.createElement("span");
      label.textContent = host;
      const rm = document.createElement("button");
      rm.type = "button";
      rm.textContent = "x";
      rm.addEventListener("click", () => {
        void savePatch({ disabledSites: sites.filter((s) => s !== host) });
      });
      tag.append(label, rm);
      sitesList.appendChild(tag);
    }
  }

  renderDrives();
  renderHardware();
  applyLanguage(force, skipDownloads);
}

function renderHardware(force = false) {
  const row = document.getElementById("hw-chips-row");
  const sel = document.getElementById("opt-encoder");
  if (sel) sel.value = state.videoEncoder || "auto";
  if (!row) return;
  const list = (hwCaps && Array.isArray(hwCaps.encoders)) ? hwCaps.encoders : [];
  const sig = `${state.language}|${list.map((e) => `${e.id}:${e.available ? 1 : 0}`).join(",")}`;
  if (!force && sig === lastHwSig) return;
  lastHwSig = sig;
  row.innerHTML = "";
  for (const enc of list) {
    const chip = document.createElement("span");
    chip.className = "hw-chip " + (enc.available ? "is-ok" : "is-off");
    const prefix = enc.available ? t("hwAvailable") : t("hwUnavailable");
    chip.textContent = `${enc.label}: ${prefix}`;
    if (enc.detail) chip.title = enc.detail;
    row.appendChild(chip);
  }
}

function stateLabel(st) {
  switch (st) {
    case "queued": return t("stateQueued");
    case "downloading": return t("stateDownloading");
    case "merging": return t("stateMerging");
    case "paused": return t("statePaused");
    case "completed": return t("stateCompleted");
    case "failed": return t("stateFailed");
    case "canceled": return t("stateCanceled");
    default: return st;
  }
}

function createPixelKindIcon(kind) {
  const ns = "http://www.w3.org/2000/svg";
  const svg = document.createElementNS(ns, "svg");
  svg.setAttribute("width", "20");
  svg.setAttribute("height", "20");
  svg.setAttribute("viewBox", "0 0 16 16");
  svg.setAttribute("shape-rendering", "crispEdges");
  svg.setAttribute("aria-hidden", "true");
  const addRect = (x, y, w, h, fill) => {
    const r = document.createElementNS(ns, "rect");
    r.setAttribute("x", String(x));
    r.setAttribute("y", String(y));
    r.setAttribute("width", String(w));
    r.setAttribute("height", String(h));
    r.setAttribute("fill", fill || "currentColor");
    svg.appendChild(r);
  };
  const k = String(kind || "file").toLowerCase();
  if (k === "video") {
    addRect(1, 3, 14, 2);
    addRect(1, 11, 14, 2);
    addRect(1, 3, 2, 10);
    addRect(13, 3, 2, 10);
    const poly = document.createElementNS(ns, "polygon");
    poly.setAttribute("points", "6,5 11,8 6,11");
    poly.setAttribute("fill", "currentColor");
    svg.appendChild(poly);
  } else if (k === "audio") {
    addRect(6, 2, 8, 2);
    addRect(6, 2, 2, 9);
    addRect(12, 2, 2, 8);
    addRect(3, 10, 5, 4);
    addRect(9, 9, 5, 4);
  } else if (k === "playlist") {
    addRect(2, 3, 12, 2);
    addRect(2, 7, 9, 2);
    addRect(2, 11, 9, 2);
    addRect(12, 7, 2, 6, "#f97316");
  } else if (k === "image") {
    addRect(1, 2, 14, 2);
    addRect(1, 12, 14, 2);
    addRect(1, 2, 2, 12);
    addRect(13, 2, 2, 12);
    addRect(4, 5, 2, 2, "#ffb347");
    addRect(3, 10, 4, 2);
    addRect(6, 8, 4, 4);
    addRect(10, 9, 3, 3);
  } else {
    addRect(3, 2, 7, 2);
    addRect(10, 4, 3, 2);
    addRect(3, 2, 2, 12);
    addRect(11, 4, 2, 10);
    addRect(3, 12, 10, 2);
    addRect(6, 7, 4, 2, "#ffb347");
  }
  return svg;
}

function initRoseWheel(svg) {
  const ns = "http://www.w3.org/2000/svg";
  while (svg.firstChild) svg.removeChild(svg.firstChild);

  const cx = 90;
  const cy = 90;
  const petals = 16;

  // Outer dark-bronze gothic spiked wheel ring
  const outerRing = document.createElementNS(ns, "circle");
  outerRing.setAttribute("cx", String(cx));
  outerRing.setAttribute("cy", String(cy));
  outerRing.setAttribute("r", "76");
  outerRing.setAttribute("fill", "#0b080c");
  outerRing.setAttribute("stroke", "#a98661");
  outerRing.setAttribute("stroke-width", "5");
  svg.appendChild(outerRing);

  const outerRim = document.createElementNS(ns, "circle");
  outerRim.setAttribute("cx", String(cx));
  outerRim.setAttribute("cy", String(cy));
  outerRim.setAttribute("r", "80");
  outerRim.setAttribute("fill", "none");
  outerRim.setAttribute("stroke", "#443326");
  outerRim.setAttribute("stroke-width", "2");
  svg.appendChild(outerRim);

  // 8 cardinal gothic pixel spikes
  for (let s = 0; s < 8; s++) {
    const a = (s * Math.PI) / 4 - Math.PI / 2;
    const x1 = cx + Math.cos(a) * 78;
    const y1 = cy + Math.sin(a) * 78;
    const x2 = cx + Math.cos(a) * 87;
    const y2 = cy + Math.sin(a) * 87;
    const spike = document.createElementNS(ns, "line");
    spike.setAttribute("x1", x1.toFixed(1));
    spike.setAttribute("y1", y1.toFixed(1));
    spike.setAttribute("x2", x2.toFixed(1));
    spike.setAttribute("y2", y2.toFixed(1));
    spike.setAttribute("stroke", "#cfa97c");
    spike.setAttribute("stroke-width", "3");
    svg.appendChild(spike);
  }

  const petalEls = [];
  const hiEls = [];
  // 16 faceted stained-glass jewel petals created once and updated in-place
  for (let i = 0; i < petals; i++) {
    const angle = (i / petals) * Math.PI * 2 - Math.PI / 2 + Math.PI / petals;
    const aL = angle - (Math.PI / petals) * 0.72;
    const aR = angle + (Math.PI / petals) * 0.72;
    const rIn = 39;
    const rMid = 56;
    const rOut = 70;

    const p1 = `${(cx + Math.cos(angle) * rIn).toFixed(1)},${(cy + Math.sin(angle) * rIn).toFixed(1)}`;
    const p2 = `${(cx + Math.cos(aL) * rMid).toFixed(1)},${(cy + Math.sin(aL) * rMid).toFixed(1)}`;
    const p3 = `${(cx + Math.cos(angle) * rOut).toFixed(1)},${(cy + Math.sin(angle) * rOut).toFixed(1)}`;
    const p4 = `${(cx + Math.cos(aR) * rMid).toFixed(1)},${(cy + Math.sin(aR) * rMid).toFixed(1)}`;

    const petal = document.createElementNS(ns, "polygon");
    petal.setAttribute("points", `${p1} ${p2} ${p3} ${p4}`);
    petal.setAttribute("fill", "#1c1720");
    petal.setAttribute("stroke", "#5e4636");
    petal.setAttribute("stroke-width", "1.2");
    svg.appendChild(petal);
    petalEls.push(petal);

    const hi = document.createElementNS(ns, "rect");
    hi.setAttribute("x", (cx + Math.cos(angle) * (rMid - 2) - 2).toFixed(1));
    hi.setAttribute("y", (cy + Math.sin(angle) * (rMid - 2) - 2).toFixed(1));
    hi.setAttribute("width", "4");
    hi.setAttribute("height", "4");
    hi.setAttribute("fill", "#ffe09e");
    hi.style.display = "none";
    svg.appendChild(hi);
    hiEls.push(hi);
  }

  // Inner dark obsidian core ring
  const innerRing = document.createElementNS(ns, "circle");
  innerRing.setAttribute("cx", String(cx));
  innerRing.setAttribute("cy", String(cy));
  innerRing.setAttribute("r", "34");
  innerRing.setAttribute("fill", "#110d12");
  innerRing.setAttribute("stroke", "#a98661");
  innerRing.setAttribute("stroke-width", "4");
  svg.appendChild(innerRing);

  return { petalEls, hiEls, lastLitCount: -1 };
}

function renderRoseWheel(percent) {
  const svg = document.getElementById("rose-wheel-svg");
  const pctEl = document.getElementById("insp-percent");
  const rounded = Math.round(Math.min(100, Math.max(0, Number(percent) || 0)));
  if (rounded === lastRosePct && roseWheelRefs) return;
  lastRosePct = rounded;
  if (pctEl) pctEl.textContent = `${rounded}%`;
  if (!svg) return;

  if (!roseWheelRefs) {
    roseWheelRefs = initRoseWheel(svg);
  }
  const litCount = Math.round((rounded / 100) * 16);
  if (litCount === roseWheelRefs.lastLitCount) return;
  roseWheelRefs.lastLitCount = litCount;

  for (let i = 0; i < 16; i++) {
    const isLit = i < litCount;
    const petal = roseWheelRefs.petalEls[i];
    const hi = roseWheelRefs.hiEls[i];
    petal.setAttribute("fill", isLit ? (i % 2 === 0 ? "#f97316" : "#ff8c24") : "#1c1720");
    petal.setAttribute("stroke", isLit ? "#ffe09e" : "#5e4636");
    petal.setAttribute("stroke-width", isLit ? "1.6" : "1.2");
    hi.style.display = isLit ? "" : "none";
  }
}

function setPixelRGBA(buf, idx, r, g, b, a = 255) {
  buf[idx] = r;
  buf[idx + 1] = g;
  buf[idx + 2] = b;
  buf[idx + 3] = a;
}

function initOrbCache(canvas) {
  const ctx = canvas.getContext("2d", { alpha: true });
  if (!ctx) return null;
  const w = canvas.width;
  const h = canvas.height;
  const cx = w / 2;
  const cy = h / 2;
  const imgData = ctx.createImageData(w, h);
  const basePixels = new Uint8ClampedArray(w * h * 4);
  const innerPixels = [];

  for (let y = 0; y < h; y++) {
    for (let x = 0; x < w; x++) {
      const dx = x - cx + 0.5;
      const dy = y - cy + 0.5;
      const dist = Math.sqrt(dx * dx + dy * dy);
      const off = (y * w + x) * 4;
      if (dist > 20.5 && dist <= 22.2) {
        setPixelRGBA(basePixels, off, 11, 8, 12);
      } else if (dist > 17.5 && dist <= 20.5) {
        const shade = dx + dy;
        if (shade < -6) setPixelRGBA(basePixels, off, 207, 169, 124);
        else if (shade < 6) setPixelRGBA(basePixels, off, 140, 107, 79);
        else setPixelRGBA(basePixels, off, 68, 51, 38);
      } else if (dist > 16.0 && dist <= 17.5) {
        setPixelRGBA(basePixels, off, 18, 13, 18);
      } else if (dist <= 16.0) {
        innerPixels.push(x, y, off);
      }
    }
  }

  // Cardinal orange pixel gems on the bronze frame (N, S, E, W)
  const gems = [[23, 2], [23, 44], [2, 23], [44, 23]];
  const paintRect = (rx, ry, rw, rh, r, g, b) => {
    for (let py = ry; py < ry + rh; py++) {
      if (py < 0 || py >= h) continue;
      for (let px = rx; px < rx + rw; px++) {
        if (px < 0 || px >= w) continue;
        setPixelRGBA(basePixels, (py * w + px) * 4, r, g, b);
      }
    }
  };
  for (const [gx, gy] of gems) {
    paintRect(gx - 1, gy - 1, 4, 4, 11, 8, 12);
    paintRect(gx, gy, 2, 2, 249, 115, 22);
    paintRect(gx, gy, 1, 1, 255, 224, 158);
  }

  return { ctx, w, h, cx, cy, rInner: 16, imgData, basePixels, innerPixels: new Int32Array(innerPixels), waveByX: new Int8Array(w) };
}

function drawPixelOrb() {
  const canvas = document.getElementById("orb-canvas");
  if (!canvas) return;
  if (!orbBufferCache) {
    orbBufferCache = initOrbCache(canvas);
    if (!orbBufferCache) return;
  }

  const { ctx, w, h, cy, rInner, imgData, basePixels, innerPixels, waveByX } = orbBufferCache;
  const data = imgData.data;
  data.set(basePixels);

  const fillLevelY = cy + rInner - Math.round(orbFillRatio * (rInner * 2));
  for (let x = 0; x < w; x++) {
    waveByX[x] = Math.round(Math.sin(x * 0.45 + orbPhase) * 1.4);
  }

  const bottomY = cy + rInner;
  for (let i = 0; i < innerPixels.length; i += 3) {
    const x = innerPixels[i];
    const y = innerPixels[i + 1];
    const off = innerPixels[i + 2];
    const surfY = fillLevelY + waveByX[x];
    if (y < surfY) {
      if (x >= 13 && x <= 17 && y >= 13 && y <= 16 && (x + y) < 31) {
        setPixelRGBA(data, off, 216, 197, 178);
      } else if (((x + y) & 3) === 0) {
        setPixelRGBA(data, off, 36, 29, 38);
      } else {
        setPixelRGBA(data, off, 24, 19, 27);
      }
    } else if (y === surfY) {
      setPixelRGBA(data, off, 255, 224, 158);
    } else if (y === surfY + 1) {
      setPixelRGBA(data, off, 255, 179, 71);
    } else {
      const denom = bottomY - surfY;
      const depth = (y - surfY) / (denom > 1 ? denom : 1);
      const dither = ((x + y) & 1) === 0;
      if (depth < 0.35) {
        if (dither) setPixelRGBA(data, off, 255, 140, 36);
        else setPixelRGBA(data, off, 249, 115, 22);
      } else if (depth < 0.72) {
        if (dither) setPixelRGBA(data, off, 249, 115, 22);
        else setPixelRGBA(data, off, 194, 65, 12);
      } else {
        if (dither) setPixelRGBA(data, off, 154, 52, 18);
        else setPixelRGBA(data, off, 107, 34, 5);
      }
    }
  }

  // Rising pixel bubbles inside the orange liquid
  const b1x = 20 + Math.round(Math.sin(orbPhase * 0.7) * 3);
  const b1y = Math.max(fillLevelY + 2, Math.min(36, 36 - Math.floor((orbPhase * 3) % 14)));
  const b2x = 28 + Math.round(Math.cos(orbPhase * 0.9) * 2);
  const b2y = Math.max(fillLevelY + 3, Math.min(35, 35 - Math.floor(((orbPhase + 2) * 2.5) % 12)));
  for (let dy = 0; dy < 2; dy++) {
    for (let dx = 0; dx < 2; dx++) {
      const px = b1x + dx;
      const py = b1y + dy;
      if (px >= 0 && px < w && py >= 0 && py < h) {
        setPixelRGBA(data, (py * w + px) * 4, 255, 224, 158);
      }
    }
  }
  if (b2x >= 0 && b2x < w && b2y >= 0 && b2y < h) {
    setPixelRGBA(data, (b2y * w + b2x) * 4, 255, 224, 158);
  }

  ctx.putImageData(imgData, 0, 0);
}

function drawSparkline(force = false) {
  const canvas = document.getElementById("sparkline-canvas");
  if (!canvas) return;
  const sig = speedHistory.join(",");
  if (!force && sig === lastSparklineSig) return;
  lastSparklineSig = sig;
  const ctx = canvas.getContext("2d");
  if (!ctx) return;

  const w = canvas.width;
  const h = canvas.height;
  ctx.fillStyle = "#0b080c";
  ctx.fillRect(0, 0, w, h);

  // Subtle retro pixel grid
  ctx.fillStyle = "#221a21";
  for (let gx = 0; gx < w; gx += 12) ctx.fillRect(gx, 0, 1, h);
  for (let gy = 0; gy < h; gy += 9) ctx.fillRect(0, gy, w, 1);

  const maxVal = Math.max(1024 * 1024, ...speedHistory); // at least 1 MB/s scale
  const stepX = w / Math.max(1, speedHistory.length - 1);

  // Filled ember area beneath jagged pixel peaks
  for (let i = 0; i < speedHistory.length; i++) {
    const x = Math.round(i * stepX);
    const nextX = Math.round((i + 1) * stepX);
    const ratio = Math.min(1, Math.max(0, speedHistory[i] / maxVal));
    const y = Math.max(3, Math.min(h - 3, h - 3 - Math.round(ratio * (h - 7))));
    const barW = Math.max(2, nextX - x);

    for (let py = y; py < h - 1; py += 2) {
      ctx.fillStyle = py < y + 4 ? "rgba(249, 115, 22, 0.42)" : "rgba(194, 65, 12, 0.22)";
      ctx.fillRect(x, py, barW, 1);
    }
    ctx.fillStyle = "#ff8c24";
    ctx.fillRect(x, y, barW, 2);
    if (ratio > 0.05) {
      ctx.fillStyle = "#ffe09e";
      ctx.fillRect(x, y, Math.min(2, barW), 1);
    }
  }
}

function activeHardwareLabel() {
  const pref = (state.videoEncoder || "auto").toUpperCase();
  if (hwCaps && Array.isArray(hwCaps.encoders)) {
    const chosen = hwCaps.encoders.find((e) => e.id === state.videoEncoder && e.available)
      || hwCaps.encoders.find((e) => e.available && e.id !== "cpu")
      || hwCaps.encoders.find((e) => e.available);
    if (chosen) return chosen.id.toUpperCase() + " / X64";
  }
  return pref === "AUTO" ? "GPU / X64" : `${pref} / X64`;
}

function renderInspector(allItems) {
  let target = allItems.find((it) => it.id === selectedDownloadId);
  if (!target) {
    target = allItems.find((it) => it.state === "downloading" || it.state === "merging")
      || allItems[0]
      || null;
    if (target) selectedDownloadId = target.id;
  }

  const titleEl = document.getElementById("insp-title");
  const statusEl = document.getElementById("insp-status");
  const sizeEl = document.getElementById("insp-size");
  const speedEl = document.getElementById("insp-speed");
  const connsEl = document.getElementById("insp-conns");
  const gpuEl = document.getElementById("insp-gpu");
  const folderEl = document.getElementById("insp-folder");
  const actEl = document.getElementById("insp-activity");

  if (!target) {
    if (titleEl) titleEl.textContent = "SIPHON ENGINE";
    renderRoseWheel(0);
    if (statusEl) statusEl.textContent = t("online").toUpperCase();
    if (sizeEl) sizeEl.textContent = "--";
    if (speedEl) speedEl.textContent = "0.0 MB/S";
    if (connsEl) connsEl.textContent = `${state.connectionsPerDownload || 8}X`;
    if (gpuEl) gpuEl.textContent = activeHardwareLabel();
    if (folderEl) folderEl.textContent = state.downloadDir || queueSnap.downloadDir || "--";
    if (actEl) {
      actEl.textContent = state.language === "en"
        ? "Ready to accelerate video, audio, playlist and image downloads."
        : "Pronto para acelerar videos, audios, playlists e imagens.";
    }
    return;
  }

  const pct = Math.min(100, Math.max(0, Number(target.percent) || 0));
  if (titleEl) {
    titleEl.textContent = target.filename || target.title || target.url;
    titleEl.title = target.finalPath || target.url;
  }
  renderRoseWheel(pct);
  if (statusEl) statusEl.textContent = stateLabel(target.state).toUpperCase();
  if (sizeEl) {
    sizeEl.textContent = target.totalBytes > 0
      ? `${formatBytes(target.downloadedBytes)} / ${formatBytes(target.totalBytes)}`
      : (target.downloadedBytes > 0 ? formatBytes(target.downloadedBytes) : "--");
  }
  if (speedEl) speedEl.textContent = target.speedText ? target.speedText.toUpperCase() : "0.0 MB/S";
  if (connsEl) connsEl.textContent = `${target.connections || state.connectionsPerDownload || 8}X`;
  if (gpuEl) gpuEl.textContent = activeHardwareLabel();
  if (folderEl) {
    folderEl.textContent = target.targetDir || state.downloadDir || "--";
    folderEl.title = target.finalPath || target.targetDir || "";
  }
  if (actEl) {
    if (target.error) {
      actEl.textContent = target.error;
    } else if (target.state === "completed") {
      actEl.textContent = state.language === "en"
        ? `Saved cleanly to ${target.finalPath || target.targetDir}.`
        : `Salvo com sucesso em ${target.finalPath || target.targetDir}.`;
    } else if (target.state === "downloading") {
      actEl.textContent = state.language === "en"
        ? `Accelerating ${target.connections || 8} streams at ${target.speedText || "full speed"}.`
        : `Acelerando ${target.connections || 8} conexoes em ${target.speedText || "velocidade maxima"}.`;
    } else {
      actEl.textContent = `${stateLabel(target.state)} · ${(target.source || "desktop").toUpperCase()}`;
    }
  }
}

function createDownloadCard(it) {
  const card = document.createElement("article");
  card.className = "dl-card";
  card.dataset.dlId = it.id;
  card.addEventListener("click", (e) => {
    if (e.target && e.target.closest("button")) return;
    selectedDownloadId = card.dataset.dlId || "";
    renderDownloads(false);
  });

  const badgeFrame = document.createElement("div");
  badgeFrame.className = "dl-badge-frame";
  badgeFrame.appendChild(createPixelKindIcon(it.kind));

  const mainCol = document.createElement("div");
  mainCol.className = "dl-card-main";

  const top = document.createElement("div");
  top.className = "dl-card-top";
  const titleEl = document.createElement("div");
  titleEl.className = "dl-card-title";
  const topRight = document.createElement("div");
  topRight.className = "dl-card-top-right";
  const rightMetaEl = document.createElement("span");
  topRight.appendChild(rightMetaEl);
  top.append(titleEl, topRight);

  const spearRow = document.createElement("div");
  spearRow.className = "dl-spear-row";
  const pctLabelEl = document.createElement("span");
  pctLabelEl.className = "dl-pct-label";
  const track = document.createElement("div");
  track.className = "dl-progress-track";
  const fillEl = document.createElement("div");
  fillEl.className = "dl-progress-fill";
  track.appendChild(fillEl);
  spearRow.append(pctLabelEl, track);

  const foot = document.createElement("div");
  foot.className = "dl-card-foot";
  const metaEl = document.createElement("span");
  const actionsEl = document.createElement("div");
  actionsEl.className = "dl-card-actions";
  foot.append(metaEl, actionsEl);

  const errEl = document.createElement("div");
  errEl.className = "dl-err-msg";
  errEl.hidden = true;

  mainCol.append(top, spearRow, foot, errEl);
  card.append(badgeFrame, mainCol);

  return {
    card,
    badgeFrame,
    titleEl,
    rightMetaEl,
    pctLabelEl,
    fillEl,
    metaEl,
    actionsEl,
    errEl,
    lastKind: String(it.kind || "file"),
    lastActionKey: ""
  };
}

function updateDownloadCard(ref, it) {
  const pct = Math.min(100, Math.max(0, Number(it.percent) || 0));
  const isDone = it.state === "completed";

  ref.card.classList.toggle("is-selected", it.id === selectedDownloadId);
  ref.badgeFrame.classList.toggle("is-done", isDone);
  const kindStr = String(it.kind || "file");
  if (ref.lastKind !== kindStr) {
    ref.lastKind = kindStr;
    ref.badgeFrame.innerHTML = "";
    ref.badgeFrame.appendChild(createPixelKindIcon(it.kind));
  }

  const nextTitle = it.filename || it.title || it.url;
  if (ref.titleEl.textContent !== nextTitle) ref.titleEl.textContent = nextTitle;
  const nextTip = it.finalPath || it.url || "";
  if (ref.titleEl.title !== nextTip) ref.titleEl.title = nextTip;

  let nextRightMeta;
  if (isDone) {
    nextRightMeta = `DONE · ${formatBytes(it.totalBytes || it.downloadedBytes)}`;
  } else if (it.speedText) {
    nextRightMeta = `${it.speedText.toUpperCase()} · ${it.connections || 1}X`;
  } else {
    nextRightMeta = `${stateLabel(it.state).toUpperCase()} · ${it.connections || 1}X`;
  }
  if (ref.rightMetaEl.textContent !== nextRightMeta) ref.rightMetaEl.textContent = nextRightMeta;

  ref.pctLabelEl.classList.toggle("is-done", isDone);
  const nextPctText = `${Math.round(pct)}%`;
  if (ref.pctLabelEl.textContent !== nextPctText) ref.pctLabelEl.textContent = nextPctText;

  ref.fillEl.classList.toggle("is-zero", pct <= 0.2);
  ref.fillEl.classList.toggle("is-done", isDone);
  ref.fillEl.classList.toggle("is-err", !isDone && it.state === "failed");
  ref.fillEl.classList.toggle("is-paused", !isDone && it.state === "paused");
  const nextWidth = `${pct.toFixed(1)}%`;
  if (ref.fillEl.style.width !== nextWidth) ref.fillEl.style.width = nextWidth;

  const metaParts = [stateLabel(it.state)];
  if (it.totalBytes > 0) metaParts.push(`${formatBytes(it.downloadedBytes)} / ${formatBytes(it.totalBytes)}`);
  else if (it.downloadedBytes > 0) metaParts.push(formatBytes(it.downloadedBytes));
  if (it.etaText) metaParts.push(`ETA ${it.etaText}`);
  const nextMeta = metaParts.join(" · ");
  if (ref.metaEl.textContent !== nextMeta) ref.metaEl.textContent = nextMeta;

  const actionKey = `${state.language}|${it.state}|${it.finalPath || ""}|${it.targetDir || ""}`;
  if (ref.lastActionKey !== actionKey) {
    ref.lastActionKey = actionKey;
    ref.actionsEl.innerHTML = "";
    const mkBtn = (label, fn) => {
      const b = document.createElement("button");
      b.type = "button";
      b.className = "btn btn-secondary btn-xs";
      b.textContent = label;
      b.addEventListener("click", (e) => {
        e.stopPropagation();
        fn();
      });
      return b;
    };
    const itemId = it.id;
    const itemFinal = it.finalPath;
    const itemFolder = it.finalPath || it.targetDir;
    if (it.state === "downloading" || it.state === "queued" || it.state === "merging") {
      ref.actionsEl.appendChild(mkBtn(t("pause"), () => api && api.PauseDownload(itemId)));
    } else if (it.state === "paused") {
      ref.actionsEl.appendChild(mkBtn(t("resume"), () => api && api.ResumeDownload(itemId)));
    } else if (it.state === "failed" || it.state === "canceled") {
      ref.actionsEl.appendChild(mkBtn(t("retry"), () => api && api.RetryDownload(itemId)));
    }
    if (isDone && itemFinal) {
      ref.actionsEl.appendChild(mkBtn(t("openFile"), () => api && api.OpenFileInOS(itemFinal)));
    }
    if (itemFolder) {
      ref.actionsEl.appendChild(mkBtn(t("folder"), () => api && api.OpenFolder(itemFolder)));
    }
    ref.actionsEl.appendChild(mkBtn(t("remove"), () => api && api.RemoveDownload(itemId, false)));
  }

  if (it.error) {
    ref.errEl.hidden = false;
    if (ref.errEl.textContent !== it.error) ref.errEl.textContent = it.error;
  } else {
    ref.errEl.hidden = true;
    ref.errEl.textContent = "";
  }
}

function renderDownloads(recordSpeedSample = true) {
  const allItems = Array.isArray(queueSnap.items) ? queueSnap.items : [];
  const badge = document.getElementById("nav-dl-badge");
  const activeCount = Number(queueSnap.activeCount) || 0;
  badge.hidden = activeCount <= 0;
  badge.textContent = String(activeCount);

  // Update category counts in left sidebar
  const counts = { video: 0, audio: 0, playlist: 0, image: 0, file: 0 };
  let queuedCount = 0;
  let pctSum = 0;
  let activeForPct = 0;
  for (const it of allItems) {
    const k = String(it.kind || "file").toLowerCase();
    if (Object.prototype.hasOwnProperty.call(counts, k)) counts[k] += 1;
    else counts.file += 1;
    if (it.state === "queued") queuedCount += 1;
    if (it.state === "downloading" || it.state === "merging") {
      pctSum += Math.min(100, Math.max(0, Number(it.percent) || 0));
      activeForPct += 1;
    }
  }
  for (const k of Object.keys(counts)) {
    const el = document.getElementById(`cat-count-${k}`);
    if (el) el.textContent = String(counts[k]);
  }
  for (const cBtn of document.querySelectorAll(".cat-item")) {
    cBtn.classList.toggle("is-active", Boolean(dlCategory) && cBtn.dataset.cat === dlCategory);
  }

  // Hero speed readout + sparkline sample + orb fill
  const bps = Number(queueSnap.totalSpeedBytesPerS) || 0;
  const speedNumEl = document.getElementById("dl-speed-badge");
  const speedUnitEl = document.getElementById("dl-speed-unit");
  if (bps >= 1024 * 1024) {
    if (speedNumEl) speedNumEl.textContent = (bps / (1024 * 1024)).toFixed(1);
    if (speedUnitEl) speedUnitEl.textContent = "MB/S";
  } else if (bps >= 1024) {
    if (speedNumEl) speedNumEl.textContent = (bps / 1024).toFixed(0);
    if (speedUnitEl) speedUnitEl.textContent = "KB/S";
  } else {
    if (speedNumEl) speedNumEl.textContent = "0.0";
    if (speedUnitEl) speedUnitEl.textContent = "MB/S";
  }

  const metaEl = document.getElementById("hero-queue-meta");
  if (metaEl) {
    metaEl.textContent = state.language === "en"
      ? `${activeCount} active · ${queuedCount} queued · ${allItems.length} total`
      : `${activeCount} ativos · ${queuedCount} na fila · ${allItems.length} no total`;
  }

  if (recordSpeedSample && (bps > 0 || speedHistory[speedHistory.length - 1] !== 0)) {
    speedHistory.push(bps);
    if (speedHistory.length > 36) speedHistory.shift();
  }
  if (uiVisible && activeView === "downloads") {
    drawSparkline();
  }

  const nextFillRatio = activeForPct > 0
    ? Math.max(0.18, Math.min(0.92, (pctSum / activeForPct) / 100))
    : (allItems.some((it) => it.state === "completed") ? 0.62 : 0.42);
  const fillChanged = Math.abs(nextFillRatio - orbFillRatio) > 0.005;
  orbFillRatio = nextFillRatio;
  if (uiVisible && activeView === "downloads" && (fillChanged || !orbBufferCache)) {
    drawPixelOrb();
  }
  syncBackgroundTimers();

  const limitEl = document.getElementById("dl-limit-badge");
  if (limitEl) limitEl.textContent = formatLimitBadge(queueSnap.bandwidthLimitKBps);
  if (queueSnap.downloadDir) {
    document.getElementById("dl-dest-path").textContent = queueSnap.downloadDir;
  }

  renderInspector(allItems);

  const list = document.getElementById("downloads-list");
  const query = dlSearch.trim().toLowerCase();
  const filtered = allItems.filter((it) => {
    if (dlCategory && String(it.kind || "file").toLowerCase() !== dlCategory) return false;
    if (query) {
      const hay = `${it.filename || ""} ${it.title || ""} ${it.url || ""}`.toLowerCase();
      if (!hay.includes(query)) return false;
    }
    if (dlFilter === "all") return true;
    if (dlFilter === "active") return it.state === "downloading" || it.state === "queued" || it.state === "merging";
    if (dlFilter === "paused") return it.state === "paused";
    if (dlFilter === "completed") return it.state === "completed";
    if (dlFilter === "failed") return it.state === "failed" || it.state === "canceled";
    return true;
  });

  if (filtered.length === 0) {
    downloadCardMap.clear();
    let emptyEl = list.querySelector(".dl-empty");
    if (!emptyEl || list.children.length !== 1) {
      list.innerHTML = "";
      emptyEl = document.createElement("div");
      emptyEl.className = "dl-empty";
      list.appendChild(emptyEl);
    }
    const emptyText = t("emptyDownloads");
    if (emptyEl.textContent !== emptyText) emptyEl.textContent = emptyText;
    return;
  }

  const staleEmpty = list.querySelector(".dl-empty");
  if (staleEmpty) staleEmpty.remove();

  const keepIds = new Set();
  for (const it of filtered) keepIds.add(it.id);
  for (const [id, ref] of downloadCardMap.entries()) {
    if (!keepIds.has(id)) {
      ref.card.remove();
      downloadCardMap.delete(id);
    }
  }

  for (let i = 0; i < filtered.length; i++) {
    const it = filtered[i];
    let ref = downloadCardMap.get(it.id);
    if (!ref) {
      ref = createDownloadCard(it);
      downloadCardMap.set(it.id, ref);
    }
    updateDownloadCard(ref, it);
    const curAtIdx = list.children[i];
    if (curAtIdx !== ref.card) {
      list.insertBefore(ref.card, curAtIdx || null);
    }
  }
}

function renderStatus(st) {
  if (!st) return;
  document.getElementById("app-version").textContent = `v${st.version}`;
  const tbVer = document.getElementById("titlebar-version");
  if (tbVer) tbVer.textContent = `v${st.version}`;
  const dot = document.getElementById("sidebar-dot");
  dot.className = st.backendRunning ? "dot is-online" : "dot is-offline";
  document.getElementById("sidebar-status-text").textContent = st.backendRunning ? t("online") : t("offline");

  document.getElementById("stat-backend").textContent = st.backendRunning ? t("online") : t("offline");
  const pillBe = document.getElementById("pill-backend");
  pillBe.textContent = st.backendRunning ? "OK" : "ERR";
  pillBe.className = st.backendRunning ? "pill is-ok" : "pill is-err";
  document.getElementById("stat-addr").textContent = st.backendError || st.backendAddr;

  document.getElementById("stat-ext").textContent = st.extensionConnected ? t("connected") : t("waiting");
  const pillExt = document.getElementById("pill-ext");
  pillExt.textContent = st.extensionConnected ? "OK" : "!";
  pillExt.className = st.extensionConnected ? "pill is-ok" : "pill is-warn";
  document.getElementById("stat-ext-meta").textContent = st.extensionConnected ? t("extConnectedMeta") : t("extWaitingMeta");
  document.getElementById("ext-warning-banner").hidden = Boolean(st.extensionConnected);

  document.getElementById("stat-ytdlp").textContent = st.ytdlpInstalled ? (st.ytdlpVersion || t("installed")) : t("missing");
  const pillYt = document.getElementById("pill-ytdlp");
  pillYt.textContent = st.ytdlpInstalled ? "OK" : "!";
  pillYt.className = st.ytdlpInstalled ? "pill is-ok" : "pill is-warn";

  const ffAllOk = Boolean(st.ffmpegInstalled && st.ffprobeInstalled);
  document.getElementById("stat-ffmpeg").textContent = ffAllOk ? t("installed") : t("missing");
  const pillFf = document.getElementById("pill-ffmpeg");
  pillFf.textContent = ffAllOk ? "OK" : "!";
  pillFf.className = ffAllOk ? "pill is-ok" : "pill is-warn";

  const statNode = document.getElementById("stat-node");
  const pillNode = document.getElementById("pill-node");
  if (statNode && pillNode) {
    statNode.textContent = st.nodeInstalled ? (st.nodeVersion || t("installed")) : t("missing");
    pillNode.textContent = st.nodeInstalled ? "OK" : "!";
    pillNode.className = st.nodeInstalled ? "pill is-ok" : "pill is-warn";
  }

  const installDepsBtn = document.getElementById("install-deps-btn");
  if (installDepsBtn) {
    installDepsBtn.disabled = Boolean(st.depsInstalling);
    installDepsBtn.textContent = st.depsInstalling ? t("installingDepsBtn") : t("installDepsBtn");
  }

  const extInput = document.getElementById("ext-dir-input");
  if (!extInput.value && st.defaultExtDir) {
    extInput.value = st.defaultExtDir;
  }
}

async function savePatch(patch) {
  state = { ...state, ...patch };
  renderSettings();
  if (api && api.SaveSettings) {
    try {
      const saved = await api.SaveSettings(state);
      if (saved) {
        state = { ...state, ...saved };
        renderSettings();
      }
    } catch (err) {
      console.error("SaveSettings failed:", err);
    }
  }
}

async function refreshStatusOnly() {
  if (!api || !api.GetStatus) return;
  try {
    const st = await api.GetStatus();
    renderStatus(st);
  } catch (err) {
    console.error("refreshStatusOnly failed:", err);
  }
}

async function refreshDrivesOnly() {
  if (!api || !api.ListDrives) return;
  try {
    const drv = await api.ListDrives();
    if (Array.isArray(drv)) {
      drives = drv;
      lastDrivesFetchAt = Date.now();
      renderDrives();
    }
  } catch (err) {
    console.error("refreshDrivesOnly failed:", err);
  }
}

async function refreshAll() {
  if (!api) return;
  try {
    const [st, cfg, snap, drv, hw] = await Promise.all([
      api.GetStatus(),
      api.GetSettings(),
      api.GetQueueSnapshot ? api.GetQueueSnapshot() : null,
      api.ListDrives ? api.ListDrives() : [],
      api.DetectHardware ? api.DetectHardware(false) : null
    ]);
    if (cfg) state = { ...state, ...cfg };
    if (Array.isArray(drv)) {
      drives = drv;
      lastDrivesFetchAt = Date.now();
    }
    if (snap) queueSnap = snap;
    if (hw) hwCaps = hw;
    renderSettings(false, true);
    renderStatus(st);
    renderDownloads(false);
  } catch (err) {
    console.error("refreshAll failed:", err);
  }
}

for (const btn of document.querySelectorAll(".nav-item")) {
  btn.addEventListener("click", () => switchView(btn.dataset.view));
}

for (const pill of document.querySelectorAll(".filter-pill")) {
  pill.addEventListener("click", () => {
    dlFilter = pill.dataset.filter || "all";
    for (const p of document.querySelectorAll(".filter-pill")) {
      p.classList.toggle("is-active", p === pill);
    }
    renderDownloads();
  });
}

document.getElementById("go-ext-btn").addEventListener("click", () => switchView("extension"));
document.getElementById("refresh-status-btn").addEventListener("click", () => void refreshAll());

document.getElementById("enqueue-form").addEventListener("submit", async (e) => {
  e.preventDefault();
  if (!api || !api.EnqueueDownload) return;
  const errBox = document.getElementById("enqueue-error");
  errBox.hidden = true;
  const urlInput = document.getElementById("enqueue-url");
  const url = urlInput.value.trim();
  if (!url) return;
  try {
    await api.EnqueueDownload({
      url,
      kind: document.getElementById("enqueue-kind").value,
      connections: Number(document.getElementById("enqueue-conns").value) || 0,
      source: "desktop"
    });
    urlInput.value = "";
    const snap = await api.GetQueueSnapshot();
    if (snap) {
      queueSnap = snap;
      renderDownloads();
    }
  } catch (err) {
    errBox.textContent = String(err && err.message ? err.message : err);
    errBox.hidden = false;
  }
});

document.getElementById("dl-open-dest-btn").addEventListener("click", () => {
  if (api && api.OpenFolder) {
    void api.OpenFolder(state.downloadDir || queueSnap.downloadDir || "");
  }
});
document.getElementById("pause-all-btn").addEventListener("click", () => api && api.PauseAllDownloads());
document.getElementById("resume-all-btn").addEventListener("click", () => api && api.ResumeAllDownloads());
document.getElementById("clear-done-btn").addEventListener("click", () => api && api.ClearCompletedDownloads());

document.getElementById("sidebar-lang").addEventListener("change", (e) => void savePatch({ language: e.target.value }));
document.getElementById("opt-lang").addEventListener("change", (e) => void savePatch({ language: e.target.value }));
document.getElementById("quick-autostart").addEventListener("change", (e) => void savePatch({ startWithWindows: e.target.checked }));
document.getElementById("opt-autostart").addEventListener("change", (e) => void savePatch({ startWithWindows: e.target.checked }));
document.getElementById("opt-start-minimized").addEventListener("change", (e) => void savePatch({ startMinimized: e.target.checked }));
document.getElementById("opt-run-bg").addEventListener("change", (e) => void savePatch({ runInBackground: e.target.checked }));
document.getElementById("opt-notify").addEventListener("change", (e) => void savePatch({ notifyOnComplete: e.target.checked }));
document.getElementById("quick-ext-enabled").addEventListener("change", (e) => void savePatch({ extensionEnabled: e.target.checked }));
document.getElementById("opt-ext-enabled").addEventListener("change", (e) => void savePatch({ extensionEnabled: e.target.checked }));
document.getElementById("opt-route-desktop").addEventListener("change", (e) => void savePatch({ routeExtensionToDesktop: e.target.checked }));
document.getElementById("opt-overlay-enabled").addEventListener("change", (e) => void savePatch({ overlayEnabled: e.target.checked }));
document.getElementById("opt-overlay-video").addEventListener("change", (e) => void savePatch({ overlayVideo: e.target.checked }));
document.getElementById("opt-overlay-audio").addEventListener("change", (e) => void savePatch({ overlayAudio: e.target.checked }));
document.getElementById("opt-overlay-images").addEventListener("change", (e) => void savePatch({ overlayImages: e.target.checked }));
document.getElementById("opt-overlay-featured").addEventListener("change", (e) => void savePatch({ overlayFeaturedImages: e.target.checked }));
document.getElementById("opt-organize").addEventListener("change", (e) => void savePatch({ organizeByType: e.target.checked }));
document.getElementById("opt-conns").addEventListener("change", (e) => void savePatch({ connectionsPerDownload: Number(e.target.value) || 8 }));
document.getElementById("opt-max-conc").addEventListener("change", (e) => void savePatch({ maxConcurrentDownloads: Number(e.target.value) || 3 }));
document.getElementById("opt-encoder").addEventListener("change", (e) => void savePatch({ videoEncoder: e.target.value || "auto" }));
document.getElementById("reprobe-hw-btn").addEventListener("click", async () => {
  if (!api || !api.DetectHardware) return;
  const btn = document.getElementById("reprobe-hw-btn");
  btn.disabled = true;
  try {
    hwCaps = await api.DetectHardware(true);
    renderHardware();
  } finally {
    btn.disabled = false;
  }
});

// Frameless window controls
const winMinBtn = document.getElementById("win-min-btn");
const winMaxBtn = document.getElementById("win-max-btn");
const winCloseBtn = document.getElementById("win-close-btn");
if (winMinBtn) winMinBtn.addEventListener("click", () => {
  uiVisible = false;
  syncBackgroundTimers();
  if (window.runtime && window.runtime.WindowMinimise) window.runtime.WindowMinimise();
  if (api && api.NotifyWindowMinimized) void api.NotifyWindowMinimized();
});
if (winMaxBtn) winMaxBtn.addEventListener("click", () => window.runtime && window.runtime.WindowToggleMaximise && window.runtime.WindowToggleMaximise());
if (winCloseBtn) winCloseBtn.addEventListener("click", () => window.runtime && window.runtime.Quit && window.runtime.Quit());

document.getElementById("opt-band-preset").addEventListener("change", (e) => {
  if (e.target.value === "custom") return;
  const kbps = Number(e.target.value) || 0;
  document.getElementById("opt-band-mb").value = kbps > 0 ? String(kbps / 1024) : "0";
  void savePatch({ bandwidthLimitKBps: kbps });
});

document.getElementById("opt-band-mb").addEventListener("change", (e) => {
  const mb = Math.max(0, Number(e.target.value) || 0);
  void savePatch({ bandwidthLimitKBps: Math.round(mb * 1024) });
});

document.getElementById("choose-dl-dir-btn").addEventListener("click", async () => {
  if (!api || !api.ChooseDownloadFolder) return;
  const chosen = await api.ChooseDownloadFolder(document.getElementById("opt-download-dir").value.trim());
  if (chosen) {
    document.getElementById("opt-download-dir").value = chosen;
    void savePatch({ downloadDir: chosen });
  }
});

document.getElementById("save-dl-dir-btn").addEventListener("click", () => {
  const val = document.getElementById("opt-download-dir").value.trim();
  if (val) void savePatch({ downloadDir: val });
});

document.getElementById("add-site-form").addEventListener("submit", (e) => {
  e.preventDefault();
  const input = document.getElementById("new-site-input");
  const raw = input.value.trim().toLowerCase().replace(/^https?:\/\//, "").split("/")[0];
  if (!raw) return;
  const set = new Set([...(state.disabledSites || []), raw]);
  input.value = "";
  void savePatch({ disabledSites: Array.from(set) });
});

document.getElementById("choose-ext-dir-btn").addEventListener("click", async () => {
  if (!api || !api.ChooseExtensionFolder) return;
  const chosen = await api.ChooseExtensionFolder();
  if (chosen) {
    document.getElementById("ext-dir-input").value = chosen;
  }
});

document.getElementById("export-ext-btn").addEventListener("click", async () => {
  if (!api || !api.ExportAndExtractExtension) return;
  const btn = document.getElementById("export-ext-btn");
  btn.disabled = true;
  try {
    const dir = document.getElementById("ext-dir-input").value.trim();
    const res = await api.ExportAndExtractExtension(dir);
    lastExportDir = res.extractPath;
    document.getElementById("export-result-text").textContent = `${res.zipPath} -> ${res.extractPath}`;
    document.getElementById("export-result").hidden = false;
  } catch (err) {
    document.getElementById("export-result-text").textContent = String(err);
    document.getElementById("export-result").hidden = false;
  } finally {
    btn.disabled = false;
  }
});

document.getElementById("open-ext-folder-btn").addEventListener("click", () => {
  if (api && api.OpenFolder && lastExportDir) {
    void api.OpenFolder(lastExportDir);
  }
});

if (window.runtime && window.runtime.EventsOn) {
  window.runtime.EventsOn("settings:updated", (next) => {
    if (next) {
      state = { ...state, ...next };
      renderSettings();
    }
  });
  window.runtime.EventsOn("queue:updated", (snap) => {
    if (snap) {
      queueSnap = snap;
      if (uiVisible) {
        renderDownloads(true);
      } else {
        const badge = document.getElementById("nav-dl-badge");
        const activeCount = Number(queueSnap.activeCount) || 0;
        if (badge) {
          badge.hidden = activeCount <= 0;
          badge.textContent = String(activeCount);
        }
      }
    }
  });
  window.runtime.EventsOn("update:available", (info) => {
    if (info) {
      latestUpdateInfo = info;
      renderUpdateBanner();
    }
  });
  window.runtime.EventsOn("update:progress", (prog) => {
    if (prog) renderUpdateProgress(prog);
  });
  window.runtime.EventsOn("deps:progress", (prog) => {
    if (prog) renderDepsProgress(prog);
  });
  window.runtime.EventsOn("window:hidden", () => {
    trayHidden = true;
    uiVisible = false;
    syncBackgroundTimers();
  });
  window.runtime.EventsOn("window:shown", () => {
    trayHidden = false;
    uiVisible = !document.hidden;
    renderDownloads(false);
    drawPixelOrb();
    drawSparkline(true);
    void refreshStatusOnly();
    syncBackgroundTimers();
  });
}

function appendInlineFormatted(parent, text) {
  // Safely render **bold** and `code` spans using DOM text nodes only (no innerHTML).
  const tokenRe = /(\*\*[^*]+\*\*|`[^`]+`)/g;
  let lastIndex = 0;
  let match;
  while ((match = tokenRe.exec(text)) !== null) {
    if (match.index > lastIndex) {
      parent.appendChild(document.createTextNode(text.slice(lastIndex, match.index)));
    }
    const tok = match[0];
    if (tok.startsWith("**") && tok.endsWith("**")) {
      const strong = document.createElement("strong");
      strong.textContent = tok.slice(2, -2);
      parent.appendChild(strong);
    } else if (tok.startsWith("`") && tok.endsWith("`")) {
      const code = document.createElement("code");
      code.className = "changelog-code";
      code.textContent = tok.slice(1, -1);
      parent.appendChild(code);
    }
    lastIndex = tokenRe.lastIndex;
  }
  if (lastIndex < text.length) {
    parent.appendChild(document.createTextNode(text.slice(lastIndex)));
  }
}

function renderChangelogMarkdown(container, markdown) {
  container.innerHTML = "";
  const lines = String(markdown || "").replace(/\r\n/g, "\n").split("\n");
  let currentList = null;

  const flushList = () => {
    if (currentList) {
      container.appendChild(currentList);
      currentList = null;
    }
  };

  for (const rawLine of lines) {
    const line = rawLine.trim();
    if (!line) {
      flushList();
      continue;
    }
    if (line.startsWith("### ") || line.startsWith("## ") || line.startsWith("# ")) {
      flushList();
      const h = document.createElement("h3");
      h.className = "changelog-h";
      h.textContent = line.replace(/^#+\s+/, "");
      container.appendChild(h);
      continue;
    }
    if (line.startsWith("- ") || line.startsWith("* ")) {
      if (!currentList) {
        currentList = document.createElement("ul");
        currentList.className = "changelog-list";
      }
      const li = document.createElement("li");
      appendInlineFormatted(li, line.slice(2).trim());
      currentList.appendChild(li);
      continue;
    }
    if (line.startsWith("> ")) {
      flushList();
      const q = document.createElement("div");
      q.className = "changelog-quote";
      appendInlineFormatted(q, line.slice(2).trim());
      container.appendChild(q);
      continue;
    }
    flushList();
    const p = document.createElement("p");
    p.className = "changelog-p";
    appendInlineFormatted(p, line);
    container.appendChild(p);
  }
  flushList();
}

function openChangelogModal(mode, data) {
  const modal = document.getElementById("changelog-modal");
  if (!modal || !data) return;
  activeModalMode = mode;
  activeModalReleaseUrl = data.releaseUrl || "https://github.com/Doratiotto07/siphon/releases";

  const kicker = document.getElementById("changelog-kicker");
  const verBadge = document.getElementById("changelog-version-badge");
  const titleEl = document.getElementById("changelog-modal-title");
  const subEl = document.getElementById("changelog-modal-sub");
  const installBtn = document.getElementById("changelog-install-btn");
  const bodyEl = document.getElementById("changelog-body");

  const ver = data.version || data.latestVersion || "1.3.4";
  const fromVer = data.fromVersion || "";

  if (mode === "post-update") {
    kicker.textContent = t("modalBadgeUpdated");
    kicker.className = "pill is-ok";
    titleEl.textContent = t("modalTitleUpdated");
    subEl.textContent = fromVer
      ? t("modalSubUpgraded").replace("{from}", fromVer).replace("{to}", ver)
      : t("modalSubCurrent").replace("{to}", ver);
    verBadge.textContent = fromVer ? `v${fromVer} -> v${ver}` : `v${ver}`;
    installBtn.hidden = true;
  } else if (mode === "available") {
    kicker.textContent = t("modalBadgeAvailable");
    kicker.className = "pill is-warn";
    titleEl.textContent = data.releaseTitle || t("modalTitleAvailable");
    subEl.textContent = t("modalSubAvailable").replace("{to}", ver);
    verBadge.textContent = `v${ver}`;
    installBtn.hidden = false;
  } else {
    kicker.textContent = t("modalBadgeCurrent");
    kicker.className = "pill is-ok";
    titleEl.textContent = data.title || t("modalTitleCurrent");
    subEl.textContent = t("modalSubCurrent").replace("{to}", ver);
    verBadge.textContent = `v${ver}`;
    installBtn.hidden = true;
  }

  renderChangelogMarkdown(bodyEl, data.notes || data.releaseNotes || "");
  modal.hidden = false;
}

async function closeChangelogModal() {
  const modal = document.getElementById("changelog-modal");
  if (!modal || modal.hidden) return;
  modal.hidden = true;
  if (activeModalMode === "post-update" && api && api.DismissPostUpdateNotice) {
    try {
      await api.DismissPostUpdateNotice();
    } catch (err) {
      console.error("DismissPostUpdateNotice failed:", err);
    }
  }
  activeModalMode = "";
}

function renderUpdateBanner() {
  const banner = document.getElementById("update-banner");
  const dot = document.getElementById("nav-update-dot");
  const settingsTitle = document.getElementById("settings-update-title");
  const settingsDesc = document.getElementById("settings-update-desc");

  if (!latestUpdateInfo) return;
  const hasUpdate = Boolean(latestUpdateInfo.updateAvailable);

  if (dot) dot.hidden = !hasUpdate;

  if (settingsTitle) {
    settingsTitle.textContent = `${t("updatesStatusLabel")}: v${latestUpdateInfo.currentVersion || "1.3.4"}`;
  }
  if (settingsDesc) {
    if (latestUpdateInfo.error) {
      settingsDesc.textContent = latestUpdateInfo.error;
    } else if (hasUpdate) {
      settingsDesc.textContent = `${t("updatesFoundPrefix")} v${latestUpdateInfo.latestVersion}`;
    } else if (latestUpdateInfo.checkedAtMs > 0) {
      settingsDesc.textContent = t("updatesUpToDate");
    } else {
      settingsDesc.textContent = t("updatesStatusDesc");
    }
  }

  if (!banner) return;
  if (!hasUpdate || updateBannerDismissedFor === latestUpdateInfo.latestVersion) {
    banner.hidden = true;
    return;
  }

  document.getElementById("update-ver-pill").textContent = `v${latestUpdateInfo.latestVersion}`;
  document.getElementById("update-banner-title").textContent = `${t("updateAvailableTitle")}: v${latestUpdateInfo.latestVersion}`;
  banner.hidden = false;
}

function renderUpdateProgress(prog) {
  const wrap = document.getElementById("update-progress-wrap");
  const fill = document.getElementById("update-progress-fill");
  const text = document.getElementById("update-progress-text");
  const errEl = document.getElementById("update-error-text");
  if (!wrap || !fill || !text) return;

  if (errEl) errEl.hidden = true;
  wrap.hidden = false;
  const pct = Math.min(100, Math.max(0, Number(prog.percent) || 0));
  fill.style.width = `${pct.toFixed(1)}%`;
  fill.classList.toggle("is-done", prog.stage === "done");

  const parts = [prog.message || ""];
  if (prog.totalBytes > 0 && prog.stage === "downloading") {
    parts.push(`${formatBytes(prog.downloadedBytes)} / ${formatBytes(prog.totalBytes)} (${pct.toFixed(0)}%)`);
  }
  text.textContent = parts.filter(Boolean).join(" · ");
}

async function triggerUpdateCheck(force) {
  if (!api || !api.CheckForUpdates) return;
  const btns = [
    document.getElementById("check-updates-btn"),
    document.getElementById("settings-check-updates-btn")
  ].filter(Boolean);
  for (const b of btns) {
    b.disabled = true;
    b.textContent = t("checkingUpdates");
  }
  try {
    const info = await api.CheckForUpdates(Boolean(force));
    if (info) {
      latestUpdateInfo = info;
      if (force) updateBannerDismissedFor = "";
      renderUpdateBanner();
    }
  } catch (err) {
    console.error("CheckForUpdates failed:", err);
  } finally {
    for (const b of btns) {
      b.disabled = false;
      b.textContent = t("checkUpdatesBtn");
    }
  }
}

async function triggerUpdateInstall() {
  if (!api || !api.DownloadAndInstallUpdate) return;
  const installBtns = [
    document.getElementById("update-install-btn"),
    document.getElementById("changelog-install-btn")
  ].filter(Boolean);
  const errEl = document.getElementById("update-error-text");
  if (errEl) errEl.hidden = true;
  for (const b of installBtns) b.disabled = true;
  if (activeModalMode === "available") {
    void closeChangelogModal();
    switchView("overview");
  }
  try {
    await api.DownloadAndInstallUpdate();
  } catch (err) {
    if (errEl) {
      errEl.textContent = String(err && err.message ? err.message : err);
      errEl.hidden = false;
    }
  } finally {
    for (const b of installBtns) b.disabled = false;
  }
}

async function checkPostUpdateOnce() {
  if (postUpdateChecked || !api || !api.GetPostUpdateNotice) return;
  postUpdateChecked = true;
  try {
    const notice = await api.GetPostUpdateNotice();
    if (notice && notice.show) {
      openChangelogModal("post-update", notice);
    }
  } catch (err) {
    console.error("GetPostUpdateNotice failed:", err);
  }
  if (api.GetCachedUpdate) {
    try {
      const cached = await api.GetCachedUpdate();
      if (cached) {
        latestUpdateInfo = cached;
        renderUpdateBanner();
      }
    } catch (_) { /* ignore */ }
  }
}

document.getElementById("check-updates-btn").addEventListener("click", () => void triggerUpdateCheck(true));
document.getElementById("settings-check-updates-btn").addEventListener("click", () => void triggerUpdateCheck(true));
document.getElementById("update-install-btn").addEventListener("click", () => void triggerUpdateInstall());
function renderDepsProgress(prog) {
  const banner = document.getElementById("deps-banner");
  const pill = document.getElementById("deps-banner-pill");
  const msgEl = document.getElementById("deps-banner-msg");
  const fill = document.getElementById("deps-progress-fill");
  const text = document.getElementById("deps-progress-text");
  const retryBtn = document.getElementById("deps-banner-retry-btn");
  const closeBtn = document.getElementById("deps-banner-close-btn");
  const installBtn = document.getElementById("install-deps-btn");
  if (!banner) return;

  banner.hidden = false;
  const pct = Math.min(100, Math.max(0, Number(prog.percent) || 0));
  if (fill) {
    fill.style.width = `${pct.toFixed(1)}%`;
    fill.classList.toggle("is-done", prog.stage === "done");
  }
  if (text) text.textContent = `${pct.toFixed(0)}% · ${prog.message || ""}`;
  if (msgEl && prog.message) msgEl.textContent = prog.message;

  const isDone = prog.stage === "done";
  const isErr = prog.stage === "error";
  if (pill) {
    pill.textContent = isDone ? "OK" : isErr ? "ERR" : "SETUP";
    pill.className = isDone ? "pill is-ok" : isErr ? "pill is-err" : "pill is-warn";
  }
  if (retryBtn) retryBtn.hidden = !isErr;
  if (closeBtn) closeBtn.hidden = !(isDone || isErr);
  if (installBtn) {
    installBtn.disabled = !(isDone || isErr);
    installBtn.textContent = (isDone || isErr) ? t("installDepsBtn") : t("installingDepsBtn");
  }
  if (isDone || isErr) {
    void refreshStatusOnly();
    if (isDone) {
      setTimeout(() => {
        if (banner && pill && pill.textContent === "OK") {
          banner.hidden = true;
        }
      }, 6000);
    }
  }
}

async function triggerDepsInstall(forceUpdate) {
  if (!api || !api.InstallDependencies) return;
  const installBtn = document.getElementById("install-deps-btn");
  if (installBtn) {
    installBtn.disabled = true;
    installBtn.textContent = t("installingDepsBtn");
  }
  try {
    await api.InstallDependencies(Boolean(forceUpdate));
  } catch (err) {
    renderDepsProgress({
      stage: "error",
      tool: "all",
      percent: 0,
      message: String(err && err.message ? err.message : err)
    });
  }
}

document.getElementById("install-deps-btn").addEventListener("click", () => void triggerDepsInstall(true));
document.getElementById("deps-banner-retry-btn").addEventListener("click", () => void triggerDepsInstall(false));
document.getElementById("deps-banner-close-btn").addEventListener("click", () => {
  const b = document.getElementById("deps-banner");
  if (b) b.hidden = true;
});

document.getElementById("changelog-install-btn").addEventListener("click", () => void triggerUpdateInstall());
document.getElementById("update-dismiss-btn").addEventListener("click", () => {
  if (latestUpdateInfo && latestUpdateInfo.latestVersion) {
    updateBannerDismissedFor = latestUpdateInfo.latestVersion;
  }
  renderUpdateBanner();
});
document.getElementById("update-preview-btn").addEventListener("click", () => {
  if (latestUpdateInfo) openChangelogModal("available", latestUpdateInfo);
});
document.getElementById("settings-whats-new-btn").addEventListener("click", async () => {
  if (!api || !api.GetCurrentReleaseNotes) return;
  try {
    const notice = await api.GetCurrentReleaseNotes();
    if (notice) openChangelogModal("current", notice);
  } catch (err) {
    console.error("GetCurrentReleaseNotes failed:", err);
  }
});
document.getElementById("changelog-ok-btn").addEventListener("click", () => void closeChangelogModal());
document.getElementById("changelog-close-x").addEventListener("click", () => void closeChangelogModal());
document.getElementById("changelog-github-btn").addEventListener("click", () => {
  if (api && api.OpenURL && activeModalReleaseUrl) {
    void api.OpenURL(activeModalReleaseUrl);
  }
});
document.getElementById("changelog-modal").addEventListener("click", (e) => {
  if (e.target && e.target.id === "changelog-modal") {
    void closeChangelogModal();
  }
});
document.addEventListener("keydown", (e) => {
  if (e.key === "Escape") {
    void closeChangelogModal();
  }
});

// Category shortcuts, search, hero actions, sidebar speed-limit slider & orb animation
for (const cBtn of document.querySelectorAll(".cat-item")) {
  cBtn.addEventListener("click", () => {
    const nextCat = cBtn.dataset.cat || "";
    dlCategory = dlCategory === nextCat ? "" : nextCat;
    switchView("downloads");
    renderDownloads();
  });
}

const dlSearchInput = document.getElementById("dl-search-input");
if (dlSearchInput) {
  dlSearchInput.addEventListener("input", (e) => {
    dlSearch = e.target.value || "";
    renderDownloads();
  });
}

const heroAddBtn = document.getElementById("hero-add-link-btn");
if (heroAddBtn) {
  heroAddBtn.addEventListener("click", () => {
    const urlInput = document.getElementById("enqueue-url");
    if (urlInput) {
      urlInput.focus();
      urlInput.select();
    }
  });
}

const heroPauseToggle = document.getElementById("hero-pause-toggle-btn");
if (heroPauseToggle) {
  heroPauseToggle.addEventListener("click", () => {
    if (!api) return;
    if ((Number(queueSnap.activeCount) || 0) > 0) {
      api.PauseAllDownloads();
    } else {
      api.ResumeAllDownloads();
    }
  });
}

const inspClearBtn = document.getElementById("insp-clear-btn");
if (inspClearBtn) {
  inspClearBtn.addEventListener("click", () => {
    selectedDownloadId = "";
    renderInspector([]);
  });
}

const speedStepValues = [0, 1024, 2048, 5120, 10240, 25600, 51200];
const sbLimitToggle = document.getElementById("sidebar-limit-toggle");
const sbLimitRange = document.getElementById("sidebar-limit-range");
if (sbLimitToggle) {
  sbLimitToggle.addEventListener("change", (e) => {
    const nextKbps = e.target.checked ? (speedStepValues[Number(sbLimitRange && sbLimitRange.value) || 3] || 5120) : 0;
    void savePatch({ bandwidthLimitKBps: nextKbps });
  });
}
if (sbLimitRange) {
  sbLimitRange.addEventListener("change", (e) => {
    const idx = Math.max(0, Math.min(speedStepValues.length - 1, Number(e.target.value) || 0));
    void savePatch({ bandwidthLimitKBps: speedStepValues[idx] });
  });
}

let orbTimerIntervalMs = 0;

function isOrbAnimationNeeded() {
  return !trayHidden && uiVisible && !document.hidden && activeView === "downloads";
}

function syncBackgroundTimers() {
  if (isOrbAnimationNeeded()) {
    const desiredMs = (Number(queueSnap.activeCount) || 0) > 0 ? 240 : 300;
    if (orbTimerId === null || orbTimerIntervalMs !== desiredMs) {
      if (orbTimerId !== null) clearInterval(orbTimerId);
      orbTimerIntervalMs = desiredMs;
      orbTimerId = setInterval(() => {
        if (!isOrbAnimationNeeded()) {
          syncBackgroundTimers();
          return;
        }
        orbPhase += 0.35;
        drawPixelOrb();
      }, desiredMs);
    }
  } else if (orbTimerId !== null) {
    clearInterval(orbTimerId);
    orbTimerId = null;
    orbTimerIntervalMs = 0;
  }

  if (!trayHidden && uiVisible && !document.hidden) {
    if (statusTimerId === null) {
      statusTimerId = setInterval(() => {
        if (trayHidden || !uiVisible || document.hidden) {
          syncBackgroundTimers();
          return;
        }
        void refreshStatusOnly();
      }, 15000);
    }
  } else if (statusTimerId !== null) {
    clearInterval(statusTimerId);
    statusTimerId = null;
  }
}

document.addEventListener("visibilitychange", () => {
  if (document.hidden || trayHidden) {
    uiVisible = false;
    syncBackgroundTimers();
  } else {
    uiVisible = true;
    renderDownloads(false);
    drawPixelOrb();
    drawSparkline(true);
    void refreshStatusOnly();
    syncBackgroundTimers();
  }
});

drawPixelOrb();
drawSparkline(true);
renderRoseWheel(0);

(async () => {
  if (api && api.IsWindowHidden) {
    try {
      if (await api.IsWindowHidden()) {
        trayHidden = true;
        uiVisible = false;
      }
    } catch (_) { /* ignore */ }
  }
  await refreshAll();
  await checkPostUpdateOnce();
  syncBackgroundTimers();
})();
