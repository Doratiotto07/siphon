package detector

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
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
	Referer      string  `json:"referer,omitempty"`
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
	AudioURL       string          `json:"-"`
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
	nodeBin    string
	thumbDir   string
	validator  *security.URLValidator
	timeout    time.Duration
	ttl        time.Duration

	mu    sync.RWMutex
	items map[string]VideoItem
}

func NewService(ytdlpBin, ffmpegBin, ffprobeBin, tempDir string, validator *security.URLValidator, timeout, ttl time.Duration) *Service {
	if validator == nil {
		validator = security.NewURLValidator()
	}
	thumbDir := filepath.Join(tempDir, "thumbs")
	_ = security.EnsurePrivateDir(thumbDir)
	if entries, err := os.ReadDir(thumbDir); err == nil {
		for _, e := range entries {
			_ = os.RemoveAll(filepath.Join(thumbDir, e.Name()))
		}
	}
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

// Shutdown removes cached extracted thumbnail files on exit.
func (s *Service) Shutdown() {
	s.mu.Lock()
	files := make([]string, 0, len(s.items))
	for id, item := range s.items {
		if item.LocalThumbPath != "" {
			files = append(files, item.LocalThumbPath)
		}
		delete(s.items, id)
	}
	s.mu.Unlock()
	for _, p := range files {
		_ = os.Remove(p)
	}
}

func (s *Service) SetBinaries(ytdlpBin, ffmpegBin, ffprobeBin, nodeBin string) {
	s.mu.Lock()
	if strings.TrimSpace(ytdlpBin) != "" {
		s.ytdlpBin = strings.TrimSpace(ytdlpBin)
	}
	if strings.TrimSpace(ffmpegBin) != "" {
		s.ffmpegBin = strings.TrimSpace(ffmpegBin)
	}
	if strings.TrimSpace(ffprobeBin) != "" {
		s.ffprobeBin = strings.TrimSpace(ffprobeBin)
	}
	if strings.TrimSpace(nodeBin) != "" {
		s.nodeBin = strings.TrimSpace(nodeBin)
	}
	s.mu.Unlock()
}

func (s *Service) getBinaries() (ytdlpBin, ffmpegBin, ffprobeBin, nodeBin string) {
	s.mu.RLock()
	ytdlpBin = s.ytdlpBin
	ffmpegBin = s.ffmpegBin
	ffprobeBin = s.ffprobeBin
	nodeBin = s.nodeBin
	s.mu.RUnlock()
	return
}

func (s *Service) Get(id string) (VideoItem, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	item, ok := s.items[id]
	return item, ok
}

const maxCachedVideos = 100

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
	var evictedThumb string
	s.mu.Lock()
	s.items[item.ID] = item
	if len(s.items) > maxCachedVideos {
		var oldestID string
		var oldestAt time.Time
		for id, cur := range s.items {
			if id == item.ID {
				continue
			}
			if oldestID == "" || cur.CreatedAt.Before(oldestAt) {
				oldestID = id
				oldestAt = cur.CreatedAt
			}
		}
		if oldestID != "" {
			evictedThumb = s.items[oldestID].LocalThumbPath
			delete(s.items, oldestID)
		}
	}
	s.mu.Unlock()
	if evictedThumb != "" {
		_ = os.Remove(evictedThumb)
	}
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
			// Validate every yt-dlp-derived MediaURL/AudioURL before caching to prevent playlist SSRF.
			if strings.TrimSpace(item.MediaURL) == "" {
				continue
			}
			if _, err := s.validator.Validate(ctx, item.MediaURL); err != nil {
				continue
			}
			if strings.TrimSpace(item.AudioURL) != "" {
				if _, err := s.validator.Validate(ctx, item.AudioURL); err != nil {
					item.AudioURL = ""
				}
			}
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

	// Never fall back to raw browser-captured googlevideo.com/videoplayback UMP/SABR chunks on YouTube.
	// Those URLs return tiny (~31 B) UMP control packets without YouTube's SABR session/PO-token;
	// surfacing an honest, actionable warning avoids saving broken "videoplayback" files.
	if isYouTubePageURL(resp.PageURL) {
		if ytErr != nil {
			resp.Warning = friendlyYouTubeInspectWarning(ytErr.Error())
		} else {
			resp.Warning = "Nao foi possivel extrair este video do YouTube. Abra a pagina do video (/watch ou /shorts) e tente novamente."
		}
		return resp, nil
	}

	_, ffmpegBin, ffprobeBin, _ := s.getBinaries()

	// 2. Fallback path: evaluate browser-captured candidates (.m3u8, .mpd, .mp4, .webm).
	filtered := FilterCandidates(req.Candidates)
	seen := make(map[string]struct{})
	type probedItem struct {
		item     VideoItem
		hasVideo bool
		hasAudio bool
		assetID  string
		bitrate  int64
	}
	var probed []probedItem

	for _, c := range filtered {
		cleanURL := StripByteRangeParams(c.URL)
		if _, exists := seen[cleanURL]; exists {
			continue
		}
		if _, err := s.validator.Validate(ctx, cleanURL); err != nil {
			continue
		}
		seen[cleanURL] = struct{}{}

		if c.DRMProtected {
			resp.Videos = append(resp.Videos, s.put(VideoItem{
				Title:          firstNonEmpty(c.Title, req.PageTitle, "Video protegido"),
				PageURL:        resp.PageURL,
				MediaURL:       cleanURL,
				RawThumbURL:    c.Poster,
				BestResolution: "DRM",
				Ext:            "mp4",
				SourceType:     normalizeSourceType(c.SourceType, cleanURL, c.MimeType),
				DRMProtected:   true,
				Note:           "Video protegido por DRM (EME detectado). Nao e possivel baixar.",
			}))
			continue
		}

		candReferer := firstNonEmpty(security.SanitizeHeaderValue(c.Referer), referer)
		meta := DecodeStreamMeta(cleanURL, c.MimeType)
		item := VideoItem{
			Title:       firstNonEmpty(c.Title, req.PageTitle, titleFromURL(cleanURL)),
			PageURL:     resp.PageURL,
			MediaURL:    cleanURL,
			Referer:     candReferer,
			UserAgent:   userAgent,
			DurationSec: c.DurationSec,
			Width:       c.Width,
			Height:      c.Height,
			RawThumbURL: c.Poster,
			SourceType:  normalizeSourceType(c.SourceType, cleanURL, c.MimeType),
			Ext:         extFromURL(cleanURL),
			HasAudio:    meta.HasAudio,
			IsAudioOnly: meta.HasAudio && !meta.HasVideo,
		}

		// Try probing direct/manifest metadata briefly.
		hasVideo := meta.HasVideo
		hasAudio := meta.HasAudio
		probeCtx, pCancel := context.WithTimeout(ctx, 8*time.Second)
		if info, err := ProbeMedia(probeCtx, ffprobeBin, cleanURL, candReferer, userAgent); err == nil {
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
			if info.HasVideo || info.HasAudio {
				hasVideo = info.HasVideo
				hasAudio = info.HasAudio
			}
		}
		pCancel()

		// For HLS/DASH without exact dimensions, also try yt-dlp on the manifest URL.
		if (item.SourceType == "hls" || item.SourceType == "dash") && item.Height == 0 {
			mCtx, mCancel := context.WithTimeout(ctx, 10*time.Second)
			if mItems, err := s.inspectWithYTDLP(mCtx, cleanURL, candReferer, userAgent, false); err == nil && len(mItems) > 0 {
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

		if !hasVideo && !hasAudio {
			// Unknown metadata: treat as combined video+audio unless explicitly audio-only.
			hasVideo = !item.IsAudioOnly
			hasAudio = true
		}
		item.HasAudio = hasAudio
		item.IsAudioOnly = hasAudio && !hasVideo

		probed = append(probed, probedItem{
			item:     item,
			hasVideo: hasVideo,
			hasAudio: hasAudio,
			assetID:  meta.AssetID,
			bitrate:  meta.Bitrate,
		})
	}

	// Pair separate video-only and audio-only streams (Instagram/Facebook DASH MP4s)
	// and keep the highest-quality video track per asset.
	audioByAsset := make(map[string]probedItem)
	var fallbackAudio *probedItem
	bestVideoByAsset := make(map[string]probedItem)
	var orderedAssets []string
	var standaloneVideos []probedItem
	var standaloneAudios []probedItem

	for _, p := range probed {
		if p.hasAudio && !p.hasVideo {
			if p.assetID != "" {
				if prev, ok := audioByAsset[p.assetID]; !ok || p.bitrate >= prev.bitrate {
					audioByAsset[p.assetID] = p
				}
			} else if fallbackAudio == nil || p.bitrate >= fallbackAudio.bitrate {
				cp := p
				fallbackAudio = &cp
			}
			standaloneAudios = append(standaloneAudios, p)
			continue
		}
		if p.assetID != "" {
			prev, exists := bestVideoByAsset[p.assetID]
			if !exists {
				orderedAssets = append(orderedAssets, p.assetID)
				bestVideoByAsset[p.assetID] = p
			} else if p.item.Height > prev.item.Height ||
				(p.item.Height == prev.item.Height && p.item.FPS > prev.item.FPS) ||
				(p.item.Height == prev.item.Height && p.item.FPS == prev.item.FPS && p.bitrate > prev.bitrate) {
				bestVideoByAsset[p.assetID] = p
			}
			continue
		}
		standaloneVideos = append(standaloneVideos, p)
	}

	finalList := make([]VideoItem, 0, len(orderedAssets)+len(standaloneVideos))
	for _, aid := range orderedAssets {
		pv := bestVideoByAsset[aid]
		if !pv.hasAudio {
			if pa, ok := audioByAsset[aid]; ok {
				pv.item.AudioURL = pa.item.MediaURL
				pv.item.HasAudio = true
			} else if fallbackAudio != nil {
				pv.item.AudioURL = fallbackAudio.item.MediaURL
				pv.item.HasAudio = true
			}
		}
		finalList = append(finalList, pv.item)
	}
	for _, pv := range standaloneVideos {
		if !pv.hasAudio && fallbackAudio != nil {
			pv.item.AudioURL = fallbackAudio.item.MediaURL
			pv.item.HasAudio = true
		}
		finalList = append(finalList, pv.item)
	}
	if len(finalList) == 0 && len(standaloneAudios) > 0 {
		for _, pa := range standaloneAudios {
			finalList = append(finalList, pa.item)
		}
	}

	for _, item := range finalList {
		if item.IsAudioOnly {
			item.BestResolution = "Audio"
			item.Ext = "mp3"
			item.Qualities = BuildDefaultQualities("Audio", 0, 0)
		} else {
			item.BestResolution = FormatResolutionLabel(item.Height, item.FPS, item.SourceType)
			if len(item.Qualities) == 0 {
				item.Qualities = BuildDefaultQualities(item.BestResolution, item.Height, item.FPS)
			}
			if item.RawThumbURL == "" && ffmpegBin != "" {
				item.ID = newID()
				thumbPath := filepath.Join(s.thumbDir, item.ID+".jpg")
				tCtx, tCancel := context.WithTimeout(ctx, 8*time.Second)
				if err := ExtractFrameThumb(tCtx, ffmpegBin, item.MediaURL, item.Referer, userAgent, thumbPath); err == nil {
					_ = os.Chmod(thumbPath, 0o600)
					item.LocalThumbPath = thumbPath
				}
				tCancel()
			}
		}
		resp.Videos = append(resp.Videos, s.put(item))
	}

	if len(resp.Videos) == 0 && ytErr != nil {
		resp.Warning = friendlyInspectWarning(ytErr.Error())
	}
	return resp, nil
}

func friendlyYouTubeInspectWarning(rawErr string) string {
	low := strings.ToLower(rawErr)
	if strings.Contains(low, "executable file not found") ||
		strings.Contains(low, "cannot find the file") ||
		strings.Contains(low, "no such file or directory") ||
		strings.Contains(low, "not recognized") {
		return "Motor yt-dlp nao encontrado neste PC. Abra o Siphon Desktop (Visao Geral) e aguarde a instalacao automatica ou clique em Instalar/Atualizar motor."
	}
	if strings.Contains(low, "sign in to confirm") || strings.Contains(low, "not a bot") {
		return "O YouTube solicitou verificacao anti-bot nesta rede. Atualize o motor yt-dlp no Siphon Desktop (Visao Geral) e tente novamente."
	}
	if strings.Contains(low, "unsupported url") {
		return "Abra o video do YouTube em /watch ou /shorts (nao na pagina inicial) para baixar."
	}
	return compactErr(rawErr)
}

func isYouTubePageURL(rawURL string) bool {
	parsed, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return false
	}
	host := strings.ToLower(parsed.Hostname())
	return host == "youtube.com" || strings.HasSuffix(host, ".youtube.com") || host == "youtu.be" || host == "youtube-nocookie.com" || strings.HasSuffix(host, ".youtube-nocookie.com")
}

// IsYouTubeUMPOrSABRURL detects YouTube SABR/UMP videoplayback segment URLs that return
// small (~31 B) binary control packets instead of playable media when fetched via plain HTTP GET.
// Progressive Blogger/Google Photos /videoplayback URLs (used on anime sites) are preserved.
func IsYouTubeUMPOrSABRURL(rawURL, mimeType string) bool {
	lowerMime := strings.ToLower(strings.TrimSpace(mimeType))
	if strings.Contains(lowerMime, "vnd.yt-ump") {
		return true
	}
	parsed, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return false
	}
	if !strings.Contains(strings.ToLower(parsed.Path), "/videoplayback") {
		return false
	}
	q := parsed.Query()
	return q.Has("ump") || q.Has("sabr") || q.Has("range") || q.Has("rn") || q.Has("rbuf")
}

func friendlyInspectWarning(rawErr string) string {
	msg := compactErr(rawErr)
	low := strings.ToLower(msg)
	if strings.Contains(low, "unsupported url") ||
		strings.Contains(low, "unable to extract") ||
		strings.Contains(low, "please report this issue") ||
		strings.Contains(low, "confirm you are on the latest version") {
		return "Este player embutido precisa ser iniciado no navegador. De Play no video e aguarde 1-2 segundos (ou clique em recarregar) para o Siphon capturar o stream real automaticamente."
	}
	return msg
}

func FilterCandidates(candidates []Candidate) []Candidate {
	var manifests []Candidate
	var directs []Candidate
	seen := make(map[string]struct{})
	for _, c := range candidates {
		raw := StripByteRangeParams(strings.TrimSpace(c.URL))
		if raw == "" {
			continue
		}
		if _, dup := seen[raw]; dup {
			continue
		}
		isExplicitManifest := c.SourceType == "hls" || c.SourceType == "dash"
		if !isExplicitManifest && isIgnoredMediaSegment(raw) {
			continue
		}
		if IsYouTubeUMPOrSABRURL(raw, c.MimeType) {
			continue
		}
		if !c.DRMProtected && !looksLikeVideoCandidate(raw, c.MimeType, c.SourceType) {
			continue
		}
		seen[raw] = struct{}{}
		c.URL = raw
		st := normalizeSourceType(c.SourceType, raw, c.MimeType)
		if st == "hls" || st == "dash" {
			manifests = append(manifests, c)
		} else {
			directs = append(directs, c)
		}
	}
	// Prefer master HLS/DASH playlists over plain direct fragments.
	return append(manifests, directs...)
}

// StripByteRangeParams removes Instagram/Facebook DASH byte-range parameters
// so the resulting URL points to the complete signed media file instead of one chunk.
func StripByteRangeParams(rawURL string) string {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return rawURL
	}
	q := parsed.Query()
	if !q.Has("bytestart") && !q.Has("byteend") {
		return rawURL
	}
	q.Del("bytestart")
	q.Del("byteend")
	parsed.RawQuery = q.Encode()
	return parsed.String()
}

type StreamMeta struct {
	AssetID  string
	HasVideo bool
	HasAudio bool
	Bitrate  int64
}

// DecodeStreamMeta extracts Instagram/Facebook efg metadata (base64 JSON)
// to distinguish video-only and audio-only streams and pair them by asset ID.
func DecodeStreamMeta(rawURL, mimeType string) StreamMeta {
	var meta StreamMeta
	lowerMime := strings.ToLower(mimeType)
	if strings.HasPrefix(lowerMime, "audio/") {
		meta.HasAudio = true
	} else if strings.HasPrefix(lowerMime, "video/") {
		meta.HasVideo = true
	}

	parsed, err := url.Parse(rawURL)
	if err != nil {
		return meta
	}
	lowerPath := strings.ToLower(parsed.Path)
	for _, ext := range []string{".m4a", ".mp3", ".wav", ".flac", ".ogg", ".opus", ".aac"} {
		if strings.HasSuffix(lowerPath, ext) {
			meta.HasAudio = true
			meta.HasVideo = false
			break
		}
	}
	if strings.Contains(strings.ToLower(parsed.RawQuery), "mime=audio") {
		meta.HasAudio = true
		meta.HasVideo = false
	} else if strings.Contains(strings.ToLower(parsed.RawQuery), "mime=video") {
		meta.HasVideo = true
	}

	efgRaw := parsed.Query().Get("efg")
	if efgRaw == "" {
		return meta
	}
	decoded, err := base64.StdEncoding.DecodeString(efgRaw)
	if err != nil {
		decoded, err = base64.RawStdEncoding.DecodeString(efgRaw)
		if err != nil {
			return meta
		}
	}
	var payload struct {
		VEncodeTag string          `json:"vencode_tag"`
		AssetID    json.RawMessage `json:"xpv_asset_id"`
		Bitrate    int64           `json:"bitrate"`
	}
	if err := json.Unmarshal(decoded, &payload); err != nil {
		return meta
	}
	if len(payload.AssetID) > 0 {
		rawID := strings.Trim(strings.TrimSpace(string(payload.AssetID)), `"`)
		if rawID != "" && rawID != "null" {
			meta.AssetID = rawID
		}
	}
	meta.Bitrate = payload.Bitrate
	tag := strings.ToLower(payload.VEncodeTag)
	if strings.Contains(tag, "audio") || strings.Contains(tag, "heaac") || strings.Contains(tag, "aac_") || strings.Contains(tag, "opus") {
		meta.HasAudio = true
		meta.HasVideo = false
	} else if strings.Contains(tag, "progressive") {
		meta.HasVideo = true
		meta.HasAudio = true
	} else if tag != "" {
		meta.HasVideo = true
		meta.HasAudio = false
	}
	return meta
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
	lowerFull := strings.ToLower(rawURL)
	lowerURL := strings.ToLower(stripQuery(rawURL))
	lowerMime := strings.ToLower(mimeType)
	for _, ext := range []string{".m3u8", ".mpd", ".mp4", ".webm", ".mov", ".m4v", ".m4a", ".mp3", ".wav", ".flac", ".ogg", ".opus", ".aac"} {
		if strings.HasSuffix(lowerURL, ext) {
			return true
		}
	}
	if strings.Contains(lowerFull, ".m3u8?") || strings.Contains(lowerFull, ".mpd?") {
		return true
	}
	if strings.Contains(lowerFull, "/videoplayback") && (strings.Contains(lowerFull, "mime=video") || strings.Contains(lowerFull, "mime=audio") || strings.Contains(lowerFull, "id=")) {
		return true
	}
	if strings.Contains(lowerMime, "application/vnd.apple.mpegurl") ||
		strings.Contains(lowerMime, "application/x-mpegurl") ||
		strings.Contains(lowerMime, "audio/mpegurl") ||
		strings.Contains(lowerMime, "application/dash+xml") ||
		strings.HasPrefix(lowerMime, "video/") ||
		strings.HasPrefix(lowerMime, "audio/") {
		return true
	}
	return false
}

func normalizeSourceType(hint, rawURL, mimeType string) string {
	lowerFull := strings.ToLower(rawURL)
	lowerURL := strings.ToLower(stripQuery(rawURL))
	lowerMime := strings.ToLower(mimeType)
	if hint == "hls" || strings.HasSuffix(lowerURL, ".m3u8") || strings.Contains(lowerFull, ".m3u8?") || strings.Contains(lowerMime, "mpegurl") {
		return "hls"
	}
	if hint == "dash" || strings.HasSuffix(lowerURL, ".mpd") || strings.Contains(lowerFull, ".mpd?") || strings.Contains(lowerMime, "dash+xml") {
		return "dash"
	}
	return "direct"
}

func extFromURL(rawURL string) string {
	lower := strings.ToLower(stripQuery(rawURL))
	for _, ext := range []string{".webm", ".mov", ".mp3", ".wav", ".flac", ".ogg", ".opus", ".aac", ".m4a"} {
		if strings.HasSuffix(lower, ext) {
			return strings.TrimPrefix(ext, ".")
		}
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
