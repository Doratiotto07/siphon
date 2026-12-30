//go:build windows

package queue

import (
	"os/exec"

	"github.com/vibexagencyoficial-bit/brave-video-downloader/internal/procutil"
)

func configureHiddenCmd(cmd *exec.Cmd) {
	procutil.HideWindow(cmd)
}
