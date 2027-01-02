//go:build windows

package security

import (
	"fmt"
	"os"
	"syscall"
)

const fileAttributeReparsePoint = 0x0400

func isReparsePoint(info os.FileInfo) bool {
	if info.Mode()&os.ModeSymlink != 0 {
		return true
	}
	if data, ok := info.Sys().(*syscall.Win32FileAttributeData); ok && data != nil {
		return data.FileAttributes&fileAttributeReparsePoint != 0
	}
	return false
}

func verifyPrivateDirPlatform(dir string, info os.FileInfo) error {
	if isReparsePoint(info) {
		return fmt.Errorf("%w: %s", ErrSymlinkPath, dir)
	}
	return nil
}

func tightenPrivateDirPlatform(dir string, info os.FileInfo) error {
	if isReparsePoint(info) {
		return fmt.Errorf("%w: %s", ErrSymlinkPath, dir)
	}
	return nil
}

func verifyFileOwnerPlatform(filePath string, info os.FileInfo) error {
	if isReparsePoint(info) {
		return fmt.Errorf("%w: %s", ErrSymlinkPath, filePath)
	}
	return nil
}
