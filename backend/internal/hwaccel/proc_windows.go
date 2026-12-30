//go:build windows

package hwaccel

import (
	"os/exec"

	"github.com/vibexagencyoficial-bit/brave-video-downloader/internal/procutil"
)

func configureHiddenCmd(cmd *exec.Cmd) {
	procutil.HideWindow(cmd)
}
