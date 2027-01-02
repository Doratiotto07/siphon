package main

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

var blockedOpenExtensions = map[string]bool{
	".exe": true, ".msi": true, ".msp": true, ".msu": true,
	".bat": true, ".cmd": true, ".com": true, ".pif": true, ".scr": true,
	".ps1": true, ".psm1": true, ".psd1": true,
	".vbs": true, ".vbe": true, ".js": true, ".jse": true,
	".wsf": true, ".wsh": true, ".hta": true,
	".lnk": true, ".url": true, ".reg": true,
	".dll": true, ".ocx": true, ".cpl": true, ".jar": true, ".msc": true, ".inf": true,
	".sh": true, ".bash": true, ".zsh": true, ".csh": true,
	".app": true, ".command": true, ".dmg": true, ".pkg": true,
	".html": true, ".htm": true, ".xhtml": true, ".svg": true, ".mhtml": true, ".mht": true, ".chm": true,
	".iso": true, ".img": true, ".vhd": true, ".vhdx": true,
	".ade": true, ".adp": true, ".appx": true, ".msix": true,
	".py": true, ".pyw": true, ".rb": true, ".pl": true,
}

func isUNCOrDevicePath(raw string) bool {
	p := strings.TrimSpace(raw)
	if p == "" {
		return false
	}
	if strings.ContainsRune(p, 0) {
		return true
	}
	if strings.HasPrefix(p, `\\`) || strings.HasPrefix(p, `//`) ||
		strings.HasPrefix(p, `\??\`) || strings.HasPrefix(p, `/??/`) {
		return true
	}
	// Leading single backslash without drive letter on Windows can resolve against current drive root or device namespace.
	if strings.HasPrefix(p, `\`) && !strings.HasPrefix(p, `\\`) {
		return true
	}
	return false
}

func isSymlinkPath(path string) bool {
	fi, err := os.Lstat(path)
	if err != nil {
		return false
	}
	return fi.Mode()&os.ModeSymlink != 0
}

func isDangerousExecutableExt(path string) bool {
	ext := strings.ToLower(strings.TrimSpace(filepath.Ext(path)))
	if ext == "" {
		return true
	}
	return blockedOpenExtensions[ext]
}

func ensurePrivateDir(dir string) error {
	clean := filepath.Clean(strings.TrimSpace(dir))
	if clean == "" || clean == "." || isUNCOrDevicePath(clean) {
		return errors.New("invalid directory path")
	}
	if fi, err := os.Lstat(clean); err == nil {
		if fi.Mode()&os.ModeSymlink != 0 {
			return errors.New("refusing symlink directory")
		}
		if !fi.IsDir() {
			return errors.New("path exists and is not a directory")
		}
		return nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := os.MkdirAll(clean, 0o700); err != nil {
		return err
	}
	fi, err := os.Lstat(clean)
	if err != nil {
		return err
	}
	if fi.Mode()&os.ModeSymlink != 0 || !fi.IsDir() {
		return errors.New("directory failed safety check")
	}
	return nil
}

func writeFileAtomicPrivate(path string, data []byte) error {
	clean := filepath.Clean(strings.TrimSpace(path))
	if clean == "" || clean == "." || isUNCOrDevicePath(clean) {
		return errors.New("invalid file path")
	}
	dir := filepath.Dir(clean)
	if err := ensurePrivateDir(dir); err != nil {
		return err
	}
	if isSymlinkPath(clean) {
		return errors.New("refusing to overwrite symlink")
	}
	tmp, err := os.CreateTemp(dir, ".siphon-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
	}
	_ = tmp.Chmod(0o600)
	if _, err := tmp.Write(data); err != nil {
		cleanup()
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	if err := os.Rename(tmpPath, clean); err != nil {
		_ = os.Remove(clean)
		if err2 := os.Rename(tmpPath, clean); err2 != nil {
			_ = os.Remove(tmpPath)
			return err2
		}
	}
	return nil
}

func resolveExistingPath(p string) (string, error) {
	abs, err := filepath.Abs(filepath.Clean(strings.TrimSpace(p)))
	if err != nil {
		return "", err
	}
	if isUNCOrDevicePath(abs) {
		return "", errors.New("UNC or device paths are not allowed")
	}
	real, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return "", err
	}
	if isUNCOrDevicePath(real) {
		return "", errors.New("resolved path is UNC or device path")
	}
	return filepath.Clean(real), nil
}

func pathWithinRoot(rootDir, targetPath string) (string, bool) {
	if strings.TrimSpace(rootDir) == "" || strings.TrimSpace(targetPath) == "" {
		return "", false
	}
	rootReal, err := resolveExistingPath(rootDir)
	if err != nil {
		return "", false
	}
	targetReal, err := resolveExistingPath(targetPath)
	if err != nil {
		return "", false
	}
	rel, err := filepath.Rel(rootReal, targetReal)
	if err != nil {
		return "", false
	}
	rel = filepath.Clean(rel)
	if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return "", false
	}
	return targetReal, true
}

func verifyFileSHA256(path, expectedHex string) error {
	expected := strings.ToLower(strings.TrimSpace(expectedHex))
	if len(expected) != 64 {
		return errors.New("invalid expected SHA-256 digest")
	}
	fi, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if fi.Mode()&os.ModeSymlink != 0 || !fi.Mode().IsRegular() {
		return errors.New("installer path is not a regular file")
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()

	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return err
	}
	actual := strings.ToLower(hex.EncodeToString(h.Sum(nil)))
	if actual != expected {
		return fmt.Errorf("SHA-256 mismatch on disk verification (expected %s..., got %s...)", expected[:12], actual[:12])
	}
	return nil
}
