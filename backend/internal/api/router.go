package api

import (
	"context"
	"net/http"
	"os/exec"
	"strings"
	"time"

	"github.com/vibexagencyoficial-bit/brave-video-downloader/internal/config"
	"github.com/vibexagencyoficial-bit/brave-video-downloader/internal/detector"
	"github.com/vibexagencyoficial-bit/brave-video-downloader/internal/downloader"
	"github.com/vibexagencyoficial-bit/brave-video-downloader/internal/images"
	"github.com/vibexagencyoficial-bit/brave-video-downloader/internal/security"
)

type Server struct {
	cfg        config.Config
	detector   *detector.Service
	downloader *downloader.Manager
	images     *images.Service
	validator  *security.URLValidator
	localToken string
	httpClient *http.Client
	mux        *http.ServeMux
}

func NewServer(cfg config.Config, det *detector.Service, dl *downloader.Manager, img *images.Service, validator *security.URLValidator) *Server {
	if validator == nil {
		validator = security.NewURLValidator()
	}
	s := &Server{
		cfg:        cfg,
		detector:   det,
		downloader: dl,
		images:     img,
		validator:  validator,
		localToken: cfg.LocalToken,
		httpClient: validator.NewSafeHTTPClient(8 * time.Second),
		mux:        http.NewServeMux(),
	}
	s.routes()
	return s
}

func (s *Server) Handler() http.Handler {
	return s.withCORSAndAuth(s.mux)
}

func (s *Server) routes() {
	s.mux.HandleFunc("GET /api/v1/health", s.handleHealth)
	s.mux.HandleFunc("POST /api/v1/inspect", s.handleInspect)
	s.mux.HandleFunc("GET /api/v1/thumb/{id}", s.handleThumb)
	s.mux.HandleFunc("POST /api/v1/downloads", s.handleCreateDownload)
	s.mux.HandleFunc("GET /api/v1/downloads/{id}", s.handleGetDownload)
	s.mux.HandleFunc("GET /api/v1/downloads/{id}/events", s.handleDownloadEvents)
	s.mux.HandleFunc("GET /api/v1/downloads/{id}/file", s.handleDownloadFile)
	s.mux.HandleFunc("DELETE /api/v1/downloads/{id}", s.handleCancelDownload)
	s.mux.HandleFunc("POST /api/v1/images/prepare", s.handlePrepareImage)
	s.mux.HandleFunc("GET /api/v1/images/{id}/file", s.handleDownloadImageFile)
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()

	ytdlpVer := probeToolVersion(ctx, s.cfg.YTDLPBin, "--version")
	ffmpegVer := probeToolVersion(ctx, s.cfg.FFmpegBin, "-version")

	writeJSON(w, http.StatusOK, map[string]any{
		"status":         "ok",
		"ytdlp":          ytdlpVer != "",
		"ytdlp_version":  ytdlpVer,
		"ffmpeg":         ffmpegVer != "",
		"ffmpeg_version": ffmpegVer,
		"token_required": s.localToken != "",
	})
}

func probeToolVersion(ctx context.Context, bin, flag string) string {
	out, err := exec.CommandContext(ctx, bin, flag).Output()
	if err != nil {
		return ""
	}
	firstLine := strings.Split(strings.TrimSpace(string(out)), "\n")[0]
	return strings.TrimSpace(firstLine)
}
