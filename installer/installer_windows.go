//go:build windows

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const (
	runKeyPath       = `Software\Microsoft\Windows\CurrentVersion\Run`
	uninstallKeyPath = `Software\Microsoft\Windows\CurrentVersion\Uninstall\Siphon`
	runValName       = "Siphon"
)

func listDrives() []DriveInfo {
	mask, err := windows.GetLogicalDrives()
	if err != nil {
		return nil
	}
	sysDrive := strings.ToUpper(os.Getenv("SystemDrive"))
	if sysDrive == "" {
		sysDrive = "C:"
	}

	var drives []DriveInfo
	for i := 0; i < 26; i++ {
		if (mask & (1 << uint(i))) == 0 {
			continue
		}
		letter := string(rune('A' + i))
		root := letter + `:\`
		rootPtr, err := windows.UTF16PtrFromString(root)
		if err != nil {
			continue
		}
		dtype := windows.GetDriveType(rootPtr)
		// Include fixed internal drives (HDD/SSD/NVMe) and removable drives with meaningful size.
		if dtype != windows.DRIVE_FIXED && dtype != windows.DRIVE_REMOVABLE {
			continue
		}

		var freeBytesAvail, totalBytes, totalFree uint64
		if err := windows.GetDiskFreeSpaceEx(rootPtr, &freeBytesAvail, &totalBytes, &totalFree); err != nil || totalBytes == 0 {
			continue
		}
		if dtype == windows.DRIVE_REMOVABLE && totalBytes < (1<<30) {
			continue
		}

		label := readVolumeLabel(rootPtr)
		drives = append(drives, DriveInfo{
			Root:      root,
			Label:     label,
			FreeGB:    float64(freeBytesAvail) / (1024 * 1024 * 1024),
			TotalGB:   float64(totalBytes) / (1024 * 1024 * 1024),
			IsDefault: strings.EqualFold(letter+":", sysDrive),
		})
	}
	return drives
}

func readVolumeLabel(rootPtr *uint16) string {
	volName := make([]uint16, 261)
	fsName := make([]uint16, 261)
	var serial, maxComp, flags uint32
	err := windows.GetVolumeInformation(
		rootPtr,
		&volName[0], uint32(len(volName)),
		&serial, &maxComp, &flags,
		&fsName[0], uint32(len(fsName)),
	)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(windows.UTF16ToString(volName))
}

func volumeFreeBytes(path string) uint64 {
	vol := filepath.VolumeName(path)
	if vol == "" {
		return 0
	}
	rootPtr, err := windows.UTF16PtrFromString(vol + `\`)
	if err != nil {
		return 0
	}
	var freeBytesAvail, totalBytes, totalFree uint64
	if err := windows.GetDiskFreeSpaceEx(rootPtr, &freeBytesAvail, &totalBytes, &totalFree); err != nil {
		return 0
	}
	return freeBytesAvail
}

func getExistingInstallDir() string {
	k, err := registry.OpenKey(registry.CURRENT_USER, uninstallKeyPath, registry.QUERY_VALUE)
	if err != nil {
		return ""
	}
	defer k.Close()

	val, _, err := k.GetStringValue("InstallLocation")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(val)
}

func setStartWithWindows(exePath string, enable bool) error {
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
	return k.SetStringValue(runValName, fmt.Sprintf(`"%s" --background`, exePath))
}

func registerUninstall(installDir, exePath, uninstallPath, version string, sizeKB int64) error {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, uninstallKeyPath, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()

	_ = k.SetStringValue("DisplayName", "Siphon")
	_ = k.SetStringValue("DisplayVersion", version)
	_ = k.SetStringValue("Publisher", "Doratiotto07")
	_ = k.SetStringValue("InstallLocation", installDir)
	_ = k.SetStringValue("DisplayIcon", exePath+",0")
	_ = k.SetStringValue("UninstallString", fmt.Sprintf(`"%s"`, uninstallPath))
	_ = k.SetStringValue("URLInfoAbout", "https://github.com/Doratiotto07/siphon")
	_ = k.SetDWordValue("NoModify", 1)
	_ = k.SetDWordValue("NoRepair", 1)
	if sizeKB > 0 {
		_ = k.SetDWordValue("EstimatedSize", uint32(sizeKB))
	}
	return nil
}

func createShortcut(lnkPath, targetPath, workDir, desc string) error {
	// Pass all paths through environment variables to avoid shell/PowerShell quoting injection.
	ps := `$ws = New-Object -ComObject WScript.Shell; ` +
		`$sc = $ws.CreateShortcut($env:SIPHON_LNK); ` +
		`$sc.TargetPath = $env:SIPHON_TGT; ` +
		`$sc.WorkingDirectory = $env:SIPHON_DIR; ` +
		`$sc.Description = $env:SIPHON_DESC; ` +
		`$sc.IconLocation = "$env:SIPHON_TGT,0"; ` +
		`$sc.Save()`
	cmd := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-Command", ps)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	cmd.Env = append(os.Environ(),
		"SIPHON_LNK="+lnkPath,
		"SIPHON_TGT="+targetPath,
		"SIPHON_DIR="+workDir,
		"SIPHON_DESC="+desc,
	)
	return cmd.Run()
}

func desktopFolder() string {
	dir, err := knownFolderPath(windows.FOLDERID_Desktop)
	if err == nil && dir != "" {
		return dir
	}
	if home, err := os.UserHomeDir(); err == nil {
		return filepath.Join(home, "Desktop")
	}
	return ""
}

func startMenuFolder() string {
	dir, err := knownFolderPath(windows.FOLDERID_Programs)
	if err == nil && dir != "" {
		return filepath.Join(dir, "Siphon")
	}
	if appData := os.Getenv("APPDATA"); appData != "" {
		return filepath.Join(appData, "Microsoft", "Windows", "Start Menu", "Programs", "Siphon")
	}
	return ""
}

func knownFolderPath(folderID *windows.KNOWNFOLDERID) (string, error) {
	path, err := windows.KnownFolderPath(folderID, 0)
	if err != nil {
		return "", err
	}
	return path, nil
}

func openPathInExplorer(path string) error {
	return exec.Command("explorer.exe", path).Start()
}

func launchExe(exePath string) error {
	cmd := exec.Command(exePath)
	cmd.Dir = filepath.Dir(exePath)
	return cmd.Start()
}

func stopRunningApp() {
	cmd := exec.Command("taskkill.exe", "/F", "/IM", "Siphon.exe")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	_ = cmd.Run()
}

// Keep unused import check satisfied on older analyzers.
var _ = unsafe.Sizeof(0)
