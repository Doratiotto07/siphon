package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/vibexagencyoficial-bit/brave-video-downloader/internal/mcp"
)

func main() {
	apiBase := os.Getenv("SIPHON_API_URL")
	localToken := os.Getenv("LOCAL_TOKEN")
	defaultDir := os.Getenv("SIPHON_DOWNLOAD_DIR")

	srv := mcp.NewServer(apiBase, localToken, defaultDir)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := srv.ServeStdio(ctx, os.Stdin, os.Stdout); err != nil {
		log.Fatalf("siphon-mcp error: %v", err)
	}
}
