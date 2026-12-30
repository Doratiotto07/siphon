const I18N = {
  "pt-BR": {
    stepLocation: "Local e disco",
    stepOptions: "Opcoes",
    stepInstall: "Instalacao",
    langShort: "Idioma",
    locTitle: "Escolha onde instalar",
    locSubtitle: "Selecione o disco e a pasta onde o Siphon sera instalado no seu Windows.",
    existingTitle: "Instalacao anterior encontrada (sera substituida mantendo suas configuracoes)",
    drivesLabel: "Discos disponiveis",
    folderLabel: "Pasta de instalacao",
    browse: "Procurar...",
    cancel: "Cancelar",
    next: "Continuar",
    back: "Voltar",
    optTitle: "Opcoes da instalacao",
    optSubtitle: "Personalize atalhos, inicializacao e extracao da extensao.",
    extNoticeTitle: "Importante: sem a extensao nao vai funcionar",
    extNoticeBody: "O aplicativo desktop roda o motor local em Go. Para detectar e baixar videos, audios e imagens nos sites, carregue a extensao no seu navegador (Chrome, Brave, Edge, Opera ou Vivaldi).",
    optDesktop: "Criar atalho na Area de Trabalho",
    optDesktopDesc: "Adiciona o icone Siphon no Desktop.",
    optStartMenu: "Criar atalho no Menu Iniciar",
    optStartMenuDesc: "Inclui Siphon e Desinstalar no Menu Iniciar.",
    optAutostart: "Iniciar com o Windows",
    optAutostartDesc: "Mantem o motor local pronto ao entrar no Windows.",
    optExtractExt: "Extrair extensao do navegador automaticamente",
    optLaunch: "Abrir o Siphon ao concluir",
    optLaunchDesc: "Inicia o aplicativo com o guia da extensao pronto.",
    installNow: "Instalar agora",
    installingTitle: "Instalando o Siphon...",
    installingSubtitle: "Aguarde enquanto os arquivos sao copiados e registrados no Windows.",
    doneTitle: "Instalacao concluida",
    doneSubtitle: "O Siphon foi instalado com sucesso no seu computador.",
    errorTitle: "Falha na instalacao",
    errorSubtitle: "Revise o caminho escolhido ou as permissoes e tente novamente.",
    installedAt: "Instalado em",
    extExtractedAt: "Extensao extraida em",
    doneExtHint: "No navegador, ative o Modo do desenvolvedor, clique em Carregar sem compactacao e escolha a pasta da extensao acima.",
    openInstallFolder: "Abrir pasta do app",
    openExtFolder: "Abrir pasta da extensao",
    finishClose: "Fechar",
    launchApp: "Abrir Siphon",
    freeOf: "livre de",
    defaultDrive: "Sistema",
    localDisk: "Disco local",
    packageSize: "Tamanho estimado"
  },
  en: {
    stepLocation: "Drive & folder",
    stepOptions: "Options",
    stepInstall: "Install",
    langShort: "Language",
    locTitle: "Choose install location",
    locSubtitle: "Select the drive and folder where Siphon will be installed on Windows.",
    existingTitle: "Existing installation detected (will be replaced while keeping your settings)",
    drivesLabel: "Available drives",
    folderLabel: "Install folder",
    browse: "Browse...",
    cancel: "Cancel",
    next: "Continue",
    back: "Back",
    optTitle: "Installation options",
    optSubtitle: "Customize shortcuts, startup behavior and extension extraction.",
    extNoticeTitle: "Important: it will not work without the extension",
    extNoticeBody: "The desktop app runs the local Go engine. To detect and download videos, audio and images from websites, load the extension in your browser (Chrome, Brave, Edge, Opera or Vivaldi).",
    optDesktop: "Create Desktop shortcut",
    optDesktopDesc: "Adds the Siphon icon to your Desktop.",
    optStartMenu: "Create Start Menu shortcut",
    optStartMenuDesc: "Includes Siphon and Uninstall in the Start Menu.",
    optAutostart: "Start with Windows",
    optAutostartDesc: "Keeps the local engine ready when you sign in.",
    optExtractExt: "Extract browser extension automatically",
    optLaunch: "Launch Siphon when finished",
    optLaunchDesc: "Opens the app with the extension setup guide ready.",
    installNow: "Install now",
    installingTitle: "Installing Siphon...",
    installingSubtitle: "Please wait while files are copied and registered on Windows.",
    doneTitle: "Installation complete",
    doneSubtitle: "Siphon has been installed successfully on your PC.",
    errorTitle: "Installation failed",
    errorSubtitle: "Check the selected folder or permissions and try again.",
    installedAt: "Installed at",
    extExtractedAt: "Extension extracted to",
    doneExtHint: "In your browser, enable Developer mode, click Load unpacked and pick the extension folder shown above.",
    openInstallFolder: "Open app folder",
    openExtFolder: "Open extension folder",
    finishClose: "Close",
    launchApp: "Launch Siphon",
    freeOf: "free of",
    defaultDrive: "System",
    localDisk: "Local disk",
    packageSize: "Estimated size"
  }
};

const api = window.go && window.go.main && window.go.main.Installer;
const rt = window.runtime;

let state = {
  lang: "pt-BR",
  step: "location",
  info: null,
  selectedDrive: "",
  lastResult: null
};

function t(key) {
  const dict = I18N[state.lang] || I18N["pt-BR"];
  return dict[key] || key;
}

function applyLanguage() {
  document.documentElement.lang = state.lang;
  document.querySelectorAll("[data-i18n]").forEach((el) => {
    const k = el.getAttribute("data-i18n");
    if (k) {
      el.textContent = t(k);
    }
  });
  if (state.info) {
    const mb = state.info.payloadSizeMB > 0 ? state.info.payloadSizeMB.toFixed(1) : "0.0";
    document.getElementById("payload-meta").textContent = `${t("packageSize")}: ${mb} MB`;
    renderDrives();
  }
}

function setStep(step) {
  state.step = step;
  const order = ["location", "options", "install"];
  const curIdx = order.indexOf(step);

  order.forEach((name, idx) => {
    const view = document.getElementById(`view-${name}`);
    if (view) {
      view.hidden = name !== step;
    }
    const item = document.querySelector(`.step-item[data-step="${name}"]`);
    if (item) {
      item.classList.toggle("is-active", name === step);
      item.classList.toggle("is-done", idx < curIdx);
    }
  });

  if (step === "options") {
    updateExtPreview();
  }
}

function detectSelectedDrive(path) {
  const m = String(path || "").match(/^([A-Za-z]:\\?)/);
  return m ? m[1].slice(0, 2).toUpperCase() + "\\" : "";
}

function renderDrives() {
  const grid = document.getElementById("drives-grid");
  grid.innerHTML = "";
  const drives = (state.info && state.info.drives) || [];
  const currentDrive = detectSelectedDrive(document.getElementById("install-dir-input").value);

  drives.forEach((d) => {
    const btn = document.createElement("button");
    btn.type = "button";
    btn.className = "drive-card" + (currentDrive === d.root.toUpperCase() ? " is-selected" : "");

    const usedPct = d.totalGB > 0 ? Math.min(100, Math.max(0, ((d.totalGB - d.freeGB) / d.totalGB) * 100)) : 0;

    const top = document.createElement("div");
    top.className = "drive-top";
    const root = document.createElement("span");
    root.className = "drive-root";
    root.textContent = d.root;
    top.appendChild(root);

    if (d.isDefault) {
      const badge = document.createElement("span");
      badge.className = "drive-badge";
      badge.textContent = t("defaultDrive");
      top.appendChild(badge);
    }

    const label = document.createElement("div");
    label.className = "drive-label";
    label.textContent = d.label || t("localDisk");

    const bar = document.createElement("div");
    bar.className = "drive-bar";
    const fill = document.createElement("div");
    fill.className = "drive-bar-fill";
    fill.style.width = `${usedPct.toFixed(0)}%`;
    bar.appendChild(fill);

    const space = document.createElement("div");
    space.className = "drive-space";
    space.textContent = `${d.freeGB.toFixed(1)} GB ${t("freeOf")} ${d.totalGB.toFixed(0)} GB`;

    btn.append(top, label, bar, space);
    btn.addEventListener("click", async () => {
      state.selectedDrive = d.root;
      if (api) {
        const nextDir = await api.DefaultDirForDrive(d.root);
        document.getElementById("install-dir-input").value = nextDir;
      } else {
        document.getElementById("install-dir-input").value = `${d.root}Siphon`;
      }
      renderDrives();
      updateExtPreview();
    });

    grid.appendChild(btn);
  });
}

function updateExtPreview() {
  const extDir = (state.info && state.info.defaultExtDir) || "";
  document.getElementById("opt-ext-dir-preview").textContent = extDir;
}

async function runInstall() {
  setStep("install");
  document.getElementById("install-heading").textContent = t("installingTitle");
  document.getElementById("install-subtitle").textContent = t("installingSubtitle");
  document.getElementById("install-error").hidden = true;
  document.getElementById("install-done-card").hidden = true;
  document.getElementById("retry-btn").hidden = true;
  document.getElementById("close-btn").hidden = true;
  document.getElementById("launch-btn").hidden = true;
  document.getElementById("progress-bar").style.width = "4%";
  document.getElementById("progress-pct").textContent = "4%";

  const opts = {
    installDir: document.getElementById("install-dir-input").value.trim(),
    createDesktopShortcut: document.getElementById("opt-desktop").checked,
    createStartMenuShortcut: document.getElementById("opt-startmenu").checked,
    startWithWindows: document.getElementById("opt-autostart").checked,
    extractExtension: document.getElementById("opt-extract-ext").checked,
    extensionDir: (state.info && state.info.defaultExtDir) || "",
    launchAfterInstall: document.getElementById("opt-launch").checked,
    language: state.lang
  };

  try {
    const res = await api.Install(opts);
    state.lastResult = res;

    document.getElementById("install-heading").textContent = t("doneTitle");
    document.getElementById("install-subtitle").textContent = t("doneSubtitle");
    document.getElementById("progress-bar").style.width = "100%";
    document.getElementById("progress-pct").textContent = "100%";
    document.getElementById("done-install-dir").textContent = res.installDir;

    const hasExt = Boolean(res.extensionDir);
    document.getElementById("done-ext-row").hidden = !hasExt;
    document.getElementById("open-ext-dir-btn").hidden = !hasExt;
    if (hasExt) {
      document.getElementById("done-ext-dir").textContent = res.extensionDir;
    }

    document.getElementById("install-done-card").hidden = false;
    document.getElementById("close-btn").hidden = false;
    document.getElementById("launch-btn").hidden = false;

    if (opts.launchAfterInstall) {
      setTimeout(() => {
        if (api && state.lastResult) {
          api.LaunchAndQuit(state.lastResult.exePath);
        }
      }, 900);
    }
  } catch (err) {
    document.getElementById("install-heading").textContent = t("errorTitle");
    document.getElementById("install-subtitle").textContent = t("errorSubtitle");
    const errBox = document.getElementById("install-error");
    errBox.textContent = String(err && err.message ? err.message : err);
    errBox.hidden = false;
    document.getElementById("retry-btn").hidden = false;
    document.getElementById("close-btn").hidden = false;
  }
}

async function init() {
  if ((navigator.language || "").toLowerCase().startsWith("en")) {
    state.lang = "en";
  }
  document.getElementById("lang-select").value = state.lang;

  document.getElementById("lang-select").addEventListener("change", (e) => {
    state.lang = e.target.value;
    applyLanguage();
  });

  document.getElementById("install-dir-input").addEventListener("input", () => {
    renderDrives();
  });

  document.getElementById("browse-dir-btn").addEventListener("click", async () => {
    if (!api) return;
    const cur = document.getElementById("install-dir-input").value.trim();
    const chosen = await api.ChooseInstallFolder(cur);
    if (chosen) {
      document.getElementById("install-dir-input").value = chosen;
      renderDrives();
    }
  });

  document.getElementById("cancel-btn-1").addEventListener("click", () => api && api.Quit());
  const closeTop = document.getElementById("inst-close-btn");
  if (closeTop) closeTop.addEventListener("click", () => api && api.Quit());
  document.getElementById("to-options-btn").addEventListener("click", () => {
    if (!document.getElementById("install-dir-input").value.trim()) return;
    setStep("options");
  });
  document.getElementById("back-location-btn").addEventListener("click", () => setStep("location"));
  document.getElementById("start-install-btn").addEventListener("click", runInstall);
  document.getElementById("retry-btn").addEventListener("click", () => setStep("location"));
  document.getElementById("close-btn").addEventListener("click", () => api && api.Quit());
  document.getElementById("launch-btn").addEventListener("click", () => {
    if (api && state.lastResult) {
      api.LaunchAndQuit(state.lastResult.exePath);
    }
  });
  document.getElementById("open-install-dir-btn").addEventListener("click", () => {
    if (api && state.lastResult) {
      api.OpenFolder(state.lastResult.installDir);
    }
  });
  document.getElementById("open-ext-dir-btn").addEventListener("click", () => {
    if (api && state.lastResult && state.lastResult.extensionDir) {
      api.OpenFolder(state.lastResult.extensionDir);
    }
  });

  if (rt && rt.EventsOn) {
    rt.EventsOn("install:progress", (ev) => {
      if (!ev) return;
      document.getElementById("progress-bar").style.width = `${ev.percent}%`;
      document.getElementById("progress-pct").textContent = `${ev.percent}%`;
      document.getElementById("progress-stage").textContent = ev.message || ev.stage || "";
    });
  }

  if (api) {
    state.info = await api.GetInstallInfo();
    document.getElementById("setup-version").textContent = `Setup v${state.info.version}`;
    document.getElementById("install-dir-input").value = state.info.defaultInstallDir;
    if (state.info.alreadyInstalled && state.info.existingDir) {
      document.getElementById("existing-path").textContent = state.info.existingDir;
      document.getElementById("existing-banner").hidden = false;
    }
  }

  applyLanguage();
  setStep("location");
}

document.addEventListener("DOMContentLoaded", init);
