package images

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestFetchImageToFileStreamsAndDetectsMime(t *testing.T) {
	pngMagic := append([]byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}, bytes.Repeat([]byte{0x01}, 4096)...)
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/octet-stream")
		_, _ = w.Write(pngMagic)
	}))
	defer ts.Close()

	svc := &Service{
		baseDir:    t.TempDir(),
		httpClient: ts.Client(),
		ttl:        time.Minute,
		items:      make(map[string]PreparedImage),
	}
	u, err := url.Parse(ts.URL + "/sample")
	if err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(t.TempDir(), "out.tmp")
	n, ct, err := svc.fetchImageToFile(context.Background(), u, "", "", dest)
	if err != nil {
		t.Fatalf("fetchImageToFile failed: %v", err)
	}
	if n != int64(len(pngMagic)) {
		t.Fatalf("got %d bytes, want %d", n, len(pngMagic))
	}
	if ct != "image/png" {
		t.Fatalf("got mime %q, want image/png", ct)
	}
	got, err := os.ReadFile(dest)
	if err != nil || !bytes.Equal(got, pngMagic) {
		t.Fatalf("streamed file content mismatch")
	}
}

func TestNormalizeFormat(t *testing.T) {
	cases := map[string]string{
		"":         "original",
		"original": "original",
		"PNG":      "png",
		"jpg":      "jpg",
		"jpeg":     "jpg",
		"exe":      "original",
	}
	for in, want := range cases {
		if got := NormalizeFormat(in); got != want {
			t.Fatalf("NormalizeFormat(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestExtFromMimeOrURL(t *testing.T) {
	if got := ExtFromMimeOrURL("image/webp; charset=utf-8", "https://example.com/a"); got != "webp" {
		t.Fatalf("expected webp, got %q", got)
	}
	if got := ExtFromMimeOrURL("application/octet-stream", "https://example.com/photo.jpeg?w=100"); got != "jpg" {
		t.Fatalf("expected jpg, got %q", got)
	}
	if got := ExtFromMimeOrURL("image/png", "https://example.com/x"); got != "png" {
		t.Fatalf("expected png, got %q", got)
	}
	if got := rawFilenameForExt("../../evil"); got != "raw.jpg" {
		t.Fatalf("expected raw.jpg for invalid ext, got %q", got)
	}
	if got := convertedFilenameForFormat("png"); got != "converted.png" {
		t.Fatalf("expected converted.png, got %q", got)
	}
	if got := convertedFilenameForFormat("../../evil"); got != "converted.jpg" {
		t.Fatalf("expected converted.jpg fallback, got %q", got)
	}
}
