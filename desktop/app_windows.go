//go:build windows

package main

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

var procK32EmptyWorkingSet = kernel32.NewProc("K32EmptyWorkingSet")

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

// trimProcessTreeMemory asks Windows to trim inactive pages from Siphon.exe and its
// descendant msedgewebview2.exe processes when the window is hidden to the system tray.
func trimProcessTreeMemory() {
	if procK32EmptyWorkingSet.Find() != nil {
		return
	}
	if hSelf, err := windows.GetCurrentProcess(); err == nil {
		_, _, _ = procK32EmptyWorkingSet.Call(uintptr(hSelf))
	}

	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return
	}
	defer func() { _ = windows.CloseHandle(snap) }()

	type procNode struct {
		pid  uint32
		ppid uint32
		name string
	}
	var all []procNode
	var entry windows.ProcessEntry32
	// nosemgrep: go.lang.security.audit.unsafe.use-of-unsafe-block -- Win32 ProcessEntry32 requires struct size
	entry.Size = uint32(unsafe.Sizeof(entry))
	if err := windows.Process32First(snap, &entry); err != nil {
		return
	}
	for {
		all = append(all, procNode{
			pid:  entry.ProcessID,
			ppid: entry.ParentProcessID,
			name: strings.ToLower(windows.UTF16ToString(entry.ExeFile[:])),
		})
		if err := windows.Process32Next(snap, &entry); err != nil {
			break
		}
	}

	byParent := make(map[uint32][]procNode, len(all))
	for _, n := range all {
		byParent[n.ppid] = append(byParent[n.ppid], n)
	}

	rootPID := uint32(os.Getpid())
	queue := append([]procNode{}, byParent[rootPID]...)
	const access = windows.PROCESS_SET_QUOTA | windows.PROCESS_QUERY_LIMITED_INFORMATION
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		queue = append(queue, byParent[cur.pid]...)
		if cur.name != "msedgewebview2.exe" {
			continue
		}
		h, openErr := windows.OpenProcess(access, false, cur.pid)
		if openErr != nil {
			continue
		}
		_, _, _ = procK32EmptyWorkingSet.Call(uintptr(h))
		_ = windows.CloseHandle(h)
	}
}
