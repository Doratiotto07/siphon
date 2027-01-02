package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
)

func TestCompareSemver(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"1.2.0", "1.2.0", 0},
		{"v1.2.1", "1.2.0", 1},
		{"1.3.0", "1.2.9", 1},
		{"2.0.0", "1.9.9", 1},
		{"1.2.0", "1.2.1", -1},
		{"1.2.0", "1.2.0-beta.1", 1},
		{"1.2.0-alpha", "1.2.0", -1},
	}
	for _, tc := range cases {
		if got := compareSemver(tc.a, tc.b); got != tc.want {
			t.Errorf("compareSemver(%q, %q) = %d, want %d", tc.a, tc.b, got, tc.want)
		}
	}
}

func TestValidateReleaseAssetURL(t *testing.T) {
	good := []string{
		"https://github.com/Doratiotto07/siphon/releases/download/v1.3.0/Siphon-Setup-v1.3.0-windows-x64.exe",
		"https://objects.githubusercontent.com/github-production-release-asset-2e65be/file.exe",
		"https://release-assets.githubusercontent.com/github-production-release-asset/file.exe",
	}
	for _, u := range good {
		if _, err := validateReleaseAssetURL(u); err != nil {
			t.Errorf("expected valid URL %q, got error: %v", u, err)
		}
	}

	bad := []string{
		"http://github.com/Doratiotto07/siphon/releases/download/v1.3.0/a.exe",
		"https://evil.example.com/Siphon-Setup.exe",
		"https://user:pass@github.com/a.exe",
		"https://127.0.0.1/a.exe",
	}
	for _, u := range bad {
		if _, err := validateReleaseAssetURL(u); err == nil {
			t.Errorf("expected error for untrusted URL %q, got nil", u)
		}
	}
}

func TestSelectInstallerAssetPrefersX64(t *testing.T) {
	assets := []ghReleaseAsset{
		{
			Name:               "Siphon-Setup-v1.3.0-windows-amd64.exe",
			Size:               1000,
			BrowserDownloadURL: "https://github.com/Doratiotto07/siphon/releases/download/v1.3.0/Siphon-Setup-v1.3.0-windows-amd64.exe",
		},
		{
			Name:               "Siphon-Setup-v1.3.0-windows-x64.exe",
			Size:               1024,
			BrowserDownloadURL: "https://github.com/Doratiotto07/siphon/releases/download/v1.3.0/Siphon-Setup-v1.3.0-windows-x64.exe",
		},
		{
			Name:               "SHA256SUMS.txt",
			Size:               256,
			BrowserDownloadURL: "https://github.com/Doratiotto07/siphon/releases/download/v1.3.0/SHA256SUMS.txt",
		},
	}

	inst, sums := selectInstallerAsset(assets)
	if inst.Name != "Siphon-Setup-v1.3.0-windows-x64.exe" {
		t.Fatalf("got installer %q, want windows-x64", inst.Name)
	}
	if sums == "" {
		t.Fatalf("expected SHA256SUMS.txt URL to be detected")
	}
}

func TestParseSHA256SumsAndSanitizeFilename(t *testing.T) {
	sample := "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef  Siphon-Setup-v1.3.0-windows-x64.exe\n"
	got := parseSHA256Sums(sample, "Siphon-Setup-v1.3.0-windows-x64.exe")
	if got != "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef" {
		t.Fatalf("unexpected sha256: %q", got)
	}

	if _, err := sanitizeInstallerFilename("Siphon-Setup-v1.3.0-windows-x64.exe"); err != nil {
		t.Fatalf("valid filename rejected: %v", err)
	}
	for _, bad := range []string{"../evil.exe", "setup.bat", "a/b/c.ps1"} {
		if _, err := sanitizeInstallerFilename(bad); err == nil {
			t.Errorf("expected bad filename %q to be rejected", bad)
		}
	}
}

func TestUpdaterCheckAndPendingChangelog(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(ghReleaseResponse{
			TagName: "v9.9.9",
			Name:    "Siphon v9.9.9",
			Body:    "### Novidades\n- Acelerador ainda mais rapido\n- Suporte Intel e AMD x64",
			HTMLURL: "https://github.com/Doratiotto07/siphon/releases/tag/v9.9.9",
			Assets: []ghReleaseAsset{
				{
					Name:               "Siphon-Setup-v9.9.9-windows-x64.exe",
					Size:               2048,
					BrowserDownloadURL: "https://github.com/Doratiotto07/siphon/releases/download/v9.9.9/Siphon-Setup-v9.9.9-windows-x64.exe",
				},
			},
		})
	}))
	defer srv.Close()

	u := newUpdaterService()
	u.latestAPIOverride = srv.URL
	u.pendingFilePath = filepath.Join(t.TempDir(), "pending-update.json")

	info := u.Check(context.Background(), true)
	if info.Error != "" {
		t.Fatalf("unexpected check error: %s", info.Error)
	}
	if !info.UpdateAvailable || info.LatestVersion != "9.9.9" {
		t.Fatalf("expected update 9.9.9 available, got %+v", info)
	}
	if info.AssetName != "Siphon-Setup-v9.9.9-windows-x64.exe" {
		t.Fatalf("unexpected asset name: %q", info.AssetName)
	}

	if err := u.savePendingUpdate(pendingUpdateRecord{
		FromVersion: "1.2.0",
		ToVersion:   "9.9.9",
		Title:       info.ReleaseTitle,
		Notes:       info.ReleaseNotes,
		ReleaseURL:  info.ReleaseURL,
	}); err != nil {
		t.Fatalf("savePendingUpdate failed: %v", err)
	}

	rec := u.loadPendingUpdate()
	if rec == nil || rec.ToVersion != "9.9.9" || rec.FromVersion != "1.2.0" {
		t.Fatalf("unexpected loaded pending record: %+v", rec)
	}
	u.clearPendingUpdate()
	if u.loadPendingUpdate() != nil {
		t.Fatalf("expected pending update record to be cleared")
	}
}

func TestUpdaterDownloadAndLaunchFailsClosedWithoutChecksums(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(ghReleaseResponse{
			TagName: "v9.9.9",
			Name:    "Siphon v9.9.9",
			HTMLURL: "https://github.com/Doratiotto07/siphon/releases/tag/v9.9.9",
			Assets: []ghReleaseAsset{
				{
					Name:               "Siphon-Setup-v9.9.9-windows-x64.exe",
					Size:               2048,
					BrowserDownloadURL: "https://github.com/Doratiotto07/siphon/releases/download/v9.9.9/Siphon-Setup-v9.9.9-windows-x64.exe",
				},
			},
		})
	}))
	defer srv.Close()

	u := newUpdaterService()
	u.latestAPIOverride = srv.URL
	u.pendingFilePath = filepath.Join(t.TempDir(), "pending-update.json")

	err := u.DownloadAndLaunch(context.Background(), "en", nil)
	if err == nil {
		t.Fatalf("expected DownloadAndLaunch to fail closed when SHA256SUMS.txt is missing")
	}
}
