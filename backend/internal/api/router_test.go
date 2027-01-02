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

	// Non-loopback Host header (DNS rebinding) must be rejected with 403.
	reqRebind := httptest.NewRequest(http.MethodGet, "http://evil.example.com:8787/api/v1/health", nil)
	recRebind := httptest.NewRecorder()
	handler.ServeHTTP(recRebind, reqRebind)
	if recRebind.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for non-loopback Host header, got %d", recRebind.Code)
	}

	// Health stays accessible for diagnostics on loopback Host.
	req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8787/api/v1/health", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}

	// Arbitrary website Origin must be blocked.
	reqEvil := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8787/api/v1/inspect", bytes.NewReader([]byte(`{}`)))
	reqEvil.Header.Set("Origin", "https://evil.example.com")
	recEvil := httptest.NewRecorder()
	handler.ServeHTTP(recEvil, reqEvil)
	if recEvil.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for untrusted origin, got %d", recEvil.Code)
	}

	// Spoofed loopback subdomain Origin must be blocked.
	reqSpoof := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8787/api/v1/inspect", bytes.NewReader([]byte(`{}`)))
	reqSpoof.Header.Set("Origin", "http://127.0.0.1.evil.com")
	recSpoof := httptest.NewRecorder()
	handler.ServeHTTP(recSpoof, reqSpoof)
	if recSpoof.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for spoofed loopback origin, got %d", recSpoof.Code)
	}

	// Unrelated loopback port Origin must be blocked.
	reqOtherPort := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8787/api/v1/inspect", bytes.NewReader([]byte(`{}`)))
	reqOtherPort.Header.Set("Origin", "http://127.0.0.1:9999")
	recOtherPort := httptest.NewRecorder()
	handler.ServeHTTP(recOtherPort, reqOtherPort)
	if recOtherPort.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for unrelated loopback port origin, got %d", recOtherPort.Code)
	}

	// Trusted extension Origin without token fails with 401 when token is configured.
	reqNoTok := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8787/api/v1/downloads", bytes.NewReader([]byte(`{"video_id":"abc"}`)))
	reqNoTok.Header.Set("Origin", "chrome-extension://abcdefghijklmnop")
	recNoTok := httptest.NewRecorder()
	handler.ServeHTTP(recNoTok, reqNoTok)
	if recNoTok.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without token, got %d", recNoTok.Code)
	}

	// With valid token, missing video_id returns 404.
	reqOK := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8787/api/v1/downloads", bytes.NewReader([]byte(`{"video_id":"missing"}`)))
	reqOK.Header.Set("Origin", "chrome-extension://abcdefghijklmnop")
	reqOK.Header.Set("X-Local-Token", "secret-123")
	recOK := httptest.NewRecorder()
	handler.ServeHTTP(recOK, reqOK)
	if recOK.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for missing video_id, got %d", recOK.Code)
	}
}

func TestSettingsHTTPBlocksDesktopOnlyFieldsAndRejectsStaleVersion(t *testing.T) {
	srv := newTestServer(t, "")
	handler := srv.Handler()

	before := srv.settings.Get()
	body := []byte(`{"startWithWindows":true,"runInBackground":false,"downloadDir":"C:\\Windows\\System32","bandwidthLimitKBps":999,"extensionEnabled":false}`)
	req := httptest.NewRequest(http.MethodPut, "http://127.0.0.1:8787/api/v1/settings", bytes.NewReader(body))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	after := srv.settings.Get()
	if after.ExtensionEnabled {
		t.Fatal("expected extensionEnabled to be updated via HTTP settings")
	}
	if after.StartWithWindows != before.StartWithWindows ||
		after.RunInBackground != before.RunInBackground ||
		after.DownloadDir != before.DownloadDir ||
		after.BandwidthLimitKBps != before.BandwidthLimitKBps {
		t.Fatalf("desktop-only settings must not be mutated via HTTP API: before=%+v after=%+v", before, after)
	}

	// Stale baseUpdatedAt must return 409 Conflict.
	staleBody, _ := json.Marshal(map[string]any{
		"extensionEnabled": true,
		"baseUpdatedAt":    after.UpdatedAt - 1000,
	})
	reqStale := httptest.NewRequest(http.MethodPut, "http://127.0.0.1:8787/api/v1/settings", bytes.NewReader(staleBody))
	recStale := httptest.NewRecorder()
	handler.ServeHTTP(recStale, reqStale)
	if recStale.Code != http.StatusConflict {
		t.Fatalf("expected 409 Conflict for stale baseUpdatedAt, got %d", recStale.Code)
	}
}

func TestSafeRasterThumbContentTypeRejectsSVG(t *testing.T) {
	if _, ok := safeRasterThumbContentType("image/svg+xml"); ok {
		t.Fatal("expected image/svg+xml to be rejected")
	}
	if ct, ok := safeRasterThumbContentType("image/png; charset=utf-8"); !ok || ct != "image/png" {
		t.Fatalf("expected image/png, got %q ok=%v", ct, ok)
	}
	if ct, ok := safeRasterThumbContentType("text/html"); !ok || ct != "image/jpeg" {
		t.Fatalf("expected fallback image/jpeg, got %q ok=%v", ct, ok)
	}
}

func TestInspectRejectsLocalURL(t *testing.T) {
	srv := newTestServer(t, "")
	body, _ := json.Marshal(map[string]any{"page_url": "http://127.0.0.1:9000/secret"})
	req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8787/api/v1/inspect", bytes.NewReader(body))
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for blocked loopback URL, got %d (%s)", rec.Code, rec.Body.String())
	}
}
