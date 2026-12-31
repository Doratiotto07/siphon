package main

import (
	"archive/zip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestValidateDepsURL(t *testing.T) {
	allowed := []string{
		"https://api.github.com/repos/yt-dlp/yt-dlp/releases/latest",
		"https://github.com/yt-dlp/yt-dlp/releases/download/2026.12.12/yt-dlp.exe",
		"https://objects.githubusercontent.com/github-production-release-asset/123",
		"https://nodejs.org/dist/index.json",
		"https://nodejs.org/dist/v26.15.1/node-v26.15.1-win-x64.zip",
	}
	for _, u := range allowed {
		if _, err := validateDepsURL(u); err != nil {
			t.Fatalf("expected allowed URL %q, got error: %v", u, err)
		}
	}

	blocked := []string{
		"http://nodejs.org/dist/index.json",
		"https://evil.example.com/yt-dlp.exe",
		"file:///C:/Windows/System32/cmd.exe",
	}
	for _, u := range blocked {
		if _, err := validateDepsURL(u); err == nil {
			t.Fatalf("expected blocked URL %q to fail validation", u)
		}
	}
}

func TestParseGitHubDigestAndNodeLTSPicker(t *testing.T) {
	valid := "sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	if got := parseGitHubDigestSHA256(valid); len(got) != 64 {
		t.Fatalf("expected 64-char sha256, got %q", got)
	}
	if got := parseGitHubDigestSHA256("md5:1234"); got != "" {
		t.Fatalf("expected empty digest for md5, got %q", got)
	}

	ver, err := pickLatestNodeLTSWin64([]nodeDistEntry{
		{Version: "v27.1.0", LTS: false, Files: []string{"win-x64-zip"}},
		{Version: "v26.15.1", LTS: "Lithium", Files: []string{"linux-x64", "win-x64-zip"}},
		{Version: "v24.10.0", LTS: "Krypton", Files: []string{"win-x64-zip"}},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if ver != "v26.15.1" {
		t.Fatalf("expected v26.15.1, got %q", ver)
	}
}

func TestExtractNamedBinariesFromZip(t *testing.T) {
	tmp := t.TempDir()
	zipPath := filepath.Join(tmp, "bundle.zip")
	f, err := os.Create(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	entries := map[string]string{
		"ffmpeg-9.1/bin/ffmpeg.exe":  "FAKE_FFMPEG_BIN",
		"ffmpeg-9.1/bin/ffprobe.exe": "FAKE_FFPROBE_BIN",
		"ffmpeg-9.1/bin/ffplay.exe":  "IGNORED_FFPLAY",
		"../evil.exe":                "SHOULD_BE_SKIPPED",
	}
	for name, body := range entries {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}

	destDir := filepath.Join(tmp, "bin")
	if err := os.MkdirAll(destDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := extractNamedBinariesFromZip(zipPath, destDir, []string{"ffmpeg.exe", "ffprobe.exe"}); err != nil {
		t.Fatalf("extractNamedBinariesFromZip failed: %v", err)
	}

	for _, name := range []string{"ffmpeg.exe", "ffprobe.exe"} {
		raw, err := os.ReadFile(filepath.Join(destDir, name))
		if err != nil {
			t.Fatalf("expected %s to exist: %v", name, err)
		}
		if !strings.HasPrefix(string(raw), "FAKE_") {
			t.Fatalf("unexpected content for %s: %q", name, string(raw))
		}
	}
	if _, err := os.Stat(filepath.Join(destDir, "ffplay.exe")); !os.IsNotExist(err) {
		t.Fatal("expected ffplay.exe not to be extracted")
	}
	if _, err := os.Stat(filepath.Join(tmp, "evil.exe")); !os.IsNotExist(err) {
		t.Fatal("expected Zip-Slip ../evil.exe not to be extracted")
	}
}
