//go:build !windows

package main

func listDrives() []DriveInfo { return nil }

func volumeFreeBytes(_ string) uint64 { return 0 }

func getExistingInstallDir() string { return "" }

func setStartWithWindows(_ string, _ bool) error { return nil }

func registerUninstall(_, _, _, _ string, _ int64) error { return nil }

func createShortcut(_, _, _, _ string) error { return nil }

func desktopFolder() string { return "" }

func startMenuFolder() string { return "" }

func openPathInExplorer(_ string) error { return nil }

func launchExe(_ string) error { return nil }

func stopRunningApp() {}
