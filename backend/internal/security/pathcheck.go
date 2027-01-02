package security

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

var (
	ErrUnsafePath     = errors.New("unsafe or disallowed filesystem path")
	ErrSymlinkPath    = errors.New("symlink or reparse point is not allowed")
	ErrInsecureDir    = errors.New("directory permissions or ownership are not private")
	ErrOutsideRootDir = errors.New("path escapes allowed root directory")
)

// IsUNCOrDevicePath reports whether raw is a Windows UNC share, network path,
// or NT/Win32 device namespace path (e.g. \\server\share, //server/share, \\.\, \\?\, \??\).
func IsUNCOrDevicePath(raw string) bool {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return false
	}
	if strings.HasPrefix(trimmed, `\\`) ||
		strings.HasPrefix(trimmed, `//`) ||
		strings.HasPrefix(trimmed, `\??\`) ||
		strings.HasPrefix(trimmed, `\/`) ||
		strings.HasPrefix(trimmed, `/\`) {
		return true
	}
	return false
}

// VerifyPrivateDir checks that dir already exists as a real directory (not a symlink/reparse point)
// and, on POSIX hosts, is owned by the current effective user and not group/world-writable.
func VerifyPrivateDir(dir string) error {
	clean := filepath.Clean(strings.TrimSpace(dir))
	if clean == "" || clean == "." || IsUNCOrDevicePath(clean) {
		return ErrUnsafePath
	}
	info, err := os.Lstat(clean)
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("%w: %s", ErrSymlinkPath, clean)
	}
	if !info.IsDir() {
		return fmt.Errorf("%w: not a directory", ErrUnsafePath)
	}
	return verifyPrivateDirPlatform(clean, info)
}

// EnsurePrivateDir creates dir with mode 0700 and verifies ownership, permissions,
// and non-symlink status.
func EnsurePrivateDir(dir string) error {
	clean := filepath.Clean(strings.TrimSpace(dir))
	if clean == "" || clean == "." || IsUNCOrDevicePath(clean) {
		return ErrUnsafePath
	}
	if info, err := os.Lstat(clean); err == nil {
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("%w: %s", ErrSymlinkPath, clean)
		}
		if !info.IsDir() {
			return fmt.Errorf("%w: not a directory", ErrUnsafePath)
		}
		return tightenPrivateDirPlatform(clean, info)
	}
	if err := os.MkdirAll(clean, 0o700); err != nil {
		return err
	}
	info, err := os.Lstat(clean)
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return fmt.Errorf("%w: %s", ErrSymlinkPath, clean)
	}
	return tightenPrivateDirPlatform(clean, info)
}

// VerifyExistingFilePrivate verifies that path (if it exists) is a regular non-symlink file
// inside a private user-owned directory.
func VerifyExistingFilePrivate(filePath string) error {
	clean := filepath.Clean(strings.TrimSpace(filePath))
	if clean == "" || clean == "." || IsUNCOrDevicePath(clean) {
		return ErrUnsafePath
	}
	if err := VerifyPrivateDir(filepath.Dir(clean)); err != nil {
		return err
	}
	info, err := os.Lstat(clean)
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
		return fmt.Errorf("%w: %s", ErrSymlinkPath, clean)
	}
	return verifyFileOwnerPlatform(clean, info)
}

// WriteFileAtomicPrivate writes data to targetPath using a unique O_EXCL temp file (0600)
// in a verified private 0700 parent directory and atomically renames it into place.
func WriteFileAtomicPrivate(targetPath string, data []byte) error {
	clean := filepath.Clean(strings.TrimSpace(targetPath))
	if clean == "" || clean == "." || IsUNCOrDevicePath(clean) {
		return ErrUnsafePath
	}
	parent := filepath.Dir(clean)
	if err := EnsurePrivateDir(parent); err != nil {
		return err
	}
	if info, err := os.Lstat(clean); err == nil {
		if info.Mode()&os.ModeSymlink != 0 || info.IsDir() {
			return fmt.Errorf("%w: %s", ErrSymlinkPath, clean)
		}
	}

	tmpFile, err := os.CreateTemp(parent, ".siphon-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmpFile.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	if err := tmpFile.Chmod(0o600); err != nil {
		_ = tmpFile.Close()
		return err
	}
	if _, err := tmpFile.Write(data); err != nil {
		_ = tmpFile.Close()
		return err
	}
	if err := tmpFile.Sync(); err != nil {
		_ = tmpFile.Close()
		return err
	}
	if err := tmpFile.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, clean); err != nil {
		return err
	}
	cleanup = false
	return nil
}

func resolveDeepest(p string) string {
	cur := filepath.Clean(p)
	var tail []string
	for {
		if resolved, err := filepath.EvalSymlinks(cur); err == nil {
			for i := len(tail) - 1; i >= 0; i-- {
				resolved = filepath.Join(resolved, tail[i])
			}
			return filepath.Clean(resolved)
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return filepath.Clean(p)
		}
		tail = append(tail, filepath.Base(cur))
		cur = parent
	}
}

// PathWithinRoot checks that target resolves cleanly inside root (or equals root)
// without escaping via "..", symlinks, or UNC/device paths.
func PathWithinRoot(root, target string) (string, error) {
	cleanRoot := filepath.Clean(strings.TrimSpace(root))
	cleanTarget := filepath.Clean(strings.TrimSpace(target))
	if cleanRoot == "" || cleanRoot == "." || cleanTarget == "" || cleanTarget == "." {
		return "", ErrUnsafePath
	}
	if IsUNCOrDevicePath(cleanRoot) || IsUNCOrDevicePath(cleanTarget) {
		return "", ErrUnsafePath
	}

	evalRoot := resolveDeepest(cleanRoot)
	evalTarget := resolveDeepest(cleanTarget)
	if IsUNCOrDevicePath(evalRoot) || IsUNCOrDevicePath(evalTarget) {
		return "", ErrUnsafePath
	}

	rel, err := filepath.Rel(evalRoot, evalTarget)
	if err != nil {
		return "", ErrOutsideRootDir
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return "", ErrOutsideRootDir
	}
	return evalTarget, nil
}
