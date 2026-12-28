package downloader

import (
	"regexp"
	"strconv"
	"strings"
)

const (
	StageQueued      = "queued"
	StageDownloading = "downloading"
	StageMerging     = "merging"
	StageZipping     = "zipping"
	StageReady       = "ready"
	StageError       = "error"
	StageCancelled   = "cancelled"
)

var playlistItemRe = regexp.MustCompile(`(?i)Downloading item (\d+) of (\d+)`)

type ProgressUpdate struct {
	Stage      string  `json:"stage"`
	Percent    float64 `json:"percent"`
	Speed      string  `json:"speed,omitempty"`
	ETA        string  `json:"eta,omitempty"`
	ItemIndex  int     `json:"item_index,omitempty"`
	ItemTotal  int     `json:"item_total,omitempty"`
	Message    string  `json:"message,omitempty"`
}

const ProgressPrefix = "BVD_PROG:"

// ParseProgressLine parses structured yt-dlp progress template lines and merge hints.
func ParseProgressLine(line string) (ProgressUpdate, bool) {
	trimmed := strings.TrimSpace(line)
	if trimmed == "" {
		return ProgressUpdate{}, false
	}

	if strings.HasPrefix(trimmed, ProgressPrefix) {
		body := strings.TrimPrefix(trimmed, ProgressPrefix)
		parts := strings.Split(body, "|")
		if len(parts) >= 4 {
			pctStr := strings.TrimSpace(strings.TrimSuffix(parts[0], "%"))
			speed := cleanPlaceholder(parts[1])
			eta := cleanPlaceholder(parts[2])
			status := strings.ToLower(strings.TrimSpace(parts[3]))

			pct, err := strconv.ParseFloat(pctStr, 64)
			if err != nil {
				pct = 0
			}
			if pct < 0 {
				pct = 0
			}
			if pct > 100 {
				pct = 100
			}

			stage := StageDownloading
			if status == "finished" {
				stage = StageMerging
				pct = 99
			}
			return ProgressUpdate{
				Stage:   stage,
				Percent: pct,
				Speed:   speed,
				ETA:     eta,
			}, true
		}
	}

	if m := playlistItemRe.FindStringSubmatch(trimmed); len(m) == 3 {
		idx, _ := strconv.Atoi(m[1])
		total, _ := strconv.Atoi(m[2])
		return ProgressUpdate{
			Stage:     StageDownloading,
			ItemIndex: idx,
			ItemTotal: total,
		}, true
	}

	lower := strings.ToLower(trimmed)
	if strings.Contains(lower, "[merger]") || strings.Contains(lower, "merging formats into") || strings.Contains(lower, "[extractaudio]") || strings.Contains(lower, "[ffmpeg]") {
		return ProgressUpdate{
			Stage:   StageMerging,
			Percent: 99,
			Message: "Processando audio e video na melhor qualidade",
		}, true
	}

	return ProgressUpdate{}, false
}

func cleanPlaceholder(v string) string {
	s := strings.TrimSpace(v)
	if s == "" || s == "NA" || s == "N/A" || strings.EqualFold(s, "unknown") {
		return ""
	}
	return s
}
