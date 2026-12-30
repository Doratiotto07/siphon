package images

import "testing"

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
