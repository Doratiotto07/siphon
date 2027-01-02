package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"runtime/debug"
	"syscall"
	"time"

	"github.com/vibexagencyoficial-bit/brave-video-downloader/internal/api"
	"github.com/vibexagencyoficial-bit/brave-video-downloader/internal/config"
	"github.com/vibexagencyoficial-bit/brave-video-downloader/internal/detector"
	"github.com/vibexagencyoficial-bit/brave-video-downloader/internal/downloader"
	"github.com/vibexagencyoficial-bit/brave-video-downloader/internal/images"
	"github.com/vibexagencyoficial-bit/brave-video-downloader/internal/security"
)

func tuneRuntimeMemory() {
	if os.Getenv("GOGC") == "" {
		debug.SetGCPercent(25)
	}
	if os.Getenv("GOMEMLIMIT") == "" {
		debug.SetMemoryLimit(24 << 20)
	}
}

func main() {
	tuneRuntimeMemory()
	cfg := config.Load()
	if err := security.EnsurePrivateDir(cfg.TempDir); err != nil {
		log.Fatalf("failed to create private temp dir %q: %v", cfg.TempDir, err)
	}

	validator := security.NewURLValidator()
	det := detector.NewService(
		cfg.YTDLPBin,
		cfg.FFmpegBin,
		cfg.FFprobeBin,
		cfg.TempDir,
		validator,
		cfg.InspectTimeout,
		cfg.FileTTL,
	)
	dl := downloader.NewManager(
		cfg.YTDLPBin,
		cfg.FFmpegBin,
		cfg.TempDir,
		cfg.MaxConcurrentDownloads,
		cfg.DownloadTimeout,
		cfg.FileTTL,
	)
	dl.SetValidator(validator)

	imgSvc := images.NewService(
		cfg.TempDir,
		cfg.FFmpegBin,
		validator,
		cfg.FileTTL,
	)

	srv := api.NewServer(cfg, det, dl, imgSvc, validator)
	httpServer := &http.Server{
		Addr:              cfg.Addr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	go func() {
		ticker := time.NewTicker(2 * time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				det.CleanupExpired()
				dl.CleanupExpired()
				imgSvc.CleanupExpired()
				debug.FreeOSMemory()
			}
		}
	}()

	go func() {
		log.Printf("brave-video-downloader backend listening on http://%s (yt-dlp=%s, ffmpeg=%s)", cfg.Addr, cfg.YTDLPBin, cfg.FFmpegBin)
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("server error: %v", err)
		}
	}()

	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = httpServer.Shutdown(shutdownCtx)
	dl.Shutdown()
	imgSvc.Shutdown()
	det.Shutdown()
	log.Println("server stopped cleanly")
}
