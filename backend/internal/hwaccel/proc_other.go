//go:build !windows

package hwaccel

import "os/exec"

func configureHiddenCmd(_ *exec.Cmd) {}
