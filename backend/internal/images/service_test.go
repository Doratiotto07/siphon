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

func TestFetchImageToFileRejectsSVGAndHLS(t *testing.T) {
	cases := []struct {
		name string
		ct   string
		body []byte
	}{
		{"svg", "image/svg+xml", []byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`)},
		{"spoofed-hls", "image/png", []byte("#EXTM3U\n#EXT-X-VERSION:3\nfile:///etc/passwd\n")},
		{"spoofed-html", "image/jpeg", []byte("<!doctype html><html><body>hi</body></html>")},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", tc.ct)
				_, _ = w.Write(tc.body)
			}))
			defer ts.Close()

			svc := &Service{
				baseDir:    t.TempDir(),
				httpClient: ts.Client(),
				ttl:        time.Minute,
				items:      make(map[string]PreparedImage),
			}
			u, _ := url.Parse(ts.URL + "/bad")
			dest := filepath.Join(t.TempDir(), "bad.tmp")
			if _, _, err := svc.fetchImageToFile(context.Background(), u, "", "", dest); err == nil {
				t.Fatalf("expected %s payload to be rejected", tc.name)
			}
		})
	}
}

func TestOpenFileRejectsExpiredItem(t *testing.T) {
	dir := t.TempDir()
	f := filepath.Join(dir, "img.png")
	if err := os.WriteFile(f, []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}, 0o600); err != nil {
		t.Fatal(err)
	}
	svc := &Service{
		baseDir: dir,
		ttl:     time.Minute,
		items: map[string]PreparedImage{
			"0123456789abcdef": {
				ID:        "0123456789abcdef",
				Filename:  "img.png",
				MimeType:  "image/png",
				filePath:  f,
				dir:       dir,
				createdAt: time.Now().Add(-2 * time.Minute),
			},
		},
	}
	if _, _, _, err := svc.OpenFile("0123456789abcdef"); err == nil {
		t.Fatal("expected OpenFile to reject expired item")
	}
}
