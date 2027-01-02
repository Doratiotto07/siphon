package main

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime/debug"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/vibexagencyoficial-bit/brave-video-downloader/pkg/engine"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

const appVersion = "1.3.5"

type DriveInfo struct {
	Root    string  `json:"root"`
	Label   string  `json:"label"`
	FreeGB  float64 `json:"freeGB"`
	TotalGB float64 `json:"totalGB"`
}

type AppStatus struct {
	Version             string `json:"version"`
	BackendRunning      bool   `json:"backendRunning"`
	BackendAddr         string `json:"backendAddr"`
	BackendError        string `json:"backendError,omitempty"`
	YTDLPInstalled      bool   `json:"ytdlpInstalled"`
	YTDLPVersion        string `json:"ytdlpVersion"`
	FFmpegInstalled     bool   `json:"ffmpegInstalled"`
	FFmpegVersion       string `json:"ffmpegVersion"`
	FFprobeInstalled    bool   `json:"ffprobeInstalled"`
	NodeInstalled       bool   `json:"nodeInstalled"`
	NodeVersion         string `json:"nodeVersion"`
	ManagedBinDir       string `json:"managedBinDir"`
	DepsInstalling      bool   `json:"depsInstalling"`
	ExtensionConnected  bool   `json:"extensionConnected"`
	LastExtensionSeenMs int64  `json:"lastExtensionSeenMs"`
	StartWithWindows    bool   `json:"startWithWindows"`
	DefaultExtDir       string `json:"defaultExtDir"`
}

type ExportResult struct {
	ZipPath     string `json:"zipPath"`
	ExtractPath string `json:"extractPath"`
}

type App struct {
	ctx             context.Context
	extZip          []byte
	eng             *engine.Engine
	tray            *systemTray
	updater         *updaterService
	deps            *depsManager
	forceQuit       atomic.Bool
	windowHidden    atomic.Bool
	autostartMu     sync.RWMutex
	autostartCached bool
	autostartLoaded bool
	lastExportMu    sync.RWMutex
	lastExportDir   string
}

func (a *App) setLastExportDir(dir string) {
	a.lastExportMu.Lock()
	a.lastExportDir = dir
	a.lastExportMu.Unlock()
}

func (a *App) getLastExportDir() string {
	a.lastExportMu.RLock()
	defer a.lastExportMu.RUnlock()
	return a.lastExportDir
}

func (a *App) setInitiallyHidden(hidden bool) {
	a.windowHidden.Store(hidden)
}

func (a *App) IsWindowHidden() bool {
	return a.windowHidden.Load()
}

func (a *App) setCachedAutostart(enabled bool) {
	a.autostartMu.Lock()
	a.autostartCached = enabled
	a.autostartLoaded = true
	a.autostartMu.Unlock()
}

func (a *App) getCachedAutostart() bool {
	a.autostartMu.RLock()
	loaded := a.autostartLoaded
	val := a.autostartCached
	a.autostartMu.RUnlock()
	if loaded {
		return val
	}
	enabled, _ := getStartWithWindows()
	a.setCachedAutostart(enabled)
	return enabled
}

func NewApp(extZip []byte) *App {
	return &App{
		extZip:  extZip,
		eng:     engine.New(),
		updater: newUpdaterService(),
		deps:    newDepsManager(),
	}
}

func getOSArgs() []string {
	return os.Args[1:]
}

func (a *App) shouldStartMinimized() bool {
	return a.eng.GetSettings().StartMinimized
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx

	// Reconcile registry autostart status into settings store.
	if enabled, err := getStartWithWindows(); err == nil {
		a.setCachedAutostart(enabled)
		cur := a.eng.GetSettings()
		if cur.StartWithWindows != enabled {
			cur.StartWithWindows = enabled
			_, _ = a.eng.SaveSettings(cur)
		}
	}

	a.eng.SetQueueCallbacks(
		func(snap engine.QueueSnapshot) {
			if a.ctx != nil {
				runtime.EventsEmit(a.ctx, "queue:updated", snap)
			}
			if a.tray != nil {
				a.tray.updateStatus(snap.ActiveCount, snap.TotalSpeedBytesPer)
			}
		},
		func(item engine.QueueItem) {
			st := a.eng.GetSettings()
			if st.NotifyOnComplete && a.tray != nil {
				title := "Siphon - Download concluido"
				if st.Language == "en" {
					title = "Siphon - Download completed"
				}
				name := item.Filename
				if name == "" {
					name = item.Title
				}
				a.tray.showBalloon(title, name)
			}
		},
	)

	if err := a.eng.Start(func(next engine.Settings) {
		// HTTP settings sync only updates extension-owned fields; never let HTTP callers
		// modify Windows autostart registry keys.
		if a.tray != nil {
			a.tray.updateSettings(next.Language, a.getCachedAutostart())
		}
		if a.ctx != nil {
			runtime.EventsEmit(a.ctx, "settings:updated", next)
		}
	}); err != nil {
		log.Printf("embedded backend start warning: %v", err)
	}

	cur := a.eng.GetSettings()
	a.tray = startSystemTray(trayCallbacks{
		lang:      cur.Language,
		autostart: cur.StartWithWindows,
		onShow:    a.ShowWindow,
		onPauseAll: func() {
			a.eng.PauseAll()
		},
		onResumeAll: func() {
			a.eng.ResumeAll()
		},
		onToggleAutostart: func() {
			c := a.eng.GetSettings()
			c.StartWithWindows = !c.StartWithWindows
			c.UpdatedAt = time.Now().UnixMilli()
			if saved, err := a.SaveSettings(c); err == nil && a.ctx != nil {
				runtime.EventsEmit(a.ctx, "settings:updated", saved)
			}
		},
		onQuit: a.QuitApp,
	})

	go a.runUpdateLoop(ctx)
	go a.autoEnsureDependencies(ctx)

	if a.windowHidden.Load() {
		go a.scheduleBackgroundTrim(2500 * time.Millisecond)
	} else {
		go func() {
			time.Sleep(2500 * time.Millisecond)
			debug.FreeOSMemory()
		}()
	}
}

func (a *App) scheduleBackgroundTrim(delay time.Duration) {
	time.Sleep(delay)
	if !a.windowHidden.Load() {
		return
	}
	debug.FreeOSMemory()
	trimProcessTreeMemory()
}

func (a *App) runUpdateLoop(ctx context.Context) {
	select {
	case <-ctx.Done():
		return
	case <-time.After(4 * time.Second):
	}
	a.checkAndNotifyUpdates(ctx, false)

	ticker := time.NewTicker(6 * time.Hour)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			a.checkAndNotifyUpdates(ctx, true)
		}
	}
}

func (a *App) checkAndNotifyUpdates(ctx context.Context, force bool) UpdateInfo {
	checkCtx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	info := a.updater.Check(checkCtx, force)
	if info.UpdateAvailable {
		if a.ctx != nil {
			runtime.EventsEmit(a.ctx, "update:available", info)
		}
		if a.tray != nil && a.updater.markNotified(info.LatestVersion) {
			st := a.eng.GetSettings()
			title := fmt.Sprintf("Siphon v%s disponivel", info.LatestVersion)
			body := "Nova atualizacao disponivel. Abra o Siphon para instalar e ver as novidades."
			if st.Language == "en" {
				title = fmt.Sprintf("Siphon v%s available", info.LatestVersion)
				body = "A new update is ready. Open Siphon to install and see what's new."
			}
			a.tray.showBalloon(title, body)
		}
	}
	return info
}

func (a *App) CheckForUpdates(force bool) UpdateInfo {
	ctx := a.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	return a.checkAndNotifyUpdates(ctx, force)
}

func (a *App) GetCachedUpdate() UpdateInfo {
	return a.updater.GetCached()
}

func (a *App) DownloadAndInstallUpdate() error {
	ctx := a.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	lang := a.eng.GetSettings().Language
	return a.updater.DownloadAndLaunch(ctx, lang, func(p UpdateProgress) {
		if a.ctx != nil {
			runtime.EventsEmit(a.ctx, "update:progress", p)
		}
	})
}

func (a *App) GetPostUpdateNotice() PostUpdateNotice {
	st := a.eng.GetSettings()
	curVer := normalizeVersion(appVersion)

	// 1. Explicit pending-update marker saved before launching the installer.
	if rec := a.updater.loadPendingUpdate(); rec != nil && normalizeVersion(rec.ToVersion) == curVer {
		notes := strings.TrimSpace(rec.Notes)
		if notes == "" {
			notes = defaultChangelogForVersion(curVer, st.Language)
		}
		title := strings.TrimSpace(rec.Title)
		if title == "" {
			title = "Siphon v" + curVer
		}
		relURL := rec.ReleaseURL
		if relURL == "" {
			relURL = githubReleasesPageURL
		}
		return PostUpdateNotice{
			Show:        true,
			Version:     curVer,
			FromVersion: normalizeVersion(rec.FromVersion),
			Title:       title,
			Notes:       notes,
			ReleaseURL:  relURL,
			PublishedAt: rec.PublishedAt,
		}
	}

	// 2. Manual upgrade via downloaded .exe: settings.json persisted an older LastSeenVersion.
	lastSeen := normalizeVersion(st.LastSeenVersion)
	if lastSeen == "" {
		// First-time install: record current version quietly without showing an "updated" modal.
		st.LastSeenVersion = curVer
		_, _ = a.eng.SaveSettings(st)
		return PostUpdateNotice{Show: false, Version: curVer}
	}
	if compareSemver(curVer, lastSeen) > 0 {
		notice := a.buildChangelogNotice(curVer, lastSeen, st.Language)
		notice.Show = true
		return notice
	}

	return PostUpdateNotice{Show: false, Version: curVer}
}

func (a *App) GetCurrentReleaseNotes() PostUpdateNotice {
	st := a.eng.GetSettings()
	curVer := normalizeVersion(appVersion)
	notice := a.buildChangelogNotice(curVer, "", st.Language)
	notice.Show = true
	return notice
}

func (a *App) buildChangelogNotice(version, fromVersion, lang string) PostUpdateNotice {
	notice := PostUpdateNotice{
		Version:     version,
		FromVersion: fromVersion,
		Title:       "Siphon v" + version,
		Notes:       defaultChangelogForVersion(version, lang),
		ReleaseURL:  githubReleasesPageURL,
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if rel, err := a.updater.fetchReleaseByVersion(ctx, version); err == nil && rel != nil {
		if strings.TrimSpace(rel.Name) != "" {
			notice.Title = strings.TrimSpace(rel.Name)
		}
		if strings.TrimSpace(rel.Body) != "" {
			notice.Notes = strings.TrimSpace(rel.Body)
		}
		if rel.HTMLURL != "" {
			if _, err := validateReleaseAssetURL(rel.HTMLURL); err == nil {
				notice.ReleaseURL = rel.HTMLURL
			}
		}
		notice.PublishedAt = strings.TrimSpace(rel.PublishedAt)
	}
	return notice
}

func (a *App) DismissPostUpdateNotice() error {
	a.updater.clearPendingUpdate()
	st := a.eng.GetSettings()
	curVer := normalizeVersion(appVersion)
	if normalizeVersion(st.LastSeenVersion) != curVer {
		st.LastSeenVersion = curVer
		_, err := a.eng.SaveSettings(st)
		return err
	}
	return nil
}

func (a *App) beforeClose(ctx context.Context) bool {
	if a.forceQuit.Load() {
		return false
	}
	if a.eng.GetSettings().RunInBackground && a.tray != nil {
		a.windowHidden.Store(true)
		runtime.EventsEmit(ctx, "window:hidden", true)
		runtime.WindowHide(ctx)
		go a.scheduleBackgroundTrim(350 * time.Millisecond)
		return true
	}
	return false
}

func (a *App) shutdown(_ context.Context) {
	if a.tray != nil {
		a.tray.stop()
		a.tray = nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_ = a.eng.Shutdown(ctx)
}

func (a *App) ShowWindow() {
	a.windowHidden.Store(false)
	if a.ctx != nil {
		runtime.WindowShow(a.ctx)
		runtime.WindowUnminimise(a.ctx)
		runtime.EventsEmit(a.ctx, "window:shown", true)
	}
}

func (a *App) NotifyWindowMinimized() {
	go func() {
		time.Sleep(250 * time.Millisecond)
		debug.FreeOSMemory()
		trimProcessTreeMemory()
	}()
}

func (a *App) QuitApp() {
	a.forceQuit.Store(true)
	if a.ctx != nil {
		runtime.Quit(a.ctx)
	}
}

func (a *App) autoEnsureDependencies(ctx context.Context) {
	select {
	case <-ctx.Done():
		return
	case <-time.After(3 * time.Second):
	}
	need := a.detectMissingTools()
	if !need.any() {
		return
	}
	_ = a.runDepsInstall(ctx, need)
}

func (a *App) detectMissingTools() missingTools {
	a.eng.RefreshBinaries()
	ytVer := probeVersion(a.eng.YTDLPBin(), "--version")
	ffVer := probeVersion(a.eng.FFmpegBin(), "-version")
	fpVer := probeVersion(a.eng.FFprobeBin(), "-version")
	nodeVer := probeVersion(a.eng.NodeBin(), "--version")
	return missingTools{
		ytdlp:  ytVer == "",
		ffmpeg: ffVer == "" || fpVer == "",
		node:   nodeVer == "",
	}
}

func (a *App) runDepsInstall(ctx context.Context, need missingTools) error {
	lang := a.eng.GetSettings().Language
	err := a.deps.Install(ctx, a.eng.ManagedBinDir(), lang, need, func(p DepsProgress) {
		if a.ctx != nil {
			runtime.EventsEmit(a.ctx, "deps:progress", p)
		}
	})
	clearProbeCache()
	a.eng.RefreshBinaries()
	if err == nil && a.tray != nil {
		title := "Siphon - Motor pronto"
		body := "yt-dlp, FFmpeg, FFprobe e Node.js instalados no PATH."
		if lang == "en" {
			title = "Siphon - Engine ready"
			body = "yt-dlp, FFmpeg, FFprobe and Node.js installed to PATH."
		}
		a.tray.showBalloon(title, body)
	}
	return err
}

func (a *App) InstallDependencies(forceUpdate bool) error {
	ctx := a.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	need := a.detectMissingTools()
	if forceUpdate {
		need.ytdlp = true
		if !need.ffmpeg && !need.node {
			// Ensure managed bin dir is registered in PATH even when only updating yt-dlp.
			_ = ensureDirInUserPath(a.eng.ManagedBinDir())
		}
	}
	if !need.any() {
		if a.ctx != nil {
			lang := a.eng.GetSettings().Language
			runtime.EventsEmit(a.ctx, "deps:progress", DepsProgress{
				Stage:   "done",
				Tool:    "all",
				Percent: 100,
				Message: localizedMsg(lang,
					"yt-dlp, FFmpeg, FFprobe e Node.js ja estao instalados e prontos!",
					"yt-dlp, FFmpeg, FFprobe and Node.js are already installed and ready!",
				),
			})
		}
		return nil
	}
	return a.runDepsInstall(ctx, need)
}

func (a *App) GetStatus() AppStatus {
	up, errMsg := a.eng.Status()
	ytVer := probeVersion(a.eng.YTDLPBin(), "--version")
	ffVer := probeVersion(a.eng.FFmpegBin(), "-version")
	fpVer := probeVersion(a.eng.FFprobeBin(), "-version")
	nodeVer := probeVersion(a.eng.NodeBin(), "--version")
	autostart := a.getCachedAutostart()

	return AppStatus{
		Version:             appVersion,
		BackendRunning:      up,
		BackendAddr:         "http://" + a.eng.Addr(),
		BackendError:        errMsg,
		YTDLPInstalled:      ytVer != "",
		YTDLPVersion:        ytVer,
		FFmpegInstalled:     ffVer != "",
		FFmpegVersion:       ffVer,
		FFprobeInstalled:    fpVer != "",
		NodeInstalled:       nodeVer != "",
		NodeVersion:         nodeVer,
		ManagedBinDir:       a.eng.ManagedBinDir(),
		DepsInstalling:      a.deps != nil && a.deps.IsInstalling(),
		ExtensionConnected:  a.eng.ExtensionConnected(),
		LastExtensionSeenMs: a.eng.LastExtensionSeenUnix(),
		StartWithWindows:    autostart,
		DefaultExtDir:       defaultExtensionDir(),
	}
}

func (a *App) GetSettings() engine.Settings {
	return a.eng.GetSettings()
}

func (a *App) SaveSettings(next engine.Settings) (engine.Settings, error) {
	next.UpdatedAt = time.Now().UnixMilli()
	if err := setStartWithWindows(next.StartWithWindows, next.StartMinimized); err != nil {
		return engine.Settings{}, fmt.Errorf("autostart error: %w", err)
	}
	a.setCachedAutostart(next.StartWithWindows)
	saved, err := a.eng.SaveSettings(next)
	if err == nil && a.tray != nil {
		a.tray.updateSettings(saved.Language, saved.StartWithWindows)
	}
	return saved, err
}

func (a *App) ListDrives() []DriveInfo {
	return listWindowsDrives()
}

func (a *App) DetectHardware(force bool) engine.HardwareCapabilities {
	return a.eng.DetectHardware(force)
}

func (a *App) GetQueueSnapshot() engine.QueueSnapshot {
	return a.eng.QueueSnapshot()
}

func (a *App) EnqueueDownload(req engine.QueueRequest) (engine.QueueItem, error) {
	if req.Source == "" {
		req.Source = "desktop"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	return a.eng.Enqueue(ctx, req)
}

func (a *App) PauseDownload(id string) error  { return a.eng.PauseDownload(id) }
func (a *App) ResumeDownload(id string) error { return a.eng.ResumeDownload(id) }
func (a *App) RetryDownload(id string) error  { return a.eng.RetryDownload(id) }
func (a *App) RemoveDownload(id string, deleteFile bool) error {
	return a.eng.RemoveDownload(id, deleteFile)
}
func (a *App) PauseAllDownloads()           { a.eng.PauseAll() }
func (a *App) ResumeAllDownloads()          { a.eng.ResumeAll() }
func (a *App) ClearCompletedDownloads() int { return a.eng.ClearCompleted() }

func (a *App) ChooseDownloadFolder(current string) (string, error) {
	if a.ctx == nil {
		return a.eng.GetSettings().DownloadDir, nil
	}
	start := strings.TrimSpace(current)
	if start == "" {
		start = a.eng.GetSettings().DownloadDir
	}
	return runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{
		Title:            "Siphon - Pasta de downloads",
		DefaultDirectory: start,
	})
}

func (a *App) ExportAndExtractExtension(customDir string) (ExportResult, error) {
	if len(a.extZip) == 0 {
		return ExportResult{}, errors.New("pacote da extensao nao encontrado no aplicativo")
	}

	targetDir := strings.TrimSpace(customDir)
	if targetDir == "" {
		targetDir = defaultExtensionDir()
	}
	if isUNCOrDevicePath(targetDir) {
		return ExportResult{}, errors.New("invalid extension target path")
	}
	targetDir = filepath.Clean(targetDir)
	if !filepath.IsAbs(targetDir) {
		abs, err := filepath.Abs(targetDir)
		if err != nil {
			return ExportResult{}, err
		}
		targetDir = abs
	}
	if err := ensurePrivateDir(targetDir); err != nil {
		return ExportResult{}, err
	}

	zipPath := filepath.Join(filepath.Dir(targetDir), "Siphon-Extension.zip")
	if err := writeFileAtomicPrivate(zipPath, a.extZip); err != nil {
		return ExportResult{}, err
	}

	if err := unzipSecure(a.extZip, targetDir); err != nil {
		return ExportResult{}, err
	}

	a.setLastExportDir(targetDir)
	return ExportResult{
		ZipPath:     zipPath,
		ExtractPath: targetDir,
	}, nil
}

func (a *App) ChooseExtensionFolder() (string, error) {
	if a.ctx == nil {
		return defaultExtensionDir(), nil
	}
	return runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{
		Title:            "Siphon - Pasta para extrair a extensao",
		DefaultDirectory: filepath.Dir(defaultExtensionDir()),
	})
}

func (a *App) allowedFolderRoots() []string {
	var roots []string
	if a.eng != nil {
		if dlDir := strings.TrimSpace(a.eng.GetSettings().DownloadDir); dlDir != "" && !isUNCOrDevicePath(dlDir) {
			roots = append(roots, dlDir)
		}
	}
	if extDir := defaultExtensionDir(); extDir != "" && !isUNCOrDevicePath(extDir) {
		roots = append(roots, extDir)
	}
	if lastExt := a.getLastExportDir(); lastExt != "" && !isUNCOrDevicePath(lastExt) {
		roots = append(roots, lastExt)
	}
	return roots
}

func (a *App) OpenFolder(path string) error {
	trimmed := strings.TrimSpace(path)
	if trimmed == "" {
		if a.eng == nil {
			return errors.New("empty path")
		}
		trimmed = strings.TrimSpace(a.eng.GetSettings().DownloadDir)
	}
	if trimmed == "" || isUNCOrDevicePath(trimmed) {
		return errors.New("invalid folder path")
	}
	clean := filepath.Clean(trimmed)
	if !filepath.IsAbs(clean) {
		return errors.New("folder path must be absolute")
	}

	info, err := os.Stat(clean)
	if err != nil {
		return fmt.Errorf("folder not found: %w", err)
	}
	if !info.IsDir() {
		clean = filepath.Dir(clean)
		info, err = os.Stat(clean)
		if err != nil || !info.IsDir() {
			return errors.New("parent folder not found")
		}
	}
	if isSymlinkPath(clean) {
		return errors.New("refusing to open symlink folder")
	}
	resolved, err := resolveExistingPath(clean)
	if err != nil {
		return err
	}

	allowed := false
	for _, root := range a.allowedFolderRoots() {
		if _, ok := pathWithinRoot(root, resolved); ok {
			allowed = true
			break
		}
	}
	if !allowed {
		return errors.New("folder is outside allowed Siphon directories")
	}
	return openPathInExplorer(resolved)
}

func (a *App) OpenFileInOS(path string) error {
	trimmed := strings.TrimSpace(path)
	if trimmed == "" || isUNCOrDevicePath(trimmed) {
		return errors.New("invalid file path")
	}
	clean := filepath.Clean(trimmed)
	if !filepath.IsAbs(clean) {
		return errors.New("file path must be absolute")
	}

	linfo, err := os.Lstat(clean)
	if err != nil {
		return fmt.Errorf("file not found: %w", err)
	}
	if linfo.Mode()&os.ModeSymlink != 0 {
		return errors.New("refusing to open symlink file")
	}
	if !linfo.Mode().IsRegular() {
		return errors.New("path is not a regular file")
	}

	resolved, err := resolveExistingPath(clean)
	if err != nil {
		return err
	}
	if a.eng == nil {
		return errors.New("download directory unavailable")
	}
	dlDir := strings.TrimSpace(a.eng.GetSettings().DownloadDir)
	if _, ok := pathWithinRoot(dlDir, resolved); !ok {
		return errors.New("file is outside configured download directory")
	}
	if isDangerousExecutableExt(resolved) {
		return errors.New("refusing to execute potentially unsafe file type; open the folder instead")
	}
	return openFileInOS(resolved)
}

func (a *App) OpenURL(rawURL string) error {
	u := strings.TrimSpace(rawURL)
	if !strings.HasPrefix(u, "https://") && !strings.HasPrefix(u, "http://") {
		return errors.New("only http/https URLs allowed")
	}
	if a.ctx != nil {
		runtime.BrowserOpenURL(a.ctx, u)
		return nil
	}
	return nil
}

var (
	fallbackExtDirOnce sync.Once
	fallbackExtDirPath string
)

func defaultExtensionDir() string {
	home, err := os.UserHomeDir()
	if err == nil && home != "" {
		return filepath.Join(home, "Downloads", "Siphon-Extension")
	}
	if cacheDir, err := os.UserCacheDir(); err == nil && cacheDir != "" {
		return filepath.Join(cacheDir, "Siphon", "Extension")
	}
	fallbackExtDirOnce.Do(func() {
		if dir, err := os.MkdirTemp("", "siphon-ext-*"); err == nil {
			_ = os.Chmod(dir, 0o700)
			fallbackExtDirPath = dir
		}
	})
	return fallbackExtDirPath
}

func unzipSecure(data []byte, destDir string) error {
	if err := ensurePrivateDir(destDir); err != nil {
		return err
	}
	root, err := os.OpenRoot(destDir)
	if err != nil {
		return err
	}
	defer root.Close()

	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return err
	}

	const maxEntryBytes = 25 << 20
	for _, f := range zr.File {
		if (f.Mode() & os.ModeSymlink) != 0 {
			return fmt.Errorf("symlink archive entry not allowed: %s", f.Name)
		}
		if strings.Contains(f.Name, "..") {
			return fmt.Errorf("invalid archive entry: %s", f.Name)
		}
		rel := filepath.Clean(strings.ReplaceAll(f.Name, "\\", "/"))
		if rel == "." || strings.HasPrefix(rel, "..") || filepath.IsAbs(rel) {
			return fmt.Errorf("invalid archive entry: %s", f.Name)
		}
		if f.FileInfo().IsDir() {
			if err := root.MkdirAll(rel, 0o700); err != nil {
				return err
			}
			continue
		}
		if dir := filepath.Dir(rel); dir != "." && dir != "" {
			if err := root.MkdirAll(dir, 0o700); err != nil {
				return err
			}
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		dst, err := root.OpenFile(rel, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
		if err != nil {
			_ = rc.Close()
			return err
		}
		written, copyErr := io.CopyN(dst, rc, maxEntryBytes+1)
		_ = rc.Close()
		closeErr := dst.Close()
		if copyErr != nil && !errors.Is(copyErr, io.EOF) {
			_ = root.Remove(rel)
			return copyErr
		}
		if written > maxEntryBytes {
			_ = root.Remove(rel)
			return fmt.Errorf("archive entry exceeds size limit: %s", f.Name)
		}
		if closeErr != nil {
			return closeErr
		}
	}
	return nil
}

var (
	probeCacheMu sync.Mutex
	probeCache   = make(map[string]struct {
		val        string
		until      time.Time
		refreshing bool
	})
)

func clearProbeCache() {
	probeCacheMu.Lock()
	clear(probeCache)
	probeCacheMu.Unlock()
}

func execProbeVersion(bin, flag string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, flag)
	configureHiddenCmd(cmd)
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	line := strings.Split(strings.TrimSpace(string(out)), "\n")[0]
	return strings.TrimSpace(line)
}

func probeVersion(bin, flag string) string {
	key := bin + "|" + flag
	now := time.Now()
	probeCacheMu.Lock()
	c, ok := probeCache[key]
	if ok && now.Before(c.until) {
		probeCacheMu.Unlock()
		return c.val
	}
	if ok {
		// Return stale cached value immediately and refresh asynchronously to keep UI responsive.
		val := c.val
		if !c.refreshing {
			c.refreshing = true
			probeCache[key] = c
			go func() {
				fresh := execProbeVersion(bin, flag)
				probeCacheMu.Lock()
				probeCache[key] = struct {
					val        string
					until      time.Time
					refreshing bool
				}{val: fresh, until: time.Now().Add(15 * time.Minute), refreshing: false}
				probeCacheMu.Unlock()
			}()
		}
		probeCacheMu.Unlock()
		return val
	}
	probeCacheMu.Unlock()

	val := execProbeVersion(bin, flag)
	probeCacheMu.Lock()
	probeCache[key] = struct {
		val        string
		until      time.Time
		refreshing bool
	}{val: val, until: time.Now().Add(15 * time.Minute), refreshing: false}
	probeCacheMu.Unlock()
	return val
}
