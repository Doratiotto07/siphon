package settings

import (
	"os"
	"path/filepath"
	"testing"
)

func TestStoreSaveLoadAndNormalize(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	st := NewStore(path)

	def := st.Get()
	if def.Language != "pt-BR" || !def.ExtensionEnabled || !def.OverlayVideo || !def.RunInBackground || !def.RouteExtensionToDesktop {
		t.Fatalf("unexpected defaults: %+v", def)
	}
	if def.ConnectionsPerDownload != 8 || def.MaxConcurrentDownloads != 3 {
		t.Fatalf("unexpected accelerator defaults: %+v", def)
	}

	customDir := filepath.Join(t.TempDir(), "Downloads")
	saved, err := st.Save(Settings{
		Language:                "en-US",
		StartWithWindows:        true,
		StartMinimized:          true,
		RunInBackground:         true,
		NotifyOnComplete:        false,
		ExtensionEnabled:        true,
		RouteExtensionToDesktop: true,
		DisabledSites:           []string{" Instagram.com ", "instagram.com", ""},
		OverlayEnabled:          true,
		OverlayVideo:            true,
		OverlayAudio:            false,
		OverlayImages:           true,
		DownloadDir:             customDir,
		OrganizeByType:          true,
		MaxConcurrentDownloads:  99,
		ConnectionsPerDownload:  99,
		BandwidthLimitKBps:      -5,
		UpdatedAt:               123456,
	})
	if err != nil {
		t.Fatalf("Save failed: %v", err)
	}
	if saved.Language != "en" || len(saved.DisabledSites) != 1 || saved.DisabledSites[0] != "instagram.com" {
		t.Fatalf("unexpected normalized settings: %+v", saved)
	}
	if saved.MaxConcurrentDownloads != 6 || saved.ConnectionsPerDownload != 16 || saved.BandwidthLimitKBps != 0 {
		t.Fatalf("unexpected clamped values: %+v", saved)
	}

	reloaded := NewStore(path).Get()
	if reloaded.Language != "en" || !reloaded.StartWithWindows || reloaded.OverlayAudio || reloaded.DownloadDir != customDir || reloaded.NotifyOnComplete {
		t.Fatalf("reload mismatch: %+v", reloaded)
	}
}

func TestStoreLegacyJSONKeepsNewDefaults(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(path, []byte(`{"language":"en","extensionEnabled":true}`), 0o644); err != nil {
		t.Fatal(err)
	}
	loaded := NewStore(path).Get()
	if !loaded.RunInBackground || !loaded.RouteExtensionToDesktop || !loaded.OrganizeByType || !loaded.NotifyOnComplete {
		t.Fatalf("expected new boolean defaults preserved, got: %+v", loaded)
	}
	if loaded.ConnectionsPerDownload != 8 || loaded.MaxConcurrentDownloads != 3 {
		t.Fatalf("expected numeric defaults preserved, got: %+v", loaded)
	}
}
