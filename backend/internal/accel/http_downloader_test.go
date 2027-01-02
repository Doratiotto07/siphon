package accel

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var testModTime = time.Unix(1700000000, 0)

func TestMultiConnectionDownloadAndIntegrity(t *testing.T) {
	payload := make([]byte, 512*1024)
	for i := range payload {
		payload[i] = byte((i*31 + 17) % 256)
	}
	wantHash := sha256.Sum256(payload)

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Disposition", `attachment; filename="../../evil-name.bin"`)
		http.ServeContent(w, r, "data.bin", testModTime, bytes.NewReader(payload))
	}))
	defer ts.Close()

	dl := NewWithClient(ts.Client())
	dest := t.TempDir()
	res, err := dl.Download(context.Background(), Request{
		URL:            ts.URL + "/file.bin",
		DestDir:        dest,
		Connections:    4,
		MinSegmentSize: 64 * 1024,
	})
	if err != nil {
		t.Fatalf("Download failed: %v", err)
	}
	if res.Connections != 4 {
		t.Fatalf("expected 4 connections, got %d", res.Connections)
	}
	if strings.Contains(res.Filename, "..") || strings.Contains(res.Filename, "/") {
		t.Fatalf("unsafe filename not sanitized: %q", res.Filename)
	}
	if filepath.Dir(res.FinalPath) != filepath.Clean(dest) {
		t.Fatalf("path escaped dest dir: %q", res.FinalPath)
	}
	got, err := os.ReadFile(res.FinalPath)
	if err != nil {
		t.Fatalf("ReadFile failed: %v", err)
	}
	if sha256.Sum256(got) != wantHash {
		t.Fatal("SHA-256 mismatch after multi-connection download")
	}
}

func TestDownloadResumeFromCheckpoint(t *testing.T) {
	payload := bytes.Repeat([]byte("SiphonAccelResumeTest!"), 20000)
	wantHash := sha256.Sum256(payload)

	ctx, cancel := context.WithCancel(context.Background())
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Range") != "" && r.Header.Get("Range") != "bytes=0-0" {
			cancel()
		}
		http.ServeContent(w, r, "resume.bin", testModTime, bytes.NewReader(payload))
	}))
	defer ts.Close()

	dl := NewWithClient(ts.Client())
	dest := t.TempDir()

	firstRes, err := dl.Download(ctx, Request{
		URL:            ts.URL + "/resume.bin",
		DestDir:        dest,
		Connections:    4,
		MinSegmentSize: 64 * 1024,
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context canceled, got %v", err)
	}
	if firstRes.MetaPath == "" {
		t.Fatal("expected checkpoint meta path to be created")
	}

	res, err := dl.Download(context.Background(), Request{
		URL:            ts.URL + "/resume.bin",
		DestDir:        dest,
		Connections:    4,
		MinSegmentSize: 64 * 1024,
		ResumeMetaPath: firstRes.MetaPath,
	})
	if err != nil {
		t.Fatalf("Resume failed: %v", err)
	}
	got, err := os.ReadFile(res.FinalPath)
	if err != nil {
		t.Fatal(err)
	}
	if sha256.Sum256(got) != wantHash {
		t.Fatal("SHA-256 mismatch after resume")
	}
}

func TestSanitizeDownloadFilename(t *testing.T) {
	if got := SanitizeDownloadFilename("CON", "txt"); got != "_CON.txt" {
		t.Fatalf("expected reserved name escaped, got %q", got)
	}
	if got := SanitizeDownloadFilename("../../secret", "mp4"); strings.Contains(got, "..") || strings.Contains(got, "/") {
		t.Fatalf("expected traversal stripped, got %q", got)
	}
	for _, ext := range []string{"exe", "bat", "cmd", "ps1", "lnk", "svg", "html", "hta"} {
		got := SanitizeDownloadFilename("payload", ext)
		if !strings.HasSuffix(got, ".bin") {
			t.Fatalf("expected dangerous ext %q to be mapped to .bin, got %q", ext, got)
		}
	}
}

func TestDownloadDoesNotOverwriteExistingFile(t *testing.T) {
	payload1 := []byte("first-file-content-1234567890")
	payload2 := []byte("second-file-content-0987654321")
	current := payload1

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.ServeContent(w, r, "clip.mp4", testModTime, bytes.NewReader(current))
	}))
	defer ts.Close()

	dl := NewWithClient(ts.Client())
	dest := t.TempDir()
	res1, err := dl.Download(context.Background(), Request{URL: ts.URL + "/clip.mp4", DestDir: dest, Connections: 1})
	if err != nil {
		t.Fatalf("first download failed: %v", err)
	}
	current = payload2
	res2, err := dl.Download(context.Background(), Request{URL: ts.URL + "/clip.mp4", DestDir: dest, Connections: 1})
	if err != nil {
		t.Fatalf("second download failed: %v", err)
	}
	if res1.FinalPath == res2.FinalPath {
		t.Fatalf("expected distinct paths to avoid overwrite, both got %q", res1.FinalPath)
	}
	b1, err := os.ReadFile(res1.FinalPath)
	if err != nil || !bytes.Equal(b1, payload1) {
		t.Fatalf("first file was overwritten or corrupted")
	}
	b2, err := os.ReadFile(res2.FinalPath)
	if err != nil || !bytes.Equal(b2, payload2) {
		t.Fatalf("second file content mismatch")
	}
}

func TestDownloaderRejectsYouTubeUMPStream(t *testing.T) {
	umpBody := make([]byte, 31)
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/vnd.yt-ump")
		w.WriteHeader(http.StatusOK)
		if r.Method != http.MethodHead {
			_, _ = w.Write(umpBody)
		}
	}))
	defer ts.Close()

	dest := t.TempDir()
	dl := NewWithClient(ts.Client())
	_, err := dl.Download(context.Background(), Request{
		URL:         ts.URL + "/videoplayback?ump=1&sabr=1",
		DestDir:     dest,
		Connections: 4,
	})
	if !errors.Is(err, ErrNonMediaStream) {
		t.Fatalf("expected ErrNonMediaStream for application/vnd.yt-ump response, got %v", err)
	}
	entries, err := os.ReadDir(dest)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("expected no broken 31-byte videoplayback file written, found %d entries", len(entries))
	}
}
