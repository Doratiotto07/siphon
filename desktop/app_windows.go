//go:build windows

package main

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const (
	runKeyPath = `Software\Microsoft\Windows\CurrentVersion\Run`
	runValName = "Siphon"
)

func getStartWithWindows() (bool, error) {
	k, err := registry.OpenKey(registry.CURRENT_USER, runKeyPath, registry.QUERY_VALUE)
	if err == registry.ErrNotExist {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	defer k.Close()

	val, _, err := k.GetStringValue(runValName)
	if err == registry.ErrNotExist {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return val != "", nil
}

func setStartWithWindows(enable, startMinimized bool) error {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, runKeyPath, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()

	if !enable {
		err := k.DeleteValue(runValName)
		if err == registry.ErrNotExist {
			return nil
		}
		return err
	}

	exe, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := fmt.Sprintf(`"%s"`, exe)
	if startMinimized {
		cmd += " --background"
	}
	return k.SetStringValue(runValName, cmd)
}

func listWindowsDrives() []DriveInfo {
	mask, err := windows.GetLogicalDrives()
	if err != nil {
		return nil
	}
	var out []DriveInfo
	for i := 0; i < 26; i++ {
		if (mask & (1 << uint(i))) == 0 {
			continue
		}
		root := string(rune('A'+i)) + `:\`
		rootPtr, err := windows.UTF16PtrFromString(root)
		if err != nil {
			continue
		}
		dtype := windows.GetDriveType(rootPtr)
		if dtype != windows.DRIVE_FIXED && dtype != windows.DRIVE_REMOVABLE {
			continue
		}
		var freeAvail, total, totalFree uint64
		if err := windows.GetDiskFreeSpaceEx(rootPtr, &freeAvail, &total, &totalFree); err != nil || total == 0 {
			continue
		}
		if dtype == windows.DRIVE_REMOVABLE && total < (1<<30) {
			continue
		}
		volName := make([]uint16, 261)
		fsName := make([]uint16, 261)
		var serial, maxComp, flags uint32
		label := ""
		if err := windows.GetVolumeInformation(
			rootPtr, &volName[0], uint32(len(volName)),
			&serial, &maxComp, &flags, &fsName[0], uint32(len(fsName)),
		); err == nil {
			label = strings.TrimSpace(windows.UTF16ToString(volName))
		}
		out = append(out, DriveInfo{
			Root:    root,
			Label:   label,
			FreeGB:  float64(freeAvail) / (1024 * 1024 * 1024),
			TotalGB: float64(total) / (1024 * 1024 * 1024),
		})
	}
	return out
}

func openPathInExplorer(path string) error {
	return exec.Command("explorer.exe", path).Start()
}

func openFileInOS(path string) error {
	verb, err := windows.UTF16PtrFromString("open")
	if err != nil {
		return err
	}
	filePtr, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	return windows.ShellExecute(0, verb, filePtr, nil, nil, windows.SW_SHOWNORMAL)
}

func configureHiddenCmd(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: 0x08000000, // CREATE_NO_WINDOW
	}
}
