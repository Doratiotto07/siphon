//go:build !windows

package main

import "os/exec"

func getStartWithWindows() (bool, error)  { return false, nil }
func setStartWithWindows(_, _ bool) error { return nil }
func listWindowsDrives() []DriveInfo      { return nil }
func openPathInExplorer(_ string) error   { return nil }
func openFileInOS(_ string) error         { return nil }
func configureHiddenCmd(_ *exec.Cmd)      {}
func trimProcessTreeMemory()              {}
