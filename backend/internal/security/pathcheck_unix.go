//go:build !windows

package security

import (
	"fmt"
	"os"
	"syscall"
)

func verifyPrivateDirPlatform(dir string, info os.FileInfo) error {
	st, ok := info.Sys().(*syscall.Stat_t)
	if ok && int(st.Uid) != os.Geteuid() {
		return fmt.Errorf("%w: %s owned by uid %d", ErrInsecureDir, dir, st.Uid)
	}
	if info.Mode().Perm()&0o022 != 0 {
		return fmt.Errorf("%w: %s has mode %04o", ErrInsecureDir, dir, info.Mode().Perm())
	}
	return nil
}

func tightenPrivateDirPlatform(dir string, info os.FileInfo) error {
	st, ok := info.Sys().(*syscall.Stat_t)
	if ok && int(st.Uid) != os.Geteuid() {
		return fmt.Errorf("%w: %s owned by uid %d", ErrInsecureDir, dir, st.Uid)
	}
	if info.Mode().Perm()&0o077 != 0 {
		if err := os.Chmod(dir, 0o700); err != nil {
			return fmt.Errorf("%w: failed to chmod %s: %v", ErrInsecureDir, dir, err)
		}
	}
	return nil
}

func verifyFileOwnerPlatform(filePath string, info os.FileInfo) error {
	st, ok := info.Sys().(*syscall.Stat_t)
	if ok && int(st.Uid) != os.Geteuid() {
		return fmt.Errorf("%w: %s owned by uid %d", ErrInsecureDir, filePath, st.Uid)
	}
	if info.Mode().Perm()&0o022 != 0 {
		return fmt.Errorf("%w: %s has mode %04o", ErrInsecureDir, filePath, info.Mode().Perm())
	}
	return nil
}
