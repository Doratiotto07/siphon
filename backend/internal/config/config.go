package config

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"time"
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
}

func Load() Config {
	tempDir := envOr("TEMP_DIR", filepath.Join(os.TempDir(), "brave-video-downloader"))

	cfg := Config{
		Addr:                   envOr("ADDR", "127.0.0.1:8787"),
		TempDir:                tempDir,
		MaxConcurrentDownloads: envInt("MAX_CONCURRENT_DOWNLOADS", 2),
		FileTTL:                time.Duration(envInt("FILE_TTL_MINUTES", 20)) * time.Minute,
		InspectTimeout:         time.Duration(envInt("INSPECT_TIMEOUT_SECONDS", 25)) * time.Second,
		DownloadTimeout:        time.Duration(envInt("DOWNLOAD_TIMEOUT_MINUTES", 60)) * time.Minute,
		LocalToken:             os.Getenv("LOCAL_TOKEN"),
		YTDLPBin:               resolveBin("YTDLP_BIN", "yt-dlp"),
		FFmpegBin:              resolveBin("FFMPEG_BIN", "ffmpeg"),
		FFprobeBin:             resolveBin("FFPROBE_BIN", "ffprobe"),
	}
	if cfg.MaxConcurrentDownloads < 1 {
		cfg.MaxConcurrentDownloads = 1
	}
	if cfg.FileTTL < time.Minute {
		cfg.FileTTL = time.Minute
	}
	return cfg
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

func resolveBin(envKey, defaultName string) string {
	if custom := os.Getenv(envKey); custom != "" {
		return custom
	}
	if p, err := exec.LookPath(defaultName); err == nil {
		return p
	}
	return defaultName
}
