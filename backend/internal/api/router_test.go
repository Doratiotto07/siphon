package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/vibexagencyoficial-bit/brave-video-downloader/internal/config"
	"github.com/vibexagencyoficial-bit/brave-video-downloader/internal/detector"
	"github.com/vibexagencyoficial-bit/brave-video-downloader/internal/downloader"
	"github.com/vibexagencyoficial-bit/brave-video-downloader/internal/images"
	"github.com/vibexagencyoficial-bit/brave-video-downloader/internal/security"
)

func newTestServer(t *testing.T, token string) *Server {
	t.Helper()
	tmp := t.TempDir()
	cfg := config.Config{
		Addr:                   "127.0.0.1:0",
		TempDir:                tmp,
		MaxConcurrentDownloads: 1,
		FileTTL:                time.Minute,
		InspectTimeout:         2 * time.Second,
		DownloadTimeout:        5 * time.Second,
		LocalToken:             token,
		YTDLPBin:               "nonexistent-ytdlp",
		FFmpegBin:              "nonexistent-ffmpeg",
		FFprobeBin:             "nonexistent-ffprobe",
	}
	v := security.NewURLValidator()
	det := detector.NewService(cfg.YTDLPBin, cfg.FFmpegBin, cfg.FFprobeBin, tmp, v, cfg.InspectTimeout, cfg.FileTTL)
	dl := downloader.NewManager(cfg.YTDLPBin, cfg.FFmpegBin, tmp, cfg.MaxConcurrentDownloads, cfg.DownloadTimeout, cfg.FileTTL)
	imgSvc := images.NewService(tmp, cfg.FFmpegBin, v, cfg.FileTTL)
	return NewServer(cfg, det, dl, imgSvc, v)
}

func TestHealthAndCORSProtection(t *testing.T) {
	srv := newTestServer(t, "secret-123")
	handler := srv.Handler()

	// Health stays accessible for diagnostics.
	req := httptest.NewRequest(http.MethodGet, "/api/v1/health", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}

	// Arbitrary website Origin must be blocked.
	reqEvil := httptest.NewRequest(http.MethodPost, "/api/v1/inspect", bytes.NewReader([]byte(`{}`)))
	reqEvil.Header.Set("Origin", "https://evil.example.com")
	recEvil := httptest.NewRecorder()
	handler.ServeHTTP(recEvil, reqEvil)
	if recEvil.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for untrusted origin, got %d", recEvil.Code)
	}

	// Spoofed loopback subdomain Origin must be blocked.
	reqSpoof := httptest.NewRequest(http.MethodPost, "/api/v1/inspect", bytes.NewReader([]byte(`{}`)))
	reqSpoof.Header.Set("Origin", "http://127.0.0.1.evil.com")
	recSpoof := httptest.NewRecorder()
	handler.ServeHTTP(recSpoof, reqSpoof)
	if recSpoof.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for spoofed loopback origin, got %d", recSpoof.Code)
	}

	// Trusted extension Origin without token fails with 401 when token is configured.
	reqNoTok := httptest.NewRequest(http.MethodPost, "/api/v1/downloads", bytes.NewReader([]byte(`{"video_id":"abc"}`)))
	reqNoTok.Header.Set("Origin", "chrome-extension://abcdefghijklmnop")
	recNoTok := httptest.NewRecorder()
	handler.ServeHTTP(recNoTok, reqNoTok)
	if recNoTok.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without token, got %d", recNoTok.Code)
	}

	// With valid token, missing video_id returns 404.
	reqOK := httptest.NewRequest(http.MethodPost, "/api/v1/downloads", bytes.NewReader([]byte(`{"video_id":"missing"}`)))
	reqOK.Header.Set("Origin", "chrome-extension://abcdefghijklmnop")
	reqOK.Header.Set("X-Local-Token", "secret-123")
	recOK := httptest.NewRecorder()
	handler.ServeHTTP(recOK, reqOK)
	if recOK.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for missing video_id, got %d", recOK.Code)
	}
}

func TestInspectRejectsLocalURL(t *testing.T) {
	srv := newTestServer(t, "")
	body, _ := json.Marshal(map[string]any{"page_url": "http://127.0.0.1:9000/secret"})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/inspect", bytes.NewReader(body))
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for blocked loopback URL, got %d (%s)", rec.Code, rec.Body.String())
	}
}
