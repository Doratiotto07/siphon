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
