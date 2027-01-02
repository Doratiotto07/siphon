package config

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/vibexagencyoficial-bit/brave-video-downloader/internal/security"
)

type Config struct {
	Addr                   string
	TempDir                string
	MaxConcurrentDownloads int
	FileTTL                time.Duration
	InspectTimeout         time.Duration
	DownloadTimeout        time.Duration
	LocalToken             string
	YTDLPBin               string
	FFmpegBin              string
	FFprobeBin             string
	NodeBin                string
}

func defaultTempDir() string {
	if cacheDir, err := os.UserCacheDir(); err == nil && strings.TrimSpace(cacheDir) != "" {
		return filepath.Join(cacheDir, "Siphon", "temp")
	}
	if cfgDir, err := os.UserConfigDir(); err == nil && strings.TrimSpace(cfgDir) != "" {
		return filepath.Join(cfgDir, "Siphon", "temp")
	}
	if dir, err := os.MkdirTemp("", "siphon-temp-*"); err == nil && dir != "" {
		_ = os.Chmod(dir, 0o700)
		return dir
	}
	return ""
}

func Load() Config {
	tempDir := envOr("TEMP_DIR", defaultTempDir())

	// Make sure Siphon's managed bin dir is visible to child processes (e.g. yt-dlp finding ffmpeg/node),
	// only after verifying it is a private user-owned directory.
	if binDir := ManagedBinDir(); binDir != "" {
		if err := security.VerifyPrivateDir(binDir); err == nil {
			AddDirToProcessPath(binDir)
		}
	}

	cfg := Config{
		Addr:                   envOr("ADDR", "127.0.0.1:8787"),
		TempDir:                tempDir,
		MaxConcurrentDownloads: envInt("MAX_CONCURRENT_DOWNLOADS", 2),
		FileTTL:                time.Duration(envInt("FILE_TTL_MINUTES", 20)) * time.Minute,
		InspectTimeout:         time.Duration(envInt("INSPECT_TIMEOUT_SECONDS", 25)) * time.Second,
		DownloadTimeout:        time.Duration(envInt("DOWNLOAD_TIMEOUT_MINUTES", 60)) * time.Minute,
		LocalToken:             os.Getenv("LOCAL_TOKEN"),
		YTDLPBin:               ResolveBinary("YTDLP_BIN", "yt-dlp"),
		FFmpegBin:              ResolveBinary("FFMPEG_BIN", "ffmpeg"),
		FFprobeBin:             ResolveBinary("FFPROBE_BIN", "ffprobe"),
		NodeBin:                ResolveBinary("NODE_BIN", "node"),
	}
	if cfg.MaxConcurrentDownloads < 1 {
		cfg.MaxConcurrentDownloads = 1
	}
	if cfg.FileTTL < time.Minute {
		cfg.FileTTL = time.Minute
	}
	return cfg
}

// ManagedBinDir returns the per-user directory where Siphon installs managed CLI tools
// (yt-dlp, ffmpeg, ffprobe, node) without requiring administrator privileges.
// Never falls back to a predictable shared OS temp directory.
func ManagedBinDir() string {
	if runtime.GOOS == "windows" {
		if localApp := strings.TrimSpace(os.Getenv("LOCALAPPDATA")); localApp != "" && !security.IsUNCOrDevicePath(localApp) {
			return filepath.Join(localApp, "Siphon", "bin")
		}
	}
	if cfgDir, err := os.UserConfigDir(); err == nil && strings.TrimSpace(cfgDir) != "" && !security.IsUNCOrDevicePath(cfgDir) {
		return filepath.Join(cfgDir, "Siphon", "bin")
	}
	if cacheDir, err := os.UserCacheDir(); err == nil && strings.TrimSpace(cacheDir) != "" && !security.IsUNCOrDevicePath(cacheDir) {
		return filepath.Join(cacheDir, "Siphon", "bin")
	}
	return ""
}

// AddDirToProcessPath appends dir to the current process PATH if not already present.
func AddDirToProcessPath(dir string) {
	clean := filepath.Clean(strings.TrimSpace(dir))
	if clean == "" || clean == "." {
		return
	}
	cur := os.Getenv("PATH")
	sep := string(os.PathListSeparator)
	for _, entry := range filepath.SplitList(cur) {
		if equalPathEntry(entry, clean) {
			return
		}
	}
	if cur == "" {
		_ = os.Setenv("PATH", clean)
	} else {
		_ = os.Setenv("PATH", cur+sep+clean)
	}
}

func equalPathEntry(a, b string) bool {
	ca := filepath.Clean(strings.TrimSpace(a))
	cb := filepath.Clean(strings.TrimSpace(b))
	if runtime.GOOS == "windows" {
		return strings.EqualFold(ca, cb)
	}
	return ca == cb
}

// ResolveBinary locates an executable checking env overrides, Siphon's managed bin dir
// (so updated managed tools take effect immediately), PATH, executable sibling folders,
// and common Windows tool locations.
func ResolveBinary(envKey, defaultName string) string {
	if custom := strings.TrimSpace(os.Getenv(envKey)); custom != "" {
		return custom
	}
	exeName := defaultName
	if runtime.GOOS == "windows" && !strings.HasSuffix(strings.ToLower(exeName), ".exe") {
		exeName += ".exe"
	}
	if managed := ManagedBinDir(); managed != "" {
		if err := security.VerifyPrivateDir(managed); err == nil {
			candidate := filepath.Join(managed, exeName)
			if err := security.VerifyExistingFilePrivate(candidate); err == nil {
				return candidate
			}
		}
	}
	if p, err := exec.LookPath(defaultName); err == nil {
		return p
	}
	for _, dir := range extraSearchDirs(defaultName) {
		if dir == "" {
			continue
		}
		candidate := filepath.Join(dir, exeName)
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return candidate
		}
	}
	return defaultName
}

func extraSearchDirs(toolName string) []string {
	var dirs []string
	if managed := ManagedBinDir(); managed != "" {
		if err := security.VerifyPrivateDir(managed); err == nil {
			dirs = append(dirs, managed)
		}
	}
	if exe, err := os.Executable(); err == nil && exe != "" {
		exeDir := filepath.Dir(exe)
		dirs = append(dirs, filepath.Join(exeDir, "bin"), exeDir)
	}
	if runtime.GOOS == "windows" {
		if localApp := strings.TrimSpace(os.Getenv("LOCALAPPDATA")); localApp != "" && !security.IsUNCOrDevicePath(localApp) {
			dirs = append(dirs, filepath.Join(localApp, "Microsoft", "WinGet", "Links"))
		}
		if home, err := os.UserHomeDir(); err == nil && home != "" && !security.IsUNCOrDevicePath(home) {
			dirs = append(dirs, filepath.Join(home, "scoop", "shims"))
		}
		if strings.EqualFold(toolName, "node") {
			if pf := strings.TrimSpace(os.Getenv("ProgramFiles")); pf != "" && !security.IsUNCOrDevicePath(pf) {
				dirs = append(dirs, filepath.Join(pf, "nodejs"))
			}
		}
	}
	return dirs
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func envInt(key string, fallback int) int {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return fallback
	}
	return n
}
