package detector

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/vibexagencyoficial-bit/brave-video-downloader/internal/security"
)

type Candidate struct {
	URL          string  `json:"url"`
	MimeType     string  `json:"mime_type,omitempty"`
	SourceType   string  `json:"source_type,omitempty"`
	Title        string  `json:"title,omitempty"`
	Poster       string  `json:"poster,omitempty"`
	Width        int     `json:"width,omitempty"`
	Height       int     `json:"height,omitempty"`
	DurationSec  float64 `json:"duration_sec,omitempty"`
	DRMProtected bool    `json:"drm_protected,omitempty"`
}

type InspectRequest struct {
	PageURL         string      `json:"page_url"`
	PageTitle       string      `json:"page_title,omitempty"`
	Referer         string      `json:"referer,omitempty"`
	UserAgent       string      `json:"user_agent,omitempty"`
	IncludePlaylist bool        `json:"include_playlist,omitempty"`
	Candidates      []Candidate `json:"candidates,omitempty"`
}

type QualityOption struct {
	ID        string  `json:"id"`
	Label     string  `json:"label"`
	Height    int     `json:"height,omitempty"`
	FPS       float64 `json:"fps,omitempty"`
	AudioOnly bool    `json:"audio_only,omitempty"`
}

type VideoItem struct {
	ID             string          `json:"id"`
	Title          string          `json:"title"`
	PageURL        string          `json:"page_url"`
	MediaURL       string          `json:"-"`
	Referer        string          `json:"-"`
	UserAgent      string          `json:"-"`
	DurationSec    float64         `json:"duration_sec"`
	Width          int             `json:"width,omitempty"`
	Height         int             `json:"height,omitempty"`
	FPS            float64         `json:"fps,omitempty"`
	BestResolution string          `json:"best_resolution"`
	Ext            string          `json:"ext"`
	ThumbnailURL   string          `json:"thumbnail_url,omitempty"`
	RawThumbURL    string          `json:"-"`
	LocalThumbPath string          `json:"-"`
	SourceType     string          `json:"source_type"`
	IsPlaylist     bool            `json:"is_playlist,omitempty"`
	IsAudioOnly    bool            `json:"is_audio_only,omitempty"`
	HasAudio       bool            `json:"has_audio,omitempty"`
	ItemCount      int             `json:"item_count,omitempty"`
	DRMProtected   bool            `json:"drm_protected"`
	Note           string          `json:"note,omitempty"`
	Qualities      []QualityOption `json:"qualities,omitempty"`
	CreatedAt      time.Time       `json:"-"`
}

type InspectResponse struct {
	PageURL string      `json:"page_url"`
	Videos  []VideoItem `json:"videos"`
	Warning string      `json:"warning,omitempty"`
}

type Service struct {
	ytdlpBin   string
	ffmpegBin  string
	ffprobeBin string
	thumbDir   string
	validator  *security.URLValidator
	timeout    time.Duration
	ttl        time.Duration

	mu    sync.RWMutex
	items map[string]VideoItem
}

func NewService(ytdlpBin, ffmpegBin, ffprobeBin, tempDir string, validator *security.URLValidator, timeout, ttl time.Duration) *Service {
	thumbDir := filepath.Join(tempDir, "thumbs")
	_ = os.MkdirAll(thumbDir, 0o755)
	return &Service{
		ytdlpBin:   ytdlpBin,
		ffmpegBin:  ffmpegBin,
		ffprobeBin: ffprobeBin,
		thumbDir:   thumbDir,
		validator:  validator,
		timeout:    timeout,
		ttl:        ttl,
		items:      make(map[string]VideoItem),
	}
}

func (s *Service) Get(id string) (VideoItem, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	item, ok := s.items[id]
	return item, ok
}

func (s *Service) put(item VideoItem) VideoItem {
	if item.ID == "" {
		item.ID = newID()
	}
	if item.CreatedAt.IsZero() {
		item.CreatedAt = time.Now()
	}
	if item.RawThumbURL != "" || item.LocalThumbPath != "" {
		item.ThumbnailURL = "/api/v1/thumb/" + item.ID
	}
	s.mu.Lock()
	s.items[item.ID] = item
	s.mu.Unlock()
	return item
}

func (s *Service) CleanupExpired() {
	cutoff := time.Now().Add(-s.ttl)
	var removeFiles []string
	s.mu.Lock()
	for id, item := range s.items {
		if item.CreatedAt.Before(cutoff) {
			if item.LocalThumbPath != "" {
				removeFiles = append(removeFiles, item.LocalThumbPath)
			}
			delete(s.items, id)
		}
	}
	s.mu.Unlock()
	for _, p := range removeFiles {
		_ = os.Remove(p)
	}
}

func (s *Service) Inspect(ctx context.Context, req InspectRequest) (InspectResponse, error) {
	resp := InspectResponse{PageURL: strings.TrimSpace(req.PageURL), Videos: []VideoItem{}}
	if resp.PageURL == "" {
		return resp, fmt.Errorf("page_url is required")
	}
	if _, err := s.validator.Validate(ctx, resp.PageURL); err != nil {
		return resp, fmt.Errorf("invalid page_url: %w", err)
	}

	referer := security.SanitizeHeaderValue(req.Referer)
	if referer == "" {
		referer = resp.PageURL
	}
	userAgent := security.SanitizeHeaderValue(req.UserAgent)

	// 1. Primary path: yt-dlp extractor on the page URL itself (playlist-aware).
	wantPlaylist := req.IncludePlaylist || LooksLikePlaylistURL(resp.PageURL)
	ytTimeout := s.timeout
	if wantPlaylist && ytTimeout < 45*time.Second {
		ytTimeout = 45 * time.Second
	}
	ytCtx, cancel := context.WithTimeout(ctx, ytTimeout)
	ytItems, ytErr := s.inspectWithYTDLP(ytCtx, resp.PageURL, referer, userAgent, wantPlaylist)
	cancel()

	if len(ytItems) > 0 {
		for _, item := range ytItems {
			if item.Title == "" && req.PageTitle != "" {
				item.Title = req.PageTitle
			}
			if item.RawThumbURL == "" && len(req.Candidates) > 0 {
				for _, c := range req.Candidates {
					if c.Poster != "" {
						item.RawThumbURL = c.Poster
						break
					}
				}
			}
			resp.Videos = append(resp.Videos, s.put(item))
		}
		return resp, nil
	}

	// If yt-dlp detected DRM explicitly, surface an honest item immediately.
	if ytErr != nil && isDRMMessage(ytErr.Error()) {
		drmItem := VideoItem{
			Title:          firstNonEmpty(req.PageTitle, "Video protegido"),
			PageURL:        resp.PageURL,
			MediaURL:       resp.PageURL,
			BestResolution: "DRM",
			Ext:            "mp4",
			SourceType:     "ytdlp",
			DRMProtected:   true,
			Note:           "Video protegido por DRM (Widevine/PlayReady/FairPlay). Nao e possivel baixar.",
		}
		resp.Videos = append(resp.Videos, s.put(drmItem))
		return resp, nil
	}

	// 2. Fallback path: evaluate browser-captured candidates (.m3u8, .mpd, .mp4, .webm).
	filtered := FilterCandidates(req.Candidates)
	seen := make(map[string]struct{})
	for _, c := range filtered {
		if _, exists := seen[c.URL]; exists {
			continue
		}
		if _, err := s.validator.Validate(ctx, c.URL); err != nil {
			continue
		}
		seen[c.URL] = struct{}{}

		if c.DRMProtected {
			resp.Videos = append(resp.Videos, s.put(VideoItem{
				Title:          firstNonEmpty(c.Title, req.PageTitle, "Video protegido"),
				PageURL:        resp.PageURL,
				MediaURL:       c.URL,
				RawThumbURL:    c.Poster,
				BestResolution: "DRM",
				Ext:            "mp4",
				SourceType:     normalizeSourceType(c.SourceType, c.URL, c.MimeType),
				DRMProtected:   true,
				Note:           "Video protegido por DRM (EME detectado). Nao e possivel baixar.",
			}))
			continue
		}

		item := VideoItem{
			Title:       firstNonEmpty(c.Title, req.PageTitle, titleFromURL(c.URL)),
			PageURL:     resp.PageURL,
			MediaURL:    c.URL,
			Referer:     referer,
			UserAgent:   userAgent,
			DurationSec: c.DurationSec,
			Width:       c.Width,
			Height:      c.Height,
			RawThumbURL: c.Poster,
			SourceType:  normalizeSourceType(c.SourceType, c.URL, c.MimeType),
			Ext:         extFromURL(c.URL),
		}

		// Try probing direct/manifest metadata briefly.
		probeCtx, pCancel := context.WithTimeout(ctx, 8*time.Second)
		if info, err := ProbeMedia(probeCtx, s.ffprobeBin, c.URL, referer, userAgent); err == nil {
			if info.Width > item.Width {
				item.Width = info.Width
			}
			if info.Height > item.Height {
				item.Height = info.Height
			}
			if info.DurationSec > 0 && item.DurationSec == 0 {
				item.DurationSec = info.DurationSec
			}
			if info.FPS > 0 {
				item.FPS = info.FPS
			}
		}
		pCancel()

		// For HLS/DASH without exact dimensions, also try yt-dlp on the manifest URL.
		if (item.SourceType == "hls" || item.SourceType == "dash") && item.Height == 0 {
			mCtx, mCancel := context.WithTimeout(ctx, 10*time.Second)
			if mItems, err := s.inspectWithYTDLP(mCtx, c.URL, referer, userAgent, false); err == nil && len(mItems) > 0 {
				m := mItems[0]
				if m.Height > item.Height {
					item.Height = m.Height
					item.Width = m.Width
				}
				if m.FPS > 0 {
					item.FPS = m.FPS
				}
				if m.DurationSec > 0 && item.DurationSec == 0 {
					item.DurationSec = m.DurationSec
				}
			}
			mCancel()
		}

		item.BestResolution = FormatResolutionLabel(item.Height, item.FPS, item.SourceType)
		if len(item.Qualities) == 0 {
			item.Qualities = BuildDefaultQualities(item.BestResolution, item.Height, item.FPS)
		}
		if item.RawThumbURL == "" && s.ffmpegBin != "" {
			item.ID = newID()
			thumbPath := filepath.Join(s.thumbDir, item.ID+".jpg")
			tCtx, tCancel := context.WithTimeout(ctx, 8*time.Second)
			if err := ExtractFrameThumb(tCtx, s.ffmpegBin, c.URL, referer, userAgent, thumbPath); err == nil {
				item.LocalThumbPath = thumbPath
			}
			tCancel()
		}
		resp.Videos = append(resp.Videos, s.put(item))
	}

	if len(resp.Videos) == 0 && ytErr != nil {
		resp.Warning = compactErr(ytErr.Error())
	}
	return resp, nil
}

func FilterCandidates(candidates []Candidate) []Candidate {
	var out []Candidate
	seen := make(map[string]struct{})
	for _, c := range candidates {
		raw := strings.TrimSpace(c.URL)
		if raw == "" {
			continue
		}
		if _, dup := seen[raw]; dup {
			continue
		}
		if isIgnoredMediaSegment(raw) {
			continue
		}
		if !c.DRMProtected && !looksLikeVideoCandidate(raw, c.MimeType, c.SourceType) {
			continue
		}
		seen[raw] = struct{}{}
		c.URL = raw
		out = append(out, c)
	}
	// Prefer master HLS/DASH playlists over plain direct fragments if URLs share base.
	return out
}

func isIgnoredMediaSegment(rawURL string) bool {
	lower := strings.ToLower(stripQuery(rawURL))
	ignored := []string{".ts", ".m4s", ".cmfv", ".cmfa", ".key", ".vtt", ".srt", ".jpg", ".jpeg", ".png", ".webp", ".gif", ".svg", ".css", ".js"}
	for _, ext := range ignored {
		if strings.HasSuffix(lower, ext) {
			return true
		}
	}
	if strings.Contains(lower, "init.mp4") || strings.Contains(lower, "/seg-") || strings.Contains(lower, "segment_") {
		return true
	}
	return false
}

func looksLikeVideoCandidate(rawURL, mimeType, sourceType string) bool {
	if sourceType == "hls" || sourceType == "dash" || sourceType == "direct" {
		return true
	}
	lowerURL := strings.ToLower(stripQuery(rawURL))
	lowerMime := strings.ToLower(mimeType)
	if strings.HasSuffix(lowerURL, ".m3u8") || strings.HasSuffix(lowerURL, ".mpd") || strings.HasSuffix(lowerURL, ".mp4") || strings.HasSuffix(lowerURL, ".webm") || strings.HasSuffix(lowerURL, ".mov") || strings.HasSuffix(lowerURL, ".m4v") {
		return true
	}
	if strings.Contains(lowerMime, "application/vnd.apple.mpegurl") || strings.Contains(lowerMime, "application/x-mpegurl") || strings.Contains(lowerMime, "application/dash+xml") || strings.HasPrefix(lowerMime, "video/") {
		return true
	}
	return false
}

func normalizeSourceType(hint, rawURL, mimeType string) string {
	lowerURL := strings.ToLower(stripQuery(rawURL))
	lowerMime := strings.ToLower(mimeType)
	if hint == "hls" || strings.HasSuffix(lowerURL, ".m3u8") || strings.Contains(lowerMime, "mpegurl") {
		return "hls"
	}
	if hint == "dash" || strings.HasSuffix(lowerURL, ".mpd") || strings.Contains(lowerMime, "dash+xml") {
		return "dash"
	}
	return "direct"
}

func extFromURL(rawURL string) string {
	lower := strings.ToLower(stripQuery(rawURL))
	if strings.HasSuffix(lower, ".webm") {
		return "webm"
	}
	if strings.HasSuffix(lower, ".mov") {
		return "mov"
	}
	return "mp4"
}

func stripQuery(rawURL string) string {
	if i := strings.IndexAny(rawURL, "?#"); i >= 0 {
		return rawURL[:i]
	}
	return rawURL
}

func titleFromURL(rawURL string) string {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return "Video detectado"
	}
	base := filepath.Base(parsed.Path)
	base = strings.TrimSuffix(base, filepath.Ext(base))
	if base == "" || base == "." || base == "/" || base == "master" || base == "index" || base == "playlist" {
		if parsed.Host != "" {
			return parsed.Host
		}
		return "Video detectado"
	}
	return base
}

func FormatResolutionLabel(height int, fps float64, sourceType string) string {
	if height >= 4320 {
		return "4320p 8K"
	}
	if height >= 2160 {
		return "2160p 4K"
	}
	if height >= 1440 {
		return "1440p 2K"
	}
	if height > 0 {
		if fps >= 50 {
			return fmt.Sprintf("%dp60", height)
		}
		return fmt.Sprintf("%dp", height)
	}
	if sourceType == "hls" || sourceType == "dash" {
		return "Melhor stream"
	}
	return "Melhor qualidade"
}

func BuildDefaultQualities(bestLabel string, height int, fps float64) []QualityOption {
	label := "Melhor qualidade"
	if bestLabel != "" && bestLabel != "Melhor qualidade" {
		label = fmt.Sprintf("Melhor qualidade (%s)", bestLabel)
	}
	opts := []QualityOption{
		{ID: "best", Label: label, Height: height, FPS: fps},
	}
	if height > 0 {
		opts = append(opts, QualityOption{
			ID:     fmt.Sprintf("%d", height),
			Label:  fmt.Sprintf("%s MP4", FormatResolutionLabel(height, fps, "direct")),
			Height: height,
			FPS:    fps,
		})
	}
	opts = append(opts,
		QualityOption{ID: "audio-mp3", Label: "Audio MP3", AudioOnly: true},
		QualityOption{ID: "audio-wav", Label: "Audio WAV (sem perda)", AudioOnly: true},
		QualityOption{ID: "audio-flac", Label: "Audio FLAC (sem perda)", AudioOnly: true},
		QualityOption{ID: "audio-m4a", Label: "Audio M4A", AudioOnly: true},
		QualityOption{ID: "audio-opus", Label: "Audio OPUS", AudioOnly: true},
	)
	return opts
}

func LooksLikePlaylistURL(rawURL string) bool {
	parsed, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return false
	}
	scheme := strings.ToLower(parsed.Scheme)
	if scheme != "http" && scheme != "https" {
		return false
	}
	host := strings.ToLower(parsed.Hostname())
	isYouTube := host == "youtube.com" || strings.HasSuffix(host, ".youtube.com") || host == "youtu.be"
	if isYouTube && parsed.Query().Has("list") {
		return true
	}
	path := strings.ToLower(parsed.Path)
	for _, marker := range []string{"/playlist", "/sets/", "/album/", "/albums/", "/mixes/"} {
		if strings.Contains(path, marker) {
			return true
		}
	}
	return false
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func isDRMMessage(msg string) bool {
	lower := strings.ToLower(msg)
	return strings.Contains(lower, "drm") || strings.Contains(lower, "widevine") || strings.Contains(lower, "playready") || strings.Contains(lower, "fairplay")
}

func compactErr(msg string) string {
	lines := strings.Split(strings.TrimSpace(msg), "\n")
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "ERROR:") {
			return strings.TrimSpace(strings.TrimPrefix(line, "ERROR:"))
		}
	}
	if len(lines) > 0 && len(lines[0]) > 0 {
		if len(lines[0]) > 180 {
			return lines[0][:180]
		}
		return lines[0]
	}
	return "Nao foi possivel extrair metadados da pagina."
}

func newID() string {
	var b [8]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}
