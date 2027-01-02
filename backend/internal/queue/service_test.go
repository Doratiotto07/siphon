package queue

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/vibexagencyoficial-bit/brave-video-downloader/internal/accel"
	"github.com/vibexagencyoficial-bit/brave-video-downloader/internal/security"
	"github.com/vibexagencyoficial-bit/brave-video-downloader/internal/settings"
)

func TestQueueEnqueueCompleteAndPersist(t *testing.T) {
	tmp := t.TempDir()
	st := settings.NewStore(filepath.Join(tmp, "settings.json"))
	_, _ = st.Save(settings.Settings{
		Language:               "pt-BR",
		DownloadDir:            filepath.Join(tmp, "downloads"),
		OrganizeByType:         true,
		MaxConcurrentDownloads: 2,
		ConnectionsPerDownload: 4,
	})

	payload := bytes.Repeat([]byte("SiphonQueueTest!"), 8192)
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.ServeContent(w, r, "archive.zip", time.Unix(1700000000, 0), bytes.NewReader(payload))
	}))
	defer ts.Close()

	storePath := filepath.Join(tmp, "downloads.json")
	svc := NewService(storePath, "yt-dlp", "ffmpeg", nil, st)
	svc.SetAccelForTest(accel.NewWithClient(ts.Client()))

	item, err := svc.Enqueue(context.Background(), EnqueueRequest{
		URL:    ts.URL + "/archive.zip",
		Title:  "archive.zip",
		Kind:   "file",
		Source: "extension",
	})
	if err != nil {
		t.Fatalf("Enqueue failed: %v", err)
	}

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		snap := svc.Snapshot()
		if len(snap.Items) == 1 && snap.Items[0].State == StateCompleted {
			if snap.Items[0].FinalPath == "" {
				t.Fatal("expected finalPath set")
			}
			if _, statErr := os.Stat(snap.Items[0].FinalPath); statErr != nil {
				t.Fatalf("expected downloaded file to exist: %v", statErr)
			}
			break
		}
		time.Sleep(50 * time.Millisecond)
	}

	if snap := svc.Snapshot(); snap.Items[0].State != StateCompleted {
		t.Fatalf("expected completed, got %+v", snap.Items[0])
	}

	// Reload from disk and verify history persisted.
	reloaded := NewService(storePath, "yt-dlp", "ffmpeg", nil, st)
	rs := reloaded.Snapshot()
	if len(rs.Items) != 1 || rs.Items[0].ID != item.ID || rs.Items[0].State != StateCompleted {
		t.Fatalf("unexpected reloaded snapshot: %+v", rs)
	}
}

func TestDetectKindRequiresExactYouTubeDomain(t *testing.T) {
	if got := detectKind("https://evil-youtube.com/file.bin?list=PL123", "auto"); got == "playlist" {
		t.Fatalf("lookalike hostname must not trigger playlist mode, got %q", got)
	}
	if got := detectKind("https://youtube.com.attacker.test/?list=PL123", "auto"); got == "playlist" {
		t.Fatalf("lookalike suffix hostname must not trigger playlist mode, got %q", got)
	}
	if got := detectKind("https://www.youtube.com/watch?v=abc&list=PL123", "auto"); got != "playlist" {
		t.Fatalf("expected real YouTube list URL to be playlist, got %q", got)
	}
}

func TestQueueTargetDirConfinementAndAudioURLValidation(t *testing.T) {
	tmp := t.TempDir()
	dlDir := filepath.Join(tmp, "downloads")
	outsideDir := filepath.Join(tmp, "outside")
	st := settings.NewStore(filepath.Join(tmp, "settings.json"))
	_, _ = st.Save(settings.Settings{
		Language:               "pt-BR",
		DownloadDir:            dlDir,
		MaxConcurrentDownloads: 1,
		ConnectionsPerDownload: 2,
	})

	validator := security.NewURLValidator()
	svc := NewService(filepath.Join(tmp, "downloads.json"), "yt-dlp", "ffmpeg", validator, st)
	defer svc.Shutdown()

	if _, err := svc.Enqueue(context.Background(), EnqueueRequest{
		URL:       "https://example.com/video.mp4",
		TargetDir: outsideDir,
		Kind:      "video",
	}); err == nil {
		t.Fatal("expected TargetDir outside DownloadDir to be rejected")
	}

	if _, err := svc.Enqueue(context.Background(), EnqueueRequest{
		URL:      "https://example.com/video.mp4",
		AudioURL: "http://127.0.0.1:8080/internal",
		Kind:     "video",
	}); err == nil {
		t.Fatal("expected loopback AudioURL to be rejected")
	}
}
