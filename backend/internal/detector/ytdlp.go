package detector

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"sort"
	"strings"

	"github.com/vibexagencyoficial-bit/brave-video-downloader/internal/procutil"
)

type ytdlpPayload struct {
	ID         string         `json:"id"`
	Title      string         `json:"title"`
	WebpageURL string         `json:"webpage_url"`
	URL        string         `json:"url"`
	Duration   float64        `json:"duration"`
	Ext        string         `json:"ext"`
	Thumbnail  string         `json:"thumbnail"`
	Thumbnails []ytdlpThumb   `json:"thumbnails"`
	Formats    []ytdlpFormat  `json:"formats"`
	Entries    []ytdlpPayload `json:"entries"`
	Type       string         `json:"_type"`
}

type ytdlpThumb struct {
	URL        string `json:"url"`
	Width      int    `json:"width"`
	Height     int    `json:"height"`
	Preference int    `json:"preference"`
}

type ytdlpFormat struct {
	FormatID string  `json:"format_id"`
	VCodec   string  `json:"vcodec"`
	ACodec   string  `json:"acodec"`
	Width    int     `json:"width"`
	Height   int     `json:"height"`
	FPS      float64 `json:"fps"`
	TBR      float64 `json:"tbr"`
	Ext      string  `json:"ext"`
	HasDRM   any     `json:"has_drm"`
}

func (s *Service) inspectWithYTDLP(ctx context.Context, targetURL, referer, userAgent string, includePlaylist bool) ([]VideoItem, error) {
	items, err := s.inspectWithYTDLPAttempt(ctx, targetURL, referer, userAgent, includePlaylist, true)
	if err != nil && strings.Contains(strings.ToLower(err.Error()), "no such option: --js-runtimes") {
		return s.inspectWithYTDLPAttempt(ctx, targetURL, referer, userAgent, includePlaylist, false)
	}
	return items, err
}

func (s *Service) inspectWithYTDLPAttempt(ctx context.Context, targetURL, referer, userAgent string, includePlaylist, withJSRuntime bool) ([]VideoItem, error) {
	ytdlpBin, _, _, nodeBin := s.getBinaries()
	args := []string{
		"--dump-single-json",
		"--no-warnings",
		"--skip-download",
	}
	if withJSRuntime && nodeBin != "" {
		if _, err := os.Stat(nodeBin); err == nil {
			args = append(args, "--js-runtimes", "node:"+nodeBin)
		}
	}
	if includePlaylist {
		args = append(args, "--yes-playlist", "--flat-playlist", "--playlist-end", "50")
	} else {
		args = append(args, "--no-playlist")
	}
	if referer != "" {
		args = append(args, "--referer", referer)
	}
	if userAgent != "" {
		args = append(args, "--user-agent", userAgent)
	}
	args = append(args, "--", targetURL)

	cmd := exec.CommandContext(ctx, ytdlpBin, args...)
	procutil.HideWindow(cmd)
	stdoutPipe, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr

	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("yt-dlp failed: %w", err)
	}

	var payload ytdlpPayload
	decErr := json.NewDecoder(stdoutPipe).Decode(&payload)
	_, _ = io.Copy(io.Discard, stdoutPipe)

	if err := cmd.Wait(); err != nil {
		errText := strings.TrimSpace(stderr.String())
		if errText == "" {
			errText = err.Error()
		}
		return nil, fmt.Errorf("yt-dlp failed: %s", errText)
	}
	if decErr != nil {
		return nil, fmt.Errorf("failed to parse yt-dlp JSON: %w", decErr)
	}
	return buildItemsFromPayload(payload, targetURL, referer, userAgent), nil
}

func ParseYTDLPJSON(raw []byte, fallbackURL, referer, userAgent string) ([]VideoItem, error) {
	var payload ytdlpPayload
	if err := json.Unmarshal(raw, &payload); err != nil {
		return nil, fmt.Errorf("failed to parse yt-dlp JSON: %w", err)
	}
	return buildItemsFromPayload(payload, fallbackURL, referer, userAgent), nil
}

func buildItemsFromPayload(payload ytdlpPayload, fallbackURL, referer, userAgent string) []VideoItem {
	if payload.Type == "playlist" && len(payload.Entries) > 0 {
		return parsePlaylistPayload(payload, fallbackURL, referer, userAgent)
	}

	return []VideoItem{parseSinglePayload(payload, fallbackURL, referer, userAgent)}
}

func parsePlaylistPayload(payload ytdlpPayload, fallbackURL, referer, userAgent string) []VideoItem {
	playlistURL := firstNonEmpty(payload.WebpageURL, fallbackURL)
	playlistTitle := firstNonEmpty(payload.Title, titleFromURL(playlistURL), "Playlist")
	thumb := pickBestThumbnail(payload.Thumbnail, payload.Thumbnails)

	var totalDuration float64
	validEntries := make([]ytdlpPayload, 0, len(payload.Entries))
	for _, e := range payload.Entries {
		entryURL := firstNonEmpty(e.WebpageURL, e.URL)
		if entryURL == "" {
			continue
		}
		if thumb == "" {
			thumb = pickBestThumbnail(e.Thumbnail, e.Thumbnails)
		}
		totalDuration += e.Duration
		validEntries = append(validEntries, e)
	}

	itemCount := len(validEntries)
	playlistItem := VideoItem{
		Title:          playlistTitle,
		PageURL:        fallbackURL,
		MediaURL:       playlistURL,
		Referer:        referer,
		UserAgent:      userAgent,
		DurationSec:    totalDuration,
		BestResolution: fmt.Sprintf("Playlist (%d)", itemCount),
		Ext:            "zip",
		RawThumbURL:    thumb,
		SourceType:     "playlist",
		IsPlaylist:     true,
		ItemCount:      itemCount,
		Qualities: []QualityOption{
			{ID: "best", Label: "Playlist de video (melhor qualidade, ZIP)"},
			{ID: "1080", Label: "Playlist de video (ate 1080p, ZIP)", Height: 1080},
			{ID: "720", Label: "Playlist de video (ate 720p, ZIP)", Height: 720},
			{ID: "audio-mp3", Label: "Playlist de audio MP3 (ZIP)", AudioOnly: true},
			{ID: "audio-wav", Label: "Playlist de audio WAV (ZIP)", AudioOnly: true},
			{ID: "audio-flac", Label: "Playlist de audio FLAC (ZIP)", AudioOnly: true},
			{ID: "audio-m4a", Label: "Playlist de audio M4A (ZIP)", AudioOnly: true},
			{ID: "audio-opus", Label: "Playlist de audio OPUS (ZIP)", AudioOnly: true},
		},
	}

	items := []VideoItem{playlistItem}
	limit := itemCount
	if limit > 30 {
		limit = 30
	}
	for i := 0; i < limit; i++ {
		e := validEntries[i]
		entryURL := firstNonEmpty(e.WebpageURL, e.URL)
		entry := parseSinglePayload(e, entryURL, referer, userAgent)
		entry.PageURL = fallbackURL
		if entry.RawThumbURL == "" {
			entry.RawThumbURL = thumb
		}
		if entry.Title == "" {
			entry.Title = fmt.Sprintf("Item %02d", i+1)
		}
		items = append(items, entry)
	}
	return items
}

func parseSinglePayload(e ytdlpPayload, fallbackURL, referer, userAgent string) VideoItem {
	mediaURL := firstNonEmpty(e.WebpageURL, fallbackURL, e.URL)
	bestW, bestH, bestFPS, hasDRM, allDRM := summarizeFormats(e.Formats)
	audioOnly := isAudioOnlyFormats(e.Formats)
	hasAudio := hasAudioFormats(e.Formats) || audioOnly || len(e.Formats) == 0
	qualities := buildQualityOptions(e.Formats, bestH, bestFPS, allDRM, audioOnly)
	thumb := pickBestThumbnail(e.Thumbnail, e.Thumbnails)

	ext := "mp4"
	bestLabel := FormatResolutionLabel(bestH, bestFPS, "ytdlp")
	if audioOnly {
		ext = "mp3"
		bestLabel = "Audio"
	} else if e.Ext != "" && (e.Ext == "mp4" || e.Ext == "webm" || e.Ext == "mkv" || e.Ext == "mov") {
		ext = "mp4" // Remux default target for best compatibility.
	}

	item := VideoItem{
		Title:          firstNonEmpty(e.Title, titleFromURL(mediaURL)),
		PageURL:        fallbackURL,
		MediaURL:       mediaURL,
		Referer:        referer,
		UserAgent:      userAgent,
		DurationSec:    e.Duration,
		Width:          bestW,
		Height:         bestH,
		FPS:            bestFPS,
		BestResolution: bestLabel,
		Ext:            ext,
		RawThumbURL:    thumb,
		SourceType:     "ytdlp",
		IsAudioOnly:    audioOnly,
		HasAudio:       hasAudio && !allDRM,
		DRMProtected:   allDRM,
		Qualities:      qualities,
	}
	if hasDRM && allDRM {
		item.BestResolution = "DRM"
		item.Note = "Video protegido por DRM. Nao e possivel baixar."
	}
	return item
}

func summarizeFormats(formats []ytdlpFormat) (width, height int, fps float64, anyDRM, allDRM bool) {
	videoCount := 0
	drmCount := 0
	var bestTBR float64

	for _, f := range formats {
		if f.VCodec == "none" && f.Height == 0 {
			continue
		}
		videoCount++
		isDRM := isTruthyDRM(f.HasDRM)
		if isDRM {
			anyDRM = true
			drmCount++
			continue
		}
		if f.Height > height || (f.Height == height && f.FPS > fps) || (f.Height == height && f.FPS == fps && f.TBR > bestTBR) {
			width = f.Width
			height = f.Height
			fps = f.FPS
			bestTBR = f.TBR
		}
	}
	allDRM = videoCount > 0 && drmCount == videoCount
	return width, height, fps, anyDRM, allDRM
}

func hasAudioFormats(formats []ytdlpFormat) bool {
	for _, f := range formats {
		if f.ACodec != "" && f.ACodec != "none" {
			return true
		}
	}
	return false
}

func isAudioOnlyFormats(formats []ytdlpFormat) bool {
	if len(formats) == 0 {
		return false
	}
	hasAudio := false
	hasVideo := false
	for _, f := range formats {
		if f.ACodec != "" && f.ACodec != "none" {
			hasAudio = true
		}
		if (f.VCodec != "" && f.VCodec != "none") || f.Height > 0 {
			hasVideo = true
		}
	}
	return hasAudio && !hasVideo
}

func buildQualityOptions(formats []ytdlpFormat, bestH int, bestFPS float64, allDRM, audioOnly bool) []QualityOption {
	if allDRM {
		return nil
	}
	if audioOnly {
		return []QualityOption{
			{ID: "audio-mp3", Label: "Audio MP3", AudioOnly: true},
			{ID: "audio-wav", Label: "Audio WAV (sem perda)", AudioOnly: true},
			{ID: "audio-flac", Label: "Audio FLAC (sem perda)", AudioOnly: true},
			{ID: "audio-m4a", Label: "Audio M4A", AudioOnly: true},
			{ID: "audio-opus", Label: "Audio OPUS", AudioOnly: true},
		}
	}
	bestLabel := FormatResolutionLabel(bestH, bestFPS, "ytdlp")
	opts := []QualityOption{
		{ID: "best", Label: fmt.Sprintf("Melhor qualidade (%s)", bestLabel), Height: bestH, FPS: bestFPS},
	}

	heights := make(map[int]float64)
	hasAudio := false
	for _, f := range formats {
		if isTruthyDRM(f.HasDRM) {
			continue
		}
		if f.ACodec != "" && f.ACodec != "none" {
			hasAudio = true
		}
		if f.VCodec == "none" || f.Height < 144 {
			continue
		}
		if curFPS, ok := heights[f.Height]; !ok || f.FPS > curFPS {
			heights[f.Height] = f.FPS
		}
	}

	sortedHeights := make([]int, 0, len(heights))
	for h := range heights {
		sortedHeights = append(sortedHeights, h)
	}
	sort.Sort(sort.Reverse(sort.IntSlice(sortedHeights)))

	for _, h := range sortedHeights {
		if len(opts) >= 7 {
			break
		}
		fps := heights[h]
		opts = append(opts, QualityOption{
			ID:     fmt.Sprintf("%d", h),
			Label:  fmt.Sprintf("%s MP4", FormatResolutionLabel(h, fps, "ytdlp")),
			Height: h,
			FPS:    fps,
		})
	}

	if hasAudio || len(formats) == 0 {
		opts = append(opts,
			QualityOption{ID: "audio-mp3", Label: "Audio MP3", AudioOnly: true},
			QualityOption{ID: "audio-wav", Label: "Audio WAV (sem perda)", AudioOnly: true},
			QualityOption{ID: "audio-flac", Label: "Audio FLAC (sem perda)", AudioOnly: true},
			QualityOption{ID: "audio-m4a", Label: "Audio M4A", AudioOnly: true},
			QualityOption{ID: "audio-opus", Label: "Audio OPUS", AudioOnly: true},
		)
	}
	return opts
}

func isTruthyDRM(v any) bool {
	switch t := v.(type) {
	case bool:
		return t
	case string:
		return t != "" && !strings.EqualFold(t, "none") && !strings.EqualFold(t, "false")
	default:
		return false
	}
}

func pickBestThumbnail(primary string, list []ytdlpThumb) string {
	bestURL := strings.TrimSpace(primary)
	bestScore := -1
	for _, t := range list {
		if strings.TrimSpace(t.URL) == "" {
			continue
		}
		score := t.Width * t.Height
		if score == 0 && t.Preference > 0 {
			score = t.Preference
		}
		if score > bestScore {
			bestScore = score
			bestURL = strings.TrimSpace(t.URL)
		}
	}
	return bestURL
}
