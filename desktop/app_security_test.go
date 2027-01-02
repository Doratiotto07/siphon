package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestIsUNCOrDevicePath(t *testing.T) {
	bad := []string{
		`\\evil.example\share\file`,
		`//evil.example/share`,
		`\??\C:\Windows\System32`,
		`\\?\C:\Windows\System32`,
		`\\.\PhysicalDrive0`,
		`\relative-root`,
		"C:\\safe\\foo\x00.mp4",
	}
	for _, p := range bad {
		if !isUNCOrDevicePath(p) {
			t.Errorf("expected isUNCOrDevicePath(%q) == true", p)
		}
	}
	if isUNCOrDevicePath(`C:\Users\alice\Downloads\video.mp4`) {
		t.Errorf("expected normal local path not to be flagged as UNC/device")
	}
}

func TestOpenFolderRejectsUNCAndMissingPaths(t *testing.T) {
	app := &App{}
	for _, p := range []string{
		`\\attacker.example\share`,
		`//attacker.example/share`,
		filepath.Join(t.TempDir(), "does-not-exist"),
		"relative/path",
	} {
		if err := app.OpenFolder(p); err == nil {
			t.Errorf("OpenFolder(%q) expected error, got nil", p)
		}
	}
}

func TestOpenFileInOSRejectsExecutablesAndOutsideRoot(t *testing.T) {
	dlDir := t.TempDir()
	outsideDir := t.TempDir()

	exeFile := filepath.Join(dlDir, "payload.exe")
	if err := os.WriteFile(exeFile, []byte("MZ"), 0o600); err != nil {
		t.Fatal(err)
	}
	outsideFile := filepath.Join(outsideDir, "video.mp4")
	if err := os.WriteFile(outsideFile, []byte("mp4"), 0o600); err != nil {
		t.Fatal(err)
	}

	if !isDangerousExecutableExt(exeFile) {
		t.Fatalf("expected .exe to be blocked")
	}
	if !isDangerousExecutableExt(filepath.Join(dlDir, "script.bat")) {
		t.Fatalf("expected .bat to be blocked")
	}
	if !isDangerousExecutableExt(filepath.Join(dlDir, "page.svg")) {
		t.Fatalf("expected .svg to be blocked")
	}
	if isDangerousExecutableExt(outsideFile) {
		t.Fatalf("expected .mp4 to be allowed")
	}

	if _, ok := pathWithinRoot(dlDir, outsideFile); ok {
		t.Fatalf("expected outsideFile not to be within dlDir")
	}
	if _, ok := pathWithinRoot(dlDir, exeFile); !ok {
		t.Fatalf("expected exeFile to be within dlDir")
	}

	app := &App{}
	for _, p := range []string{
		"",
		"   ",
		`\\attacker.example\share\a.mp4`,
		exeFile,
		outsideFile,
	} {
		if err := app.OpenFileInOS(p); err == nil {
			t.Errorf("OpenFileInOS(%q) expected error, got nil", p)
		}
	}
}
