package main

import (
	"archive/zip"
	"bytes"
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

const (
	appName    = "Siphon"
	appVersion = "1.3.4"
)

type DriveInfo struct {
	Root      string  `json:"root"`
	Label     string  `json:"label"`
	FreeGB    float64 `json:"freeGB"`
	TotalGB   float64 `json:"totalGB"`
	IsDefault bool    `json:"isDefault"`
}

type InstallInfo struct {
	Version           string      `json:"version"`
	AppName           string      `json:"appName"`
	DefaultInstallDir string      `json:"defaultInstallDir"`
	DefaultExtDir     string      `json:"defaultExtDir"`
	Drives            []DriveInfo `json:"drives"`
	AlreadyInstalled  bool        `json:"alreadyInstalled"`
	ExistingDir       string      `json:"existingDir"`
	PayloadSizeMB     float64     `json:"payloadSizeMB"`
	HasPayload        bool        `json:"hasPayload"`
}

type InstallOptions struct {
	InstallDir              string `json:"installDir"`
	CreateDesktopShortcut   bool   `json:"createDesktopShortcut"`
	CreateStartMenuShortcut bool   `json:"createStartMenuShortcut"`
	StartWithWindows        bool   `json:"startWithWindows"`
	ExtractExtension        bool   `json:"extractExtension"`
	ExtensionDir            string `json:"extensionDir"`
	LaunchAfterInstall      bool   `json:"launchAfterInstall"`
	Language                string `json:"language"`
}

type InstallResult struct {
	InstallDir    string `json:"installDir"`
	ExePath       string `json:"exePath"`
	ExtensionDir  string `json:"extensionDir"`
	ExtensionZip  string `json:"extensionZip"`
	UninstallPath string `json:"uninstallPath"`
}

type ProgressEvent struct {
	Percent int    `json:"percent"`
	Stage   string `json:"stage"`
	Message string `json:"message"`
}

type Installer struct {
	ctx     context.Context
	payload embed.FS
}

func NewInstaller(payload embed.FS) *Installer {
	return &Installer{payload: payload}
}

func (i *Installer) startup(ctx context.Context) {
	i.ctx = ctx
}

func (i *Installer) GetInstallInfo() InstallInfo {
	drives := listDrives()
	existingDir := getExistingInstallDir()
	defDir := defaultInstallDir(drives)
	if existingDir != "" {
		defDir = existingDir
	}

	var totalBytes int64
	hasExe := false
	for _, name := range []string{"payload/Siphon.exe", "payload/siphon-mcp.exe", "payload/Siphon-Extension.zip"} {
		if data, err := i.payload.ReadFile(name); err == nil {
			totalBytes += int64(len(data))
			if name == "payload/Siphon.exe" && len(data) > 0 {
				hasExe = true
			}
		}
	}

	return InstallInfo{
		Version:           appVersion,
		AppName:           appName,
		DefaultInstallDir: defDir,
		DefaultExtDir:     defaultExtensionDir(),
		Drives:            drives,
		AlreadyInstalled:  existingDir != "",
		ExistingDir:       existingDir,
		PayloadSizeMB:     float64(totalBytes) / (1024 * 1024),
		HasPayload:        hasExe,
	}
}

func (i *Installer) DefaultDirForDrive(root string) string {
	cleanRoot := normalizeDriveRoot(root)
	if cleanRoot == "" {
		return defaultInstallDir(listDrives())
	}
	if localApp := os.Getenv("LOCALAPPDATA"); localApp != "" {
		if strings.EqualFold(filepath.VolumeName(localApp)+"\\", cleanRoot) {
			return filepath.Join(localApp, "Programs", appName)
		}
	}
	return filepath.Join(cleanRoot, appName)
}

func (i *Installer) ChooseInstallFolder(current string) (string, error) {
	if i.ctx == nil {
		return current, nil
	}
	start := strings.TrimSpace(current)
	if start == "" {
		start = defaultInstallDir(listDrives())
	}
	parent := filepath.Dir(start)
	if _, err := os.Stat(parent); err != nil {
		parent = filepath.VolumeName(start) + "\\"
	}
	chosen, err := runtime.OpenDirectoryDialog(i.ctx, runtime.OpenDialogOptions{
		Title:            "Siphon Setup",
		DefaultDirectory: parent,
	})
	if err != nil || strings.TrimSpace(chosen) == "" {
		return "", err
	}
	return normalizeInstallDir(chosen), nil
}

func (i *Installer) Install(opts InstallOptions) (InstallResult, error) {
	installDir := normalizeInstallDir(opts.InstallDir)
	if installDir == "" {
		return InstallResult{}, errors.New("invalid install directory")
	}
	isEn := strings.HasPrefix(strings.ToLower(strings.TrimSpace(opts.Language)), "en")
	msg := func(pt, en string) string {
		if isEn {
			return en
		}
		return pt
	}

	i.emit(5, "prepare", msg("Preparando pasta de instalacao...", "Preparing install folder..."))

	// If upgrading, preserve user settings in %APPDATA%\Siphon and remove the old install directory to save disk space.
	existingDir := getExistingInstallDir()
	if existingDir != "" {
		i.emit(12, "cleanup", msg("Fechando versao anterior e preservando configuracoes...", "Stopping previous version and preserving settings..."))
		stopRunningApp()
		time.Sleep(450 * time.Millisecond)
		migrateLegacyUserData(existingDir)
		if isSafeSiphonInstallDir(existingDir) && !strings.EqualFold(filepath.Clean(existingDir), installDir) {
			i.emit(18, "cleanup", msg("Removendo arquivos da versao anterior...", "Removing previous version files..."))
			_ = os.RemoveAll(existingDir)
		} else if isSafeSiphonInstallDir(existingDir) {
			// Same folder upgrade: remove old binaries/assets while keeping nothing stale behind.
			for _, old := range []string{"Siphon.exe", "siphon-mcp.exe", "Siphon-Extension.zip", "uninstall.cmd", "uninstall.ps1"} {
				_ = os.Remove(filepath.Join(existingDir, old))
			}
		}
	}

	if err := os.MkdirAll(installDir, 0o755); err != nil {
		return InstallResult{}, fmt.Errorf("failed to create install directory: %w", err)
	}

	siphonExeBytes, err := i.payload.ReadFile("payload/Siphon.exe")
	if err != nil || len(siphonExeBytes) == 0 {
		return InstallResult{}, errors.New("embedded Siphon.exe payload missing")
	}

	// Best effort check for free disk space on the selected volume.
	requiredBytes := int64(len(siphonExeBytes))*2 + (20 << 20)
	if free := volumeFreeBytes(installDir); free > 0 && free < uint64(requiredBytes) {
		return InstallResult{}, errors.New(msg(
			"Espaco livre insuficiente no disco selecionado.",
			"Not enough free disk space on the selected drive.",
		))
	}

	i.emit(25, "app", msg("Copiando Siphon.exe...", "Copying Siphon.exe..."))
	exePath := filepath.Join(installDir, "Siphon.exe")
	if err := writeFileWithRetry(exePath, siphonExeBytes, 0o755); err != nil {
		return InstallResult{}, fmt.Errorf("failed to write Siphon.exe: %w", err)
	}

	var totalSize int64 = int64(len(siphonExeBytes))

	if mcpBytes, mcpErr := i.payload.ReadFile("payload/siphon-mcp.exe"); mcpErr == nil && len(mcpBytes) > 0 {
		i.emit(45, "mcp", msg("Copiando servidor MCP (siphon-mcp.exe)...", "Copying MCP server (siphon-mcp.exe)..."))
		mcpPath := filepath.Join(installDir, "siphon-mcp.exe")
		if err := writeFileWithRetry(mcpPath, mcpBytes, 0o755); err != nil {
			return InstallResult{}, fmt.Errorf("failed to write siphon-mcp.exe: %w", err)
		}
		totalSize += int64(len(mcpBytes))
	}

	extZipPath := ""
	extDir := ""
	if extBytes, extErr := i.payload.ReadFile("payload/Siphon-Extension.zip"); extErr == nil && len(extBytes) > 0 {
		i.emit(62, "extension", msg("Copiando pacote da extensao...", "Copying extension package..."))
		extZipPath = filepath.Join(installDir, "Siphon-Extension.zip")
		if err := os.WriteFile(extZipPath, extBytes, 0o600); err != nil {
			return InstallResult{}, fmt.Errorf("failed to write Siphon-Extension.zip: %w", err)
		}
		totalSize += int64(len(extBytes))

		if opts.ExtractExtension {
			extDir = strings.TrimSpace(opts.ExtensionDir)
			if extDir == "" {
				extDir = filepath.Join(installDir, "extension")
			}
			if isUNCOrDevicePath(extDir) {
				return InstallResult{}, errors.New("invalid extension directory")
			}
			extDir = filepath.Clean(extDir)
			i.emit(72, "extension", msg("Extraindo arquivos da extensao...", "Extracting extension files..."))
			if err := unzipSecure(extBytes, extDir); err != nil {
				return InstallResult{}, fmt.Errorf("failed to extract extension: %w", err)
			}
		}
	}

	i.emit(82, "shortcuts", msg("Criando atalhos e desinstalador...", "Creating shortcuts and uninstaller..."))
	uninstallPath, err := writeUninstaller(installDir, extDir)
	if err != nil {
		return InstallResult{}, fmt.Errorf("failed to write uninstaller: %w", err)
	}

	if opts.CreateDesktopShortcut {
		if desktopDir := desktopFolder(); desktopDir != "" {
			_ = createShortcut(filepath.Join(desktopDir, "Siphon.lnk"), exePath, installDir, "Siphon Desktop")
		}
	}
	if opts.CreateStartMenuShortcut {
		if startDir := startMenuFolder(); startDir != "" {
			_ = os.MkdirAll(startDir, 0o755)
			_ = createShortcut(filepath.Join(startDir, "Siphon.lnk"), exePath, installDir, "Siphon Desktop")
			_ = createShortcut(filepath.Join(startDir, "Uninstall Siphon.lnk"), uninstallPath, installDir, "Uninstall Siphon")
		}
	}

	i.emit(92, "registry", msg("Registrando no Windows...", "Registering in Windows..."))
	if err := setStartWithWindows(exePath, opts.StartWithWindows); err != nil {
		return InstallResult{}, fmt.Errorf("failed to update Windows startup entry: %w", err)
	}
	if err := registerUninstall(installDir, exePath, uninstallPath, appVersion, totalSize/1024); err != nil {
		return InstallResult{}, fmt.Errorf("failed to register uninstaller: %w", err)
	}

	i.emit(100, "done", msg("Instalacao concluida com sucesso.", "Installation completed successfully."))
	return InstallResult{
		InstallDir:    installDir,
		ExePath:       exePath,
		ExtensionDir:  extDir,
		ExtensionZip:  extZipPath,
		UninstallPath: uninstallPath,
	}, nil
}

func (i *Installer) LaunchAndQuit(exePath string) error {
	clean := filepath.Clean(strings.TrimSpace(exePath))
	if clean == "" {
		return errors.New("empty executable path")
	}
	if err := launchExe(clean); err != nil {
		return err
	}
	if i.ctx != nil {
		go func() {
			time.Sleep(250 * time.Millisecond)
			runtime.Quit(i.ctx)
		}()
	}
	return nil
}

func (i *Installer) Quit() {
	if i.ctx != nil {
		runtime.Quit(i.ctx)
	}
}

func (i *Installer) OpenFolder(path string) error {
	clean := filepath.Clean(strings.TrimSpace(path))
	if clean == "" {
		return errors.New("empty path")
	}
	return openPathInExplorer(clean)
}

func (i *Installer) OpenURL(rawURL string) error {
	u := strings.TrimSpace(rawURL)
	if !strings.HasPrefix(u, "https://") && !strings.HasPrefix(u, "http://") {
		return errors.New("only http/https URLs allowed")
	}
	if i.ctx != nil {
		runtime.BrowserOpenURL(i.ctx, u)
	}
	return nil
}

func (i *Installer) emit(pct int, stage, message string) {
	if i.ctx != nil {
		runtime.EventsEmit(i.ctx, "install:progress", ProgressEvent{
			Percent: pct,
			Stage:   stage,
			Message: message,
		})
	}
}

func normalizeDriveRoot(root string) string {
	r := strings.TrimSpace(root)
	if len(r) < 2 || r[1] != ':' {
		return ""
	}
	return strings.ToUpper(r[:2]) + "\\"
}

func isUNCOrDevicePath(raw string) bool {
	p := strings.TrimSpace(raw)
	if p == "" {
		return false
	}
	if strings.ContainsRune(p, 0) {
		return true
	}
	return strings.HasPrefix(p, `\\`) || strings.HasPrefix(p, `//`) ||
		strings.HasPrefix(p, `\??\`) || strings.HasPrefix(p, `/??/`)
}

func normalizeInstallDir(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || isUNCOrDevicePath(trimmed) {
		return ""
	}
	cleaned := filepath.Clean(trimmed)
	if cleaned == "" || cleaned == "." {
		return ""
	}
	// If user selected a bare drive root like "D:\", append "\Siphon" so files never clutter the root.
	vol := filepath.VolumeName(cleaned)
	if vol != "" && (cleaned == vol || cleaned == vol+"\\") {
		return filepath.Join(vol+"\\", appName)
	}
	return cleaned
}

func defaultInstallDir(drives []DriveInfo) string {
	if localApp := os.Getenv("LOCALAPPDATA"); localApp != "" {
		return filepath.Join(localApp, "Programs", appName)
	}
	if len(drives) > 0 {
		return filepath.Join(drives[0].Root, appName)
	}
	return filepath.Join(`C:\`, appName)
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

func migrateLegacyUserData(oldDir string) {
	cfgDir, err := os.UserConfigDir()
	if err != nil || cfgDir == "" {
		return
	}
	targetCfgDir := filepath.Join(cfgDir, appName)
	_ = os.MkdirAll(targetCfgDir, 0o755)
	for _, name := range []string{"settings.json", "downloads.json"} {
		dst := filepath.Join(targetCfgDir, name)
		if _, statErr := os.Stat(dst); statErr == nil {
			continue // Existing user config in AppData always wins.
		}
		src := filepath.Join(oldDir, name)
		if data, readErr := os.ReadFile(src); readErr == nil && len(data) > 0 {
			_ = os.WriteFile(dst, data, 0o644)
		}
	}
}

func isSafeSiphonInstallDir(raw string) bool {
	clean := filepath.Clean(strings.TrimSpace(raw))
	if clean == "" || !filepath.IsAbs(clean) || len(clean) < 6 {
		return false
	}
	vol := filepath.VolumeName(clean)
	if vol != "" && (strings.EqualFold(clean, vol) || strings.EqualFold(clean, vol+`\`)) {
		return false
	}
	lower := strings.ToLower(clean)
	for _, blocked := range []string{`c:\windows`, `c:\program files`, `c:\program files (x86)`, `c:\users`} {
		if lower == blocked {
			return false
		}
	}
	// Must contain a known Siphon marker file so we never remove an unrelated directory.
	for _, marker := range []string{"Siphon.exe", "uninstall.cmd"} {
		if _, err := os.Stat(filepath.Join(clean, marker)); err == nil {
			return true
		}
	}
	return false
}

func writeFileWithRetry(path string, data []byte, perm os.FileMode) error {
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		if err := os.WriteFile(path, data, perm); err == nil {
			return nil
		} else {
			lastErr = err
			time.Sleep(400 * time.Millisecond)
		}
	}
	return lastErr
}

type installManifest struct {
	ExtensionDir string `json:"extensionDir,omitempty"`
}

func writeUninstaller(installDir, extDir string) (string, error) {
	manifestBytes, err := json.MarshalIndent(installManifest{ExtensionDir: strings.TrimSpace(extDir)}, "", "  ")
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(installDir, "install-manifest.json"), manifestBytes, 0o600); err != nil {
		return "", err
	}

	psScript := `$ErrorActionPreference = 'SilentlyContinue'
$InstallDir = Split-Path -Parent $MyInvocation.MyCommand.Path
Get-Process -Name 'Siphon' -ErrorAction SilentlyContinue | Stop-Process -Force
Start-Sleep -Milliseconds 300
Remove-ItemProperty -Path 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Run' -Name 'Siphon' -ErrorAction SilentlyContinue
Remove-Item -Path 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Uninstall\Siphon' -Recurse -Force -ErrorAction SilentlyContinue
$Desktop = [Environment]::GetFolderPath('Desktop')
if ($Desktop) { Remove-Item -LiteralPath (Join-Path $Desktop 'Siphon.lnk') -Force -ErrorAction SilentlyContinue }
$StartMenu = Join-Path ([Environment]::GetFolderPath('Programs')) 'Siphon'
if (Test-Path -LiteralPath $StartMenu) { Remove-Item -LiteralPath $StartMenu -Recurse -Force -ErrorAction SilentlyContinue }

# Clean up unpacked browser extension directory recorded during install so the extension
# cannot stay active trusting 127.0.0.1:8787 after uninstall.
$ManifestPath = Join-Path $InstallDir 'install-manifest.json'
if (Test-Path -LiteralPath $ManifestPath) {
    try {
        $Meta = Get-Content -LiteralPath $ManifestPath -Raw | ConvertFrom-Json
        $ExtDir = [string]$Meta.extensionDir
        if ($ExtDir -and $ExtDir.Length -ge 6 -and (Test-Path -LiteralPath $ExtDir)) {
            $ExtManifest = Join-Path $ExtDir 'manifest.json'
            if (Test-Path -LiteralPath $ExtManifest) {
                $RawExt = Get-Content -LiteralPath $ExtManifest -Raw -ErrorAction SilentlyContinue
                if ($RawExt -and $RawExt -match 'Siphon') {
                    Remove-Item -LiteralPath $ExtDir -Recurse -Force -ErrorAction SilentlyContinue
                }
            }
        }
    } catch {}
}

# Remove transient updater/temp caches created under user profile.
$LocalSiphon = Join-Path $env:LOCALAPPDATA 'Siphon'
foreach ($Sub in @('updates', 'temp')) {
    $P = Join-Path $LocalSiphon $Sub
    if ($LocalSiphon -and (Test-Path -LiteralPath $P)) {
        Remove-Item -LiteralPath $P -Recurse -Force -ErrorAction SilentlyContinue
    }
}
$PendingUpdate = Join-Path (Join-Path $env:APPDATA 'Siphon') 'pending-update.json'
if ($env:APPDATA -and (Test-Path -LiteralPath $PendingUpdate)) {
    Remove-Item -LiteralPath $PendingUpdate -Force -ErrorAction SilentlyContinue
}

# Delayed self-removal passing path via environment variable to avoid shell interpolation.
$env:SIPHON_DEL_DIR = $InstallDir
Start-Process -FilePath 'powershell.exe' -ArgumentList '-NoProfile','-NonInteractive','-WindowStyle','Hidden','-Command','Start-Sleep -Seconds 2; if ($env:SIPHON_DEL_DIR -and (Test-Path -LiteralPath $env:SIPHON_DEL_DIR)) { Remove-Item -LiteralPath $env:SIPHON_DEL_DIR -Recurse -Force -ErrorAction SilentlyContinue }' -WindowStyle Hidden
`
	psPath := filepath.Join(installDir, "uninstall.ps1")
	if err := os.WriteFile(psPath, []byte(psScript), 0o600); err != nil {
		return "", err
	}
	cmdScript := "@echo off\r\npowershell.exe -NoProfile -ExecutionPolicy Bypass -File \"%~dp0uninstall.ps1\"\r\n"
	cmdPath := filepath.Join(installDir, "uninstall.cmd")
	if err := os.WriteFile(cmdPath, []byte(cmdScript), 0o600); err != nil {
		return "", err
	}
	return cmdPath, nil
}

func unzipSecure(data []byte, destDir string) error {
	if isUNCOrDevicePath(destDir) {
		return errors.New("invalid destination directory")
	}
	if fi, err := os.Lstat(destDir); err == nil && (fi.Mode()&os.ModeSymlink) != 0 {
		return errors.New("refusing symlink destination directory")
	}
	if err := os.MkdirAll(destDir, 0o700); err != nil {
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
