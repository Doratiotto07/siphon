package detector

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"strconv"
	"strings"

	"github.com/vibexagencyoficial-bit/brave-video-downloader/internal/procutil"
)

type ProbeInfo struct {
	Width       int
	Height      int
	FPS         float64
	DurationSec float64
	HasVideo    bool
	HasAudio    bool
}

type ffprobeOutput struct {
	Format struct {
		Duration string `json:"duration"`
	} `json:"format"`
	Streams []struct {
		CodecType    string `json:"codec_type"`
		Width        int    `json:"width"`
		Height       int    `json:"height"`
		AvgFrameRate string `json:"avg_frame_rate"`
		Duration     string `json:"duration"`
	} `json:"streams"`
}

func ProbeMedia(ctx context.Context, ffprobeBin, mediaURL, referer, userAgent string) (ProbeInfo, error) {
	if ffprobeBin == "" {
		return ProbeInfo{}, fmt.Errorf("ffprobe unavailable")
	}
	args := []string{
		"-v", "quiet",
		"-protocol_whitelist", "http,https,tls,tcp,crypto",
		"-print_format", "json",
		"-show_format",
		"-show_streams",
	}
	if headers := buildFFmpegHeaders(referer, userAgent); headers != "" {
		args = append(args, "-headers", headers)
	}
	args = append(args, mediaURL)

	cmd := exec.CommandContext(ctx, ffprobeBin, args...)
	procutil.HideWindow(cmd)
	var stdout bytes.Buffer
	cmd.Stdout = &stdout
	if err := cmd.Run(); err != nil {
		return ProbeInfo{}, err
	}

	var parsed ffprobeOutput
	if err := json.Unmarshal(stdout.Bytes(), &parsed); err != nil {
		return ProbeInfo{}, err
	}

	var info ProbeInfo
	if d, err := strconv.ParseFloat(parsed.Format.Duration, 64); err == nil {
		info.DurationSec = d
	}
	for _, st := range parsed.Streams {
		if st.CodecType == "audio" {
			info.HasAudio = true
			if info.DurationSec == 0 {
				if d, err := strconv.ParseFloat(st.Duration, 64); err == nil {
					info.DurationSec = d
				}
			}
			continue
		}
		if st.CodecType != "video" {
			continue
		}
		info.HasVideo = true
		if st.Height > info.Height {
			info.Width = st.Width
			info.Height = st.Height
			info.FPS = parseFrameRate(st.AvgFrameRate)
		}
		if info.DurationSec == 0 {
			if d, err := strconv.ParseFloat(st.Duration, 64); err == nil {
				info.DurationSec = d
			}
		}
	}
	return info, nil
}

func ExtractFrameThumb(ctx context.Context, ffmpegBin, mediaURL, referer, userAgent, outPath string) error {
	args := []string{"-y", "-loglevel", "error", "-protocol_whitelist", "http,https,tls,tcp,crypto"}
	if headers := buildFFmpegHeaders(referer, userAgent); headers != "" {
		args = append(args, "-headers", headers)
	}
	args = append(args,
		"-ss", "1",
		"-i", mediaURL,
		"-frames:v", "1",
		"-vf", "scale='min(640,iw)':-2",
		"-q:v", "3",
		outPath,
	)
	cmd := exec.CommandContext(ctx, ffmpegBin, args...)
	procutil.HideWindow(cmd)
	return cmd.Run()
}

func buildFFmpegHeaders(referer, userAgent string) string {
	var b strings.Builder
	if referer != "" {
		b.WriteString("Referer: ")
		b.WriteString(referer)
		b.WriteString("\r\n")
	}
	if userAgent != "" {
		b.WriteString("User-Agent: ")
		b.WriteString(userAgent)
		b.WriteString("\r\n")
	}
	return b.String()
}

func parseFrameRate(raw string) float64 {
	parts := strings.Split(raw, "/")
	if len(parts) != 2 {
		return 0
	}
	num, err1 := strconv.ParseFloat(parts[0], 64)
	den, err2 := strconv.ParseFloat(parts[1], 64)
	if err1 != nil || err2 != nil || den == 0 {
		return 0
	}
	return num / den
}
