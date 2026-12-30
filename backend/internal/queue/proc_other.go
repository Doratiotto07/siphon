//go:build !windows

package queue

import "os/exec"

func configureHiddenCmd(_ *exec.Cmd) {}
