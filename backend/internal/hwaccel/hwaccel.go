package hwaccel

import (
	"context"
	"os/exec"
	"strings"
	"sync"
	"time"
)

const (
	PrefAuto  = "auto"
	PrefNVENC = "nvenc"
	PrefQSV   = "qsv"
	PrefAMF   = "amf"
	PrefCPU   = "cpu"
)

type EncoderStatus struct {
	ID          string `json:"id"`
	Label       string `json:"label"`
	FFmpegCodec string `json:"ffmpegCodec"`
	Available   bool   `json:"available"`
	Detail      string `json:"detail,omitempty"`
}

type Capabilities struct {
	Recommended string          `json:"recommended"` // nvenc | qsv | amf | cpu
	Encoders    []EncoderStatus `json:"encoders"`
	CheckedAtMs int64           `json:"checkedAtMs"`
}

var (
	cacheMu     sync.Mutex
	cachedCaps  Capabilities
	cachedBin   string
	cachedReady bool
)

func NormalizePref(pref string) string {
	switch strings.ToLower(strings.TrimSpace(pref)) {
	case PrefNVENC, "nvidia", "h264_nvenc":
		return PrefNVENC
	case PrefQSV, "intel", "h264_qsv":
		return PrefQSV
	case PrefAMF, "amd", "h264_amf":
		return PrefAMF
	case PrefCPU, "software", "libx264", "x264":
		return PrefCPU
	default:
		return PrefAuto
	}
}

// Detect probes which H.264 encoders actually succeed with a 1-frame dry-run on this host.
// Results are cached per ffmpeg binary path unless force is true.
func Detect(ffmpegBin string, force bool) Capabilities {
	bin := strings.TrimSpace(ffmpegBin)
	if bin == "" {
		bin = "ffmpeg"
	}
	cacheMu.Lock()
	if !force && cachedReady && cachedBin == bin {
		cp := cloneCaps(cachedCaps)
		cacheMu.Unlock()
		return cp
	}
	cacheMu.Unlock()

	defs := []struct {
		id    string
		label string
		codec string
	}{
		{PrefNVENC, "NVIDIA (NVENC)", "h264_nvenc"},
		{PrefQSV, "Intel (QuickSync)", "h264_qsv"},
		{PrefAMF, "AMD (AMF)", "h264_amf"},
		{PrefCPU, "CPU (Intel / AMD - libx264)", "libx264"},
	}

	statuses := make([]EncoderStatus, 0, len(defs))
	recommended := PrefCPU
	foundHW := false

	for _, d := range defs {
		ok, detail := probeEncoder(bin, d.codec)
		statuses = append(statuses, EncoderStatus{
			ID:          d.id,
			Label:       d.label,
			FFmpegCodec: d.codec,
			Available:   ok,
			Detail:      detail,
		})
		if ok && !foundHW && d.id != PrefCPU {
			recommended = d.id
			foundHW = true
		}
	}

	caps := Capabilities{
		Recommended: recommended,
		Encoders:    statuses,
		CheckedAtMs: time.Now().UnixMilli(),
	}

	cacheMu.Lock()
	cachedBin = bin
	cachedCaps = cloneCaps(caps)
	cachedReady = true
	cacheMu.Unlock()
	return caps
}

// VideoCodecArgs returns ffmpeg video encoding args for the preferred encoder,
// falling back automatically to CPU libx264 when the requested GPU encoder is unavailable.
func VideoCodecArgs(ffmpegBin, preferred string) (resolvedID string, args []string) {
	caps := Detect(ffmpegBin, false)
	pref := NormalizePref(preferred)

	isAvail := func(id string) bool {
		for _, e := range caps.Encoders {
			if e.ID == id {
				return e.Available
			}
		}
		return false
	}

	target := pref
	if target == PrefAuto {
		target = caps.Recommended
	}
	if !isAvail(target) {
		target = PrefCPU
	}

	switch target {
	case PrefNVENC:
		return PrefNVENC, []string{"-c:v", "h264_nvenc", "-preset", "p4", "-cq", "23", "-pix_fmt", "yuv420p"}
	case PrefQSV:
		return PrefQSV, []string{"-c:v", "h264_qsv", "-preset", "medium", "-global_quality", "23", "-pix_fmt", "yuv420p"}
	case PrefAMF:
		return PrefAMF, []string{"-c:v", "h264_amf", "-quality", "balanced", "-rc", "cqp", "-qp_i", "22", "-qp_p", "22", "-pix_fmt", "yuv420p"}
	default:
		return PrefCPU, []string{"-c:v", "libx264", "-preset", "fast", "-crf", "22", "-pix_fmt", "yuv420p"}
	}
}

func probeEncoder(ffmpegBin, codec string) (bool, string) {
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	cmd := exec.CommandContext(
		ctx,
		ffmpegBin,
		"-hide_banner",
		"-loglevel", "error",
		"-f", "lavfi",
		"-i", "color=c=black:s=256x256:d=0.1",
		"-frames:v", "1",
		"-c:v", codec,
		"-f", "null",
		"-",
	)
	configureHiddenCmd(cmd)
	out, err := cmd.CombinedOutput()
	if err == nil {
		return true, ""
	}
	msg := strings.TrimSpace(string(out))
	if msg != "" {
		first := strings.Split(msg, "\n")[0]
		return false, strings.TrimSpace(first)
	}
	return false, err.Error()
}

func cloneCaps(c Capabilities) Capabilities {
	cp := c
	cp.Encoders = append([]EncoderStatus{}, c.Encoders...)
	return cp
}
