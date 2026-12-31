//go:build windows

package main

import (
	"os"
	"path/filepath"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const (
	wmSettingChange = 0x001A
	hwndBroadcast   = 0xFFFF
	smtoAbortIfHung = 0x0002
)

var (
	user32Env              = windows.NewLazySystemDLL("user32.dll")
	procSendMessageTimeout = user32Env.NewProc("SendMessageTimeoutW")
)

// ensureDirInUserPath safely appends dir to the Windows current user's PATH (HKCU\Environment\Path)
// without requiring admin privileges, without truncating long PATHs (unlike setx), and without
// overriding existing developer installations. Also updates the current process PATH immediately.
func ensureDirInUserPath(dir string) error {
	clean := filepath.Clean(strings.TrimSpace(dir))
	if clean == "" || clean == "." {
		return nil
	}

	// Update current process PATH immediately so child processes (yt-dlp/ffmpeg/node) work right away.
	curProc := os.Getenv("PATH")
	if !pathListContainsWin(curProc, clean) {
		if curProc == "" {
			_ = os.Setenv("PATH", clean)
		} else {
			_ = os.Setenv("PATH", curProc+";"+clean)
		}
	}

	k, _, err := registry.CreateKey(registry.CURRENT_USER, `Environment`, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()

	existing, valType, err := k.GetStringValue("Path")
	if err != nil && err != registry.ErrNotExist {
		return err
	}
	if pathListContainsWin(existing, clean) {
		return nil
	}

	trimmed := strings.TrimRight(existing, ";")
	updated := clean
	if trimmed != "" {
		updated = trimmed + ";" + clean
	}

	if valType == registry.EXPAND_SZ || strings.Contains(updated, "%") {
		if err := k.SetExpandStringValue("Path", updated); err != nil {
			return err
		}
	} else {
		if err := k.SetStringValue("Path", updated); err != nil {
			return err
		}
	}

	broadcastEnvChange()
	return nil
}

func pathListContainsWin(pathList, target string) bool {
	cleanTarget := strings.TrimRight(filepath.Clean(strings.TrimSpace(target)), `\`)
	for _, entry := range strings.Split(pathList, ";") {
		trimmed := strings.TrimSpace(entry)
		if trimmed == "" {
			continue
		}
		cleanEntry := strings.TrimRight(filepath.Clean(trimmed), `\`)
		if strings.EqualFold(cleanEntry, cleanTarget) {
			return true
		}
	}
	return false
}

func broadcastEnvChange() {
	if procSendMessageTimeout.Find() != nil {
		return
	}
	envPtr, err := windows.UTF16PtrFromString("Environment")
	if err != nil {
		return
	}
	var result uintptr
	// nosemgrep: go.lang.security.audit.unsafe.use-of-unsafe-block -- Win32 SendMessageTimeoutW requires pointers to UTF-16 "Environment" and output uintptr
	_, _, _ = procSendMessageTimeout.Call(uintptr(hwndBroadcast), uintptr(wmSettingChange), 0, uintptr(unsafe.Pointer(envPtr)), uintptr(smtoAbortIfHung), uintptr(2000), uintptr(unsafe.Pointer(&result)))
}
