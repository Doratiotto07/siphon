package queue

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/vibexagencyoficial-bit/brave-video-downloader/internal/accel"
	"github.com/vibexagencyoficial-bit/brave-video-downloader/internal/security"
	"github.com/vibexagencyoficial-bit/brave-video-downloader/internal/settings"
	"github.com/vibexagencyoficial-bit/brave-video-downloader/internal/throttle"
)

const (
	maxHistoryItems      = 200
	maxPendingQueueItems = 100
)

const (
	StateQueued      = "queued"
	StateDownloading = "downloading"
	StatePaused      = "paused"
	StateMerging     = "merging"
	StateCompleted   = "completed"
	StateFailed      = "failed"
	StateCanceled    = "canceled"
)

var (
	ErrNotFound  = errors.New("queue item not found")
	ErrQueueFull = errors.New("download queue limit reached")
	ytPctRe      = regexp.MustCompile(`\[download\]\s+(\d+(?:\.\d+)?)%`)
	ytDestRe     = regexp.MustCompile(`^\[download\] Destination:\s+(.+)$`)
	ytMergeRe    = regexp.MustCompile(`^\[Merger\] Merging formats into "(.+)"`)
	ytExtractRe  = regexp.MustCompile(`^\[ExtractAudio\] Destination:\s+(.+)$`)
	ytSpeedRe    = regexp.MustCompile(`at\s+([0-9.]+\s*[KMG]?i?B/s)`)
	ytETARe      = regexp.MustCompile(`ETA\s+(\d+:\d+(?::\d+)?)`)
)

type Item struct {
	ID              string  `json:"id"`
	Source          string  `json:"source"` // desktop | extension | mcp
	Kind            string  `json:"kind"`   // video | audio | image | playlist | file
	Title           string  `json:"title"`
	URL             string  `json:"url"`
	AudioURL        string  `json:"audioUrl,omitempty"`
	PageURL         string  `json:"pageUrl,omitempty"`
	Referer         string  `json:"referer,omitempty"`
	UserAgent       string  `json:"userAgent,omitempty"`
	SourceType      string  `json:"sourceType,omitempty"`
	Quality         string  `json:"quality,omitempty"`
	AudioFormat     string  `json:"audioFormat,omitempty"`
	AudioBitrate    string  `json:"audioBitrate,omitempty"`
	Connections     int     `json:"connections"`
	TargetDir       string  `json:"targetDir"`
	FinalPath       string  `json:"finalPath,omitempty"`
	Filename        string  `json:"filename,omitempty"`
	MetaPath        string  `json:"metaPath,omitempty"`
	State           string  `json:"state"`
	Percent         float64 `json:"percent"`
	DownloadedBytes int64   `json:"downloadedBytes"`
	TotalBytes      int64   `json:"totalBytes"`
	SpeedBytesPerS  float64 `json:"speedBytesPerS"`
	ETASeconds      int64   `json:"etaSeconds"`
	SpeedText       string  `json:"speedText,omitempty"`
	ETAText         string  `json:"etaText,omitempty"`
	Error           string  `json:"error,omitempty"`
	CreatedAt       int64   `json:"createdAt"`
	UpdatedAt       int64   `json:"updatedAt"`
}

type EnqueueRequest struct {
	VideoID      string `json:"video_id,omitempty"`
	URL          string `json:"url"`
	AudioURL     string `json:"audioUrl,omitempty"`
	PageURL      string `json:"pageUrl,omitempty"`
	Referer      string `json:"referer,omitempty"`
	UserAgent    string `json:"userAgent,omitempty"`
	SourceType   string `json:"sourceType,omitempty"`
	Title        string `json:"title,omitempty"`
	Kind         string `json:"kind,omitempty"` // auto | video | audio | image | playlist | file
	Quality      string `json:"quality,omitempty"`
	AudioFormat  string `json:"audioFormat,omitempty"`
	AudioBitrate string `json:"audioBitrate,omitempty"`
	Source       string `json:"source,omitempty"`
	TargetDir    string `json:"targetDir,omitempty"`
	Connections  int    `json:"connections,omitempty"`
}

type Snapshot struct {
	Items              []Item  `json:"items"`
	ActiveCount        int     `json:"activeCount"`
	QueuedCount        int     `json:"queuedCount"`
	TotalSpeedBytesPer float64 `json:"totalSpeedBytesPerS"`
	BandwidthLimitKBps int     `json:"bandwidthLimitKBps"`
	MaxConcurrent      int     `json:"maxConcurrent"`
	DefaultConnections int     `json:"defaultConnections"`
	DownloadDir        string  `json:"downloadDir"`
}

type Service struct {
	storePath string
	ytdlpBin  string
	ffmpegBin string
	nodeBin   string
	validator *security.URLValidator
	settings  *settings.Store
	accel     *accel.Downloader
	limiter   *throttle.Limiter

	mu            sync.Mutex
	items         map[string]*Item
	cancels       map[string]context.CancelFunc
	runGen        map[string]uint64
	subscribers   map[chan Snapshot]struct{}
	onUpdate      func(Snapshot)
	onComplete    func(Item)
	lastPersist   time.Time
	lastBroadcast time.Time
	closed        bool
}

func DefaultStorePath() string {
	if cfgDir, err := os.UserConfigDir(); err == nil && strings.TrimSpace(cfgDir) != "" && !security.IsUNCOrDevicePath(cfgDir) {
		return filepath.Join(cfgDir, "Siphon", "downloads.json")
	}
	if cacheDir, err := os.UserCacheDir(); err == nil && strings.TrimSpace(cacheDir) != "" && !security.IsUNCOrDevicePath(cacheDir) {
		return filepath.Join(cacheDir, "Siphon", "downloads.json")
	}
	if dir, err := os.MkdirTemp("", "siphon-queue-*"); err == nil && dir != "" {
		_ = os.Chmod(dir, 0o700)
		return filepath.Join(dir, "downloads.json")
	}
	return ""
}

func NewService(
	storePath string,
	ytdlpBin, ffmpegBin string,
	validator *security.URLValidator,
	st *settings.Store,
) *Service {
	if strings.TrimSpace(storePath) == "" {
		storePath = DefaultStorePath()
	}
	if validator == nil {
		validator = security.NewURLValidator()
	}
	if st == nil {
		st = settings.NewStore(settings.DefaultPath())
	}
	cur := st.Get()
	svc := &Service{
		storePath:   filepath.Clean(storePath),
		ytdlpBin:    ytdlpBin,
		ffmpegBin:   ffmpegBin,
		validator:   validator,
		settings:    st,
		accel:       accel.New(validator),
		limiter:     throttle.NewLimiter(cur.BandwidthLimitKBps),
		items:       make(map[string]*Item),
		cancels:     make(map[string]context.CancelFunc),
		runGen:      make(map[string]uint64),
		subscribers: make(map[chan Snapshot]struct{}),
	}
	svc.load()
	return svc
}

// SetAccelForTest replaces the HTTP accelerator client for isolated unit tests.
func (s *Service) SetAccelForTest(dl *accel.Downloader) {
	s.mu.Lock()
	s.accel = dl
	s.validator = nil
	s.mu.Unlock()
}

// SetBinaries updates the resolved CLI binary paths live (e.g. after auto-installing dependencies).
func (s *Service) SetBinaries(ytdlpBin, ffmpegBin, nodeBin string) {
	s.mu.Lock()
	if strings.TrimSpace(ytdlpBin) != "" {
		s.ytdlpBin = strings.TrimSpace(ytdlpBin)
	}
	if strings.TrimSpace(ffmpegBin) != "" {
		s.ffmpegBin = strings.TrimSpace(ffmpegBin)
	}
	if strings.TrimSpace(nodeBin) != "" {
		s.nodeBin = strings.TrimSpace(nodeBin)
	}
	s.mu.Unlock()
}

func (s *Service) getBinaries() (ytdlpBin, ffmpegBin, nodeBin string) {
	s.mu.Lock()
	ytdlpBin = s.ytdlpBin
	ffmpegBin = s.ffmpegBin
	nodeBin = s.nodeBin
	s.mu.Unlock()
	return
}

func (s *Service) SetOnUpdate(fn func(Snapshot)) {
	s.mu.Lock()
	s.onUpdate = fn
	s.mu.Unlock()
}

func (s *Service) SetOnComplete(fn func(Item)) {
	s.mu.Lock()
	s.onComplete = fn
	s.mu.Unlock()
}

func (s *Service) ApplySettings(st settings.Settings) {
	s.limiter.SetLimitKBps(st.BandwidthLimitKBps)
	s.schedule()
	s.broadcast(true)
}

func (s *Service) Subscribe() (<-chan Snapshot, func()) {
	ch := make(chan Snapshot, 8)
	s.mu.Lock()
	s.subscribers[ch] = struct{}{}
	snap := s.snapshotLocked()
	s.mu.Unlock()
	ch <- snap

	unsub := func() {
		s.mu.Lock()
		if _, ok := s.subscribers[ch]; ok {
			delete(s.subscribers, ch)
			close(ch)
		}
		s.mu.Unlock()
	}
	return ch, unsub
}

func (s *Service) Snapshot() Snapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.snapshotLocked()
}

func (s *Service) ActiveCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for _, it := range s.items {
		if it.State == StateDownloading || it.State == StateMerging {
			n++
		}
	}
	return n
}

func (s *Service) Enqueue(ctx context.Context, req EnqueueRequest) (Item, error) {
	rawURL := strings.TrimSpace(req.URL)
	if rawURL == "" {
		return Item{}, errors.New("url is required")
	}
	if len(rawURL) > 4096 {
		return Item{}, errors.New("url exceeds maximum length")
	}
	// Validate URL and AudioURL against SSRF rules unless overridden by an isolated test client.
	if s.validator != nil {
		if _, err := s.validator.Validate(ctx, rawURL); err != nil {
			return Item{}, err
		}
	}
	rawAudioURL := strings.TrimSpace(req.AudioURL)
	if rawAudioURL != "" {
		if len(rawAudioURL) > 4096 {
			return Item{}, errors.New("audioUrl exceeds maximum length")
		}
		if s.validator != nil {
			if _, err := s.validator.Validate(ctx, rawAudioURL); err != nil {
				return Item{}, fmt.Errorf("invalid audioUrl: %w", err)
			}
		}
	}
	if req.PageURL != "" {
		if len(req.PageURL) > 4096 {
			req.PageURL = ""
		} else if s.validator != nil {
			if _, err := s.validator.Validate(ctx, req.PageURL); err != nil {
				req.PageURL = ""
			}
		}
	}

	curSettings := s.settings.Get()
	kind := detectKind(rawURL, req.Kind)
	conns := req.Connections
	if conns <= 0 {
		conns = curSettings.ConnectionsPerDownload
	}
	if conns < 1 {
		conns = 1
	} else if conns > 16 {
		conns = 16
	}

	defaultDir := resolveTargetDir(curSettings, kind)
	targetDir := strings.TrimSpace(req.TargetDir)
	if targetDir == "" {
		targetDir = defaultDir
	} else {
		if !filepath.IsAbs(targetDir) || security.IsUNCOrDevicePath(targetDir) {
			return Item{}, errors.New("invalid targetDir: must be an absolute local path inside downloadDir")
		}
		confined, err := security.PathWithinRoot(curSettings.DownloadDir, targetDir)
		if err != nil {
			return Item{}, errors.New("targetDir must stay within configured downloadDir")
		}
		targetDir = confined
	}
	targetDir = filepath.Clean(targetDir)

	title := clampString(strings.TrimSpace(req.Title), 240)
	if title == "" {
		title = clampString(deriveTitleFromURL(rawURL), 240)
	}

	source := strings.ToLower(strings.TrimSpace(req.Source))
	if source != "extension" && source != "mcp" {
		source = "desktop"
	}

	now := time.Now().UnixMilli()
	item := &Item{
		ID:           randomID(),
		Source:       source,
		Kind:         kind,
		Title:        title,
		URL:          rawURL,
		AudioURL:     rawAudioURL,
		PageURL:      clampString(strings.TrimSpace(req.PageURL), 4096),
		Referer:      clampString(strings.TrimSpace(req.Referer), 2048),
		UserAgent:    clampString(strings.TrimSpace(req.UserAgent), 512),
		SourceType:   clampString(strings.ToLower(strings.TrimSpace(req.SourceType)), 32),
		Quality:      clampString(strings.TrimSpace(req.Quality), 32),
		AudioFormat:  clampString(strings.ToLower(strings.TrimSpace(req.AudioFormat)), 16),
		AudioBitrate: clampString(strings.TrimSpace(req.AudioBitrate), 16),
		Connections:  conns,
		TargetDir:    targetDir,
		State:        StateQueued,
		CreatedAt:    now,
		UpdatedAt:    now,
	}

	s.mu.Lock()
	pending := 0
	for _, existing := range s.items {
		if existing.State == StateQueued || existing.State == StateDownloading || existing.State == StateMerging || existing.State == StatePaused {
			pending++
		}
	}
	if pending >= maxPendingQueueItems {
		s.mu.Unlock()
		return Item{}, ErrQueueFull
	}
	s.items[item.ID] = item
	s.pruneLocked()
	s.persistLocked(false)
	cp := *item
	s.mu.Unlock()

	s.schedule()
	s.broadcast(false)
	return cp, nil
}

func clampString(v string, maxLen int) string {
	if len(v) <= maxLen {
		return v
	}
	return v[:maxLen]
}

func (s *Service) Pause(id string) error {
	s.mu.Lock()
	item, ok := s.items[id]
	if !ok {
		s.mu.Unlock()
		return ErrNotFound
	}
	if item.State == StateCompleted || item.State == StateCanceled {
		s.mu.Unlock()
		return nil
	}
	item.State = StatePaused
	item.SpeedBytesPerS = 0
	item.SpeedText = ""
	item.ETASeconds = 0
	item.ETAText = ""
	item.UpdatedAt = time.Now().UnixMilli()
	cancel := s.cancels[id]
	delete(s.cancels, id)
	s.runGen[id]++
	s.persistLocked(true)
	s.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	s.schedule()
	s.broadcast(false)
	return nil
}

func (s *Service) Resume(id string) error {
	s.mu.Lock()
	item, ok := s.items[id]
	if !ok {
		s.mu.Unlock()
		return ErrNotFound
	}
	if item.State != StatePaused && item.State != StateFailed && item.State != StateCanceled {
		s.mu.Unlock()
		return nil
	}
	item.State = StateQueued
	item.Error = ""
	item.UpdatedAt = time.Now().UnixMilli()
	s.persistLocked(true)
	s.mu.Unlock()

	s.schedule()
	s.broadcast(false)
	return nil
}

func (s *Service) Retry(id string) error {
	s.mu.Lock()
	item, ok := s.items[id]
	if !ok {
		s.mu.Unlock()
		return ErrNotFound
	}
	if item.State == StateDownloading || item.State == StateMerging || item.State == StateQueued {
		s.mu.Unlock()
		return nil
	}
	item.State = StateQueued
	item.Error = ""
	item.SpeedBytesPerS = 0
	item.SpeedText = ""
	item.ETASeconds = 0
	item.ETAText = ""
	item.UpdatedAt = time.Now().UnixMilli()
	s.persistLocked(true)
	s.mu.Unlock()

	s.schedule()
	s.broadcast(false)
	return nil
}

func (s *Service) Remove(id string, deleteFile bool) error {
	curDownloadDir := s.settings.Get().DownloadDir
	s.mu.Lock()
	item, ok := s.items[id]
	if !ok {
		s.mu.Unlock()
		return ErrNotFound
	}
	cancel := s.cancels[id]
	delete(s.cancels, id)
	s.runGen[id]++
	finalPath := item.FinalPath
	metaPath := item.MetaPath
	targetDir := item.TargetDir
	delete(s.items, id)
	s.persistLocked(true)
	s.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	safeRemove := func(p string) {
		if p == "" || security.IsUNCOrDevicePath(p) {
			return
		}
		if _, err := security.PathWithinRoot(curDownloadDir, p); err != nil {
			if targetDir == "" {
				return
			}
			if _, err2 := security.PathWithinRoot(targetDir, p); err2 != nil {
				return
			}
		}
		if info, err := os.Lstat(p); err == nil && info.Mode()&os.ModeSymlink == 0 && !info.IsDir() {
			_ = os.Remove(p)
		}
	}
	if metaPath != "" {
		safeRemove(metaPath)
		safeRemove(strings.TrimSuffix(metaPath, ".siphonmeta.json") + ".siphonpart")
	}
	if deleteFile && finalPath != "" {
		safeRemove(finalPath)
	}
	s.schedule()
	s.broadcast(false)
	return nil
}

func (s *Service) PauseAll() {
	s.mu.Lock()
	var cancels []context.CancelFunc
	now := time.Now().UnixMilli()
	for id, item := range s.items {
		if item.State == StateQueued || item.State == StateDownloading || item.State == StateMerging {
			item.State = StatePaused
			item.SpeedBytesPerS = 0
			item.SpeedText = ""
			item.ETASeconds = 0
			item.ETAText = ""
			item.UpdatedAt = now
			if c, ok := s.cancels[id]; ok {
				cancels = append(cancels, c)
				delete(s.cancels, id)
				s.runGen[id]++
			}
		}
	}
	s.persistLocked(true)
	s.mu.Unlock()
	for _, c := range cancels {
		c()
	}
	s.broadcast(false)
}

func (s *Service) ResumeAll() {
	s.mu.Lock()
	now := time.Now().UnixMilli()
	for _, item := range s.items {
		if item.State == StatePaused {
			item.State = StateQueued
			item.Error = ""
			item.UpdatedAt = now
		}
	}
	s.persistLocked(true)
	s.mu.Unlock()
	s.schedule()
	s.broadcast(false)
}

func (s *Service) ClearCompleted() int {
	s.mu.Lock()
	removed := 0
	for id, item := range s.items {
		if item.State == StateCompleted || item.State == StateCanceled {
			delete(s.items, id)
			removed++
		}
	}
	if removed > 0 {
		s.persistLocked(true)
	}
	s.mu.Unlock()
	if removed > 0 {
		s.broadcast(false)
	}
	return removed
}

func (s *Service) Shutdown() {
	s.mu.Lock()
	s.closed = true
	var cancels []context.CancelFunc
	now := time.Now().UnixMilli()
	for id, item := range s.items {
		if item.State == StateDownloading || item.State == StateMerging {
			item.State = StatePaused
			item.SpeedBytesPerS = 0
			item.SpeedText = ""
			item.UpdatedAt = now
		}
		if c, ok := s.cancels[id]; ok {
			cancels = append(cancels, c)
			delete(s.cancels, id)
		}
	}
	s.persistLocked(true)
	s.mu.Unlock()
	for _, c := range cancels {
		c()
	}
}

func (s *Service) schedule() {
	maxConc := s.settings.Get().MaxConcurrentDownloads
	if maxConc < 1 {
		maxConc = 1
	}

	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	active := 0
	var queued []*Item
	for _, item := range s.items {
		switch item.State {
		case StateDownloading, StateMerging:
			active++
		case StateQueued:
			queued = append(queued, item)
		}
	}
	sort.Slice(queued, func(i, j int) bool {
		return queued[i].CreatedAt < queued[j].CreatedAt
	})

	var toStart []Item
	for _, item := range queued {
		if active >= maxConc {
			break
		}
		ctx, cancel := context.WithCancel(context.Background())
		s.runGen[item.ID]++
		gen := s.runGen[item.ID]
		s.cancels[item.ID] = cancel
		item.State = StateDownloading
		item.Error = ""
		item.UpdatedAt = time.Now().UnixMilli()
		toStart = append(toStart, *item)
		active++
		go s.runItem(ctx, item.ID, gen)
	}
	if len(toStart) > 0 {
		s.persistLocked(true)
	}
	s.mu.Unlock()
}

func (s *Service) runItem(ctx context.Context, id string, gen uint64) {
	s.mu.Lock()
	itemPtr, ok := s.items[id]
	if !ok {
		s.mu.Unlock()
		return
	}
	item := *itemPtr
	s.mu.Unlock()

	var err error
	if isYouTubeUMPURL(item.URL) {
		// If a YouTube UMP/SABR videoplayback chunk reached the queue, redirect to the canonical
		// YouTube page URL via yt-dlp when available instead of saving a 31-byte control packet.
		if isYouTubeURL(item.PageURL) {
			s.mu.Lock()
			if cur, exists := s.items[id]; exists {
				cur.URL = cur.PageURL
				cur.SourceType = "ytdlp"
				item = *cur
				s.persistLocked(true)
			}
			s.mu.Unlock()
			err = s.runYTDLP(ctx, item)
		} else {
			err = accel.ErrNonMediaStream
		}
	} else {
		useDirectAccel := item.Kind == "file" || item.Kind == "image" ||
			(item.SourceType == "direct" && item.AudioURL == "" && item.Kind == "video" && (item.Quality == "" || item.Quality == "best"))

		if item.AudioURL != "" && item.Kind == "video" {
			err = s.runMuxedDirect(ctx, item)
		} else if useDirectAccel {
			err = s.runHTTPAccel(ctx, item)
			// If the user pasted a webpage URL (text/html) as "Auto", never keep an .html/.ehtml file;
			// retry transparently with yt-dlp so real videos on that page are extracted.
			if errors.Is(err, accel.ErrHTMLPage) {
				s.mu.Lock()
				if cur, exists := s.items[id]; exists {
					cur.Kind = "video"
					cur.SourceType = ""
					cur.TargetDir = resolveTargetDir(s.settings.Get(), "video")
					cur.FinalPath = ""
					cur.Filename = ""
					cur.MetaPath = ""
					item = *cur
					s.persistLocked(true)
				}
				s.mu.Unlock()
				s.broadcast(false)
				err = s.runYTDLP(ctx, item)
			} else if errors.Is(err, accel.ErrNonMediaStream) && isYouTubeURL(item.PageURL) {
				s.mu.Lock()
				if cur, exists := s.items[id]; exists {
					cur.URL = cur.PageURL
					cur.SourceType = "ytdlp"
					cur.FinalPath = ""
					cur.Filename = ""
					cur.MetaPath = ""
					item = *cur
					s.persistLocked(true)
				}
				s.mu.Unlock()
				s.broadcast(false)
				err = s.runYTDLP(ctx, item)
			}
		} else {
			err = s.runYTDLP(ctx, item)
		}
	}

	var completedCopy *Item
	s.mu.Lock()
	if s.runGen[id] != gen {
		// Stale worker from a superseded Pause/Resume/Remove cycle: do not touch the newer run's cancel handle or state.
		s.mu.Unlock()
		return
	}
	delete(s.cancels, id)
	cur, exists := s.items[id]
	if exists {
		now := time.Now().UnixMilli()
		if err != nil {
			if cur.State == StatePaused || errors.Is(ctx.Err(), context.Canceled) {
				// Keep paused state if user paused or app shut down.
				if cur.State != StatePaused {
					cur.State = StatePaused
				}
			} else {
				cur.State = StateFailed
				cur.Error = err.Error()
			}
			cur.SpeedBytesPerS = 0
			cur.SpeedText = ""
			cur.ETASeconds = 0
			cur.ETAText = ""
			cur.UpdatedAt = now
		} else {
			cur.State = StateCompleted
			cur.Percent = 100
			cur.SpeedBytesPerS = 0
			cur.SpeedText = ""
			cur.ETASeconds = 0
			cur.ETAText = ""
			cur.UpdatedAt = now
			cp := *cur
			completedCopy = &cp
		}
		s.persistLocked(true)
	}
	cb := s.onComplete
	s.mu.Unlock()

	s.schedule()
	s.broadcast(false)

	if completedCopy != nil && cb != nil {
		cb(*completedCopy)
	}
}

func (s *Service) runHTTPAccel(ctx context.Context, item Item) error {
	s.mu.Lock()
	dl := s.accel
	s.mu.Unlock()

	ref := item.Referer
	if ref == "" {
		ref = item.PageURL
	}
	res, err := dl.Download(ctx, accel.Request{
		URL:            item.URL,
		Referer:        ref,
		UserAgent:      item.UserAgent,
		DestDir:        item.TargetDir,
		PreferredName:  preferredFilename(item),
		Connections:    item.Connections,
		ResumeMetaPath: item.MetaPath,
		Limiter:        s.limiter,
		OnProgress: func(p accel.Progress) {
			s.mu.Lock()
			cur, ok := s.items[item.ID]
			if !ok {
				s.mu.Unlock()
				return
			}
			cur.DownloadedBytes = p.DownloadedBytes
			cur.TotalBytes = p.TotalBytes
			if p.TotalBytes > 0 {
				cur.Percent = float64(p.DownloadedBytes) * 100 / float64(p.TotalBytes)
			}
			cur.SpeedBytesPerS = p.SpeedBytesPerS
			cur.ETASeconds = p.ETASeconds
			cur.SpeedText = formatSpeed(p.SpeedBytesPerS)
			cur.ETAText = formatETA(p.ETASeconds)
			cur.Connections = p.Connections
			if p.Filename != "" {
				cur.Filename = p.Filename
			}
			cur.UpdatedAt = time.Now().UnixMilli()
			s.persistLocked(false)
			s.mu.Unlock()
			s.broadcast(true)
		},
	})
	if res.MetaPath != "" || res.FinalPath != "" || res.Filename != "" {
		s.mu.Lock()
		if cur, ok := s.items[item.ID]; ok {
			if res.MetaPath != "" {
				cur.MetaPath = res.MetaPath
			}
			if res.FinalPath != "" {
				cur.FinalPath = res.FinalPath
			}
			if res.Filename != "" {
				cur.Filename = res.Filename
			}
			if res.TotalBytes > 0 {
				cur.TotalBytes = res.TotalBytes
			}
		}
		s.mu.Unlock()
	}
	return err
}

func (s *Service) runMuxedDirect(ctx context.Context, item Item) error {
	if err := security.EnsurePrivateDir(item.TargetDir); err != nil {
		return err
	}
	_, ffmpegBin, _ := s.getBinaries()
	if ffmpegBin == "" {
		return errors.New("ffmpeg unavailable to merge video and audio streams")
	}
	if s.validator != nil {
		if _, err := s.validator.Validate(ctx, item.URL); err != nil {
			return err
		}
		if _, err := s.validator.Validate(ctx, item.AudioURL); err != nil {
			return err
		}
	}
	ref := item.Referer
	if ref == "" {
		ref = item.PageURL
	}
	var hdrs strings.Builder
	if ref != "" {
		hdrs.WriteString("Referer: ")
		hdrs.WriteString(security.SanitizeHeaderValue(ref))
		hdrs.WriteString("\r\n")
	}
	if item.UserAgent != "" {
		hdrs.WriteString("User-Agent: ")
		hdrs.WriteString(security.SanitizeHeaderValue(item.UserAgent))
		hdrs.WriteString("\r\n")
	}
	safeName := accel.SanitizeDownloadFilename(item.Title, "mp4")
	outPath := filepath.Join(item.TargetDir, safeName)
	if _, err := os.Stat(outPath); err == nil {
		stem := strings.TrimSuffix(safeName, ".mp4")
		outPath = filepath.Join(item.TargetDir, fmt.Sprintf("%s-%d.mp4", stem, time.Now().Unix()))
	}

	s.updateYTDLP(item.ID, StateMerging, 50, "", "", outPath)

	args := []string{"-y", "-loglevel", "error", "-protocol_whitelist", "http,https,tls,tcp,crypto"}
	if hdrs.Len() > 0 {
		args = append(args, "-headers", hdrs.String())
	}
	args = append(args, "-i", item.URL)
	args = append(args, "-protocol_whitelist", "http,https,tls,tcp,crypto")
	if hdrs.Len() > 0 {
		args = append(args, "-headers", hdrs.String())
	}
	args = append(args,
		"-i", item.AudioURL,
		"-map", "0:v:0",
		"-map", "1:a:0",
		"-c", "copy",
		"-movflags", "+faststart",
		outPath,
	)

	cmd := exec.CommandContext(ctx, ffmpegBin, args...)
	configureHiddenCmd(cmd)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return fmt.Errorf("ffmpeg merge failed: %s", msg)
	}
	s.mu.Lock()
	if cur, ok := s.items[item.ID]; ok {
		cur.FinalPath = outPath
		cur.Filename = filepath.Base(outPath)
		if st, stErr := os.Stat(outPath); stErr == nil {
			cur.TotalBytes = st.Size()
			cur.DownloadedBytes = st.Size()
		}
	}
	s.mu.Unlock()
	return nil
}

func (s *Service) runYTDLP(ctx context.Context, item Item) error {
	err := s.runYTDLPAttempt(ctx, item, true)
	if err != nil && strings.Contains(strings.ToLower(err.Error()), "no such option: --js-runtimes") {
		return s.runYTDLPAttempt(ctx, item, false)
	}
	return err
}

func (s *Service) runYTDLPAttempt(ctx context.Context, item Item, withJSRuntime bool) error {
	if err := security.EnsurePrivateDir(item.TargetDir); err != nil {
		return err
	}
	if s.validator != nil {
		if _, err := s.validator.Validate(ctx, item.URL); err != nil {
			return err
		}
	}
	ytdlpBin, ffmpegBin, nodeBin := s.getBinaries()
	outputTpl := filepath.Join(item.TargetDir, "%(title).120B.%(ext)s")
	if item.Title != "" && item.Kind != "playlist" {
		safeTitle := strings.ReplaceAll(accel.SanitizeDownloadFilename(item.Title, ""), "%", "%%")
		if safeTitle != "" {
			outputTpl = filepath.Join(item.TargetDir, safeTitle+".%(ext)s")
		}
	}
	args := []string{
		"--newline",
		"--no-warnings",
		"--continue",
		"--concurrent-fragments", strconv.Itoa(item.Connections),
		"--http-chunk-size", "10M",
		"--retries", "10",
		"--fragment-retries", "10",
		"-o", outputTpl,
	}
	if ffmpegBin != "" {
		args = append(args, "--ffmpeg-location", ffmpegBin)
	}
	if withJSRuntime && nodeBin != "" {
		if _, err := os.Stat(nodeBin); err == nil {
			args = append(args, "--js-runtimes", "node:"+nodeBin)
		}
	}
	if kbps := s.limiter.LimitKBps(); kbps > 0 {
		args = append(args, "--limit-rate", fmt.Sprintf("%dK", kbps))
	}
	if item.Kind == "playlist" {
		args = append(args, "--yes-playlist")
	} else {
		args = append(args, "--no-playlist")
	}
	if item.Kind == "audio" {
		fmtArg := item.AudioFormat
		if fmtArg == "" {
			fmtArg = "mp3"
		}
		args = append(args, "-x", "--audio-format", fmtArg)
		if br := strings.TrimSpace(item.AudioBitrate); br != "" && br != "best" {
			args = append(args, "--audio-quality", br+"K")
		} else {
			args = append(args, "--audio-quality", "0")
		}
	} else {
		formatExpr := "bestvideo*[vcodec^=avc1]+bestaudio[acodec^=mp4a]/bestvideo*+bestaudio/best"
		if q := strings.TrimSpace(item.Quality); q != "" && q != "best" {
			digits := strings.TrimSuffix(strings.ToLower(q), "p")
			if n, err := strconv.Atoi(digits); err == nil && n >= 144 && n <= 4320 {
				formatExpr = fmt.Sprintf("bestvideo*[height<=%d]+bestaudio/best[height<=%d]/best", n, n)
			}
		}
		args = append(args, "-f", formatExpr, "--merge-output-format", "mp4")
	}
	if item.Referer != "" {
		args = append(args, "--referer", security.SanitizeHeaderValue(item.Referer))
	} else if item.PageURL != "" {
		args = append(args, "--referer", security.SanitizeHeaderValue(item.PageURL))
	}
	if item.UserAgent != "" {
		args = append(args, "--user-agent", security.SanitizeHeaderValue(item.UserAgent))
	}
	args = append(args, "--", item.URL)

	cmd := exec.CommandContext(ctx, ytdlpBin, args...)
	configureHiddenCmd(cmd)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			if s.settings.Get().Language == "en" {
				return errors.New("yt-dlp is not installed yet; open Siphon Desktop -> Overview to install the media engine")
			}
			return errors.New("motor yt-dlp ainda nao instalado; abra o Siphon Desktop -> Visao Geral e clique em Instalar motor")
		}
		return err
	}

	var stderrBuf strings.Builder
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		sc := bufio.NewScanner(stderr)
		for sc.Scan() {
			if stderrBuf.Len() < 2048 {
				stderrBuf.WriteString(sc.Text())
				stderrBuf.WriteByte('\n')
			}
		}
	}()

	var lastFile string
	sc := bufio.NewScanner(stdout)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if m := ytDestRe.FindStringSubmatch(line); len(m) == 2 {
			lastFile = strings.TrimSpace(m[1])
		} else if m := ytMergeRe.FindStringSubmatch(line); len(m) == 2 {
			lastFile = strings.TrimSpace(m[1])
			s.updateYTDLP(item.ID, StateMerging, -1, "", "", lastFile)
		} else if m := ytExtractRe.FindStringSubmatch(line); len(m) == 2 {
			lastFile = strings.TrimSpace(m[1])
			s.updateYTDLP(item.ID, StateMerging, -1, "", "", lastFile)
		}
		if m := ytPctRe.FindStringSubmatch(line); len(m) == 2 {
			pct, _ := strconv.ParseFloat(m[1], 64)
			speedText := ""
			etaText := ""
			if sm := ytSpeedRe.FindStringSubmatch(line); len(sm) == 2 {
				speedText = sm[1]
			}
			if em := ytETARe.FindStringSubmatch(line); len(em) == 2 {
				etaText = em[1]
			}
			s.updateYTDLP(item.ID, StateDownloading, pct, speedText, etaText, lastFile)
		}
	}
	wg.Wait()
	waitErr := cmd.Wait()
	if waitErr != nil {
		msg := strings.TrimSpace(stderrBuf.String())
		if msg == "" {
			msg = waitErr.Error()
		}
		lowMsg := strings.ToLower(msg)
		if strings.Contains(lowMsg, "unsupported url") ||
			strings.Contains(lowMsg, "unable to extract") ||
			strings.Contains(lowMsg, "please report this issue") {
			if s.settings.Get().Language == "en" {
				return errors.New("embedded player blocks direct link extraction; open the page in your browser, press Play, and use the Siphon extension")
			}
			return errors.New("player embutido bloqueia leitura direta por link; abra a pagina no navegador, de Play no video e use a extensao Siphon")
		}
		return errors.New(msg)
	}
	if lastFile != "" {
		s.mu.Lock()
		if cur, ok := s.items[item.ID]; ok {
			cur.FinalPath = lastFile
			cur.Filename = filepath.Base(lastFile)
			if st, stErr := os.Stat(lastFile); stErr == nil {
				cur.TotalBytes = st.Size()
				cur.DownloadedBytes = st.Size()
			}
		}
		s.mu.Unlock()
	}
	return nil
}

func (s *Service) updateYTDLP(id, state string, pct float64, speedText, etaText, filePath string) {
	s.mu.Lock()
	cur, ok := s.items[id]
	if ok {
		cur.State = state
		if pct >= 0 {
			cur.Percent = pct
		}
		if speedText != "" {
			cur.SpeedText = speedText
			cur.SpeedBytesPerS = parseSpeedText(speedText)
		}
		if etaText != "" {
			cur.ETAText = etaText
		}
		if filePath != "" {
			cur.FinalPath = filePath
			cur.Filename = filepath.Base(filePath)
		}
		cur.UpdatedAt = time.Now().UnixMilli()
		s.persistLocked(false)
	}
	s.mu.Unlock()
	s.broadcast(true)
}

func (s *Service) snapshotLocked() Snapshot {
	st := s.settings.Get()
	list := make([]Item, 0, len(s.items))
	active := 0
	queued := 0
	var totalSpeed float64
	for _, it := range s.items {
		cp := *it
		list = append(list, cp)
		switch cp.State {
		case StateDownloading, StateMerging:
			active++
			totalSpeed += cp.SpeedBytesPerS
		case StateQueued:
			queued++
		}
	}
	sort.Slice(list, func(i, j int) bool {
		return list[i].CreatedAt > list[j].CreatedAt
	})
	return Snapshot{
		Items:              list,
		ActiveCount:        active,
		QueuedCount:        queued,
		TotalSpeedBytesPer: totalSpeed,
		BandwidthLimitKBps: st.BandwidthLimitKBps,
		MaxConcurrent:      st.MaxConcurrentDownloads,
		DefaultConnections: st.ConnectionsPerDownload,
		DownloadDir:        st.DownloadDir,
	}
}

func (s *Service) broadcast(throttled bool) {
	s.mu.Lock()
	if throttled && time.Since(s.lastBroadcast) < 250*time.Millisecond {
		s.mu.Unlock()
		return
	}
	s.lastBroadcast = time.Now()
	snap := s.snapshotLocked()
	cb := s.onUpdate
	// Non-blocking send under lock prevents sending on a channel closed by a disconnecting subscriber.
	for ch := range s.subscribers {
		select {
		case ch <- snap:
		default:
		}
	}
	s.mu.Unlock()

	if cb != nil {
		cb(snap)
	}
}

func (s *Service) load() {
	if s.storePath == "" || s.storePath == "." {
		return
	}
	if err := security.VerifyExistingFilePrivate(s.storePath); err != nil {
		return
	}
	raw, err := os.ReadFile(s.storePath)
	if err != nil {
		return
	}
	var list []Item
	if err := json.Unmarshal(raw, &list); err != nil {
		return
	}
	curSettings := s.settings.Get()
	for _, it := range list {
		if it.ID == "" {
			continue
		}
		if it.State == StateDownloading || it.State == StateMerging || it.State == StateQueued {
			it.State = StatePaused
			it.SpeedBytesPerS = 0
			it.SpeedText = ""
			it.ETASeconds = 0
			it.ETAText = ""
		}
		// Confine persisted paths strictly inside the configured download root on load.
		if it.TargetDir == "" || security.IsUNCOrDevicePath(it.TargetDir) {
			it.TargetDir = resolveTargetDir(curSettings, it.Kind)
		} else if confined, err := security.PathWithinRoot(curSettings.DownloadDir, it.TargetDir); err == nil {
			it.TargetDir = confined
		} else {
			it.TargetDir = resolveTargetDir(curSettings, it.Kind)
		}
		if it.MetaPath != "" {
			if confined, err := security.PathWithinRoot(curSettings.DownloadDir, it.MetaPath); err == nil {
				it.MetaPath = confined
			} else {
				it.MetaPath = ""
			}
		}
		if it.FinalPath != "" {
			if confined, err := security.PathWithinRoot(curSettings.DownloadDir, it.FinalPath); err == nil {
				it.FinalPath = confined
			} else {
				it.FinalPath = ""
			}
		}
		cp := it
		s.items[it.ID] = &cp
	}
}

func (s *Service) persistLocked(force bool) {
	if s.storePath == "" || s.storePath == "." {
		return
	}
	if !force && time.Since(s.lastPersist) < 2*time.Second {
		return
	}
	list := make([]Item, 0, len(s.items))
	for _, it := range s.items {
		list = append(list, *it)
	}
	raw, err := json.Marshal(list)
	if err != nil {
		return
	}
	if err := security.WriteFileAtomicPrivate(s.storePath, raw); err == nil {
		s.lastPersist = time.Now()
	}
}

func (s *Service) pruneLocked() {
	if len(s.items) <= maxHistoryItems {
		return
	}
	type pair struct {
		id  string
		ts  int64
		fin bool
	}
	var all []pair
	for id, it := range s.items {
		fin := it.State == StateCompleted || it.State == StateCanceled || it.State == StateFailed
		all = append(all, pair{id: id, ts: it.UpdatedAt, fin: fin})
	}
	sort.Slice(all, func(i, j int) bool {
		if all[i].fin != all[j].fin {
			return all[i].fin
		}
		return all[i].ts < all[j].ts
	})
	for len(s.items) > maxHistoryItems && len(all) > 0 {
		if !all[0].fin {
			break
		}
		delete(s.items, all[0].id)
		all = all[1:]
	}
}

func resolveTargetDir(st settings.Settings, kind string) string {
	base := st.DownloadDir
	if base == "" {
		base = settings.DefaultDownloadDir()
	}
	if !st.OrganizeByType {
		return base
	}
	sub := "Files"
	switch kind {
	case "video":
		sub = "Videos"
	case "audio":
		sub = "Audio"
	case "image":
		sub = "Images"
	case "playlist":
		sub = "Playlists"
	}
	return filepath.Join(base, sub)
}

func detectKind(rawURL, requested string) string {
	k := strings.ToLower(strings.TrimSpace(requested))
	switch k {
	case "video", "audio", "image", "playlist", "file":
		return k
	}
	u, err := url.Parse(rawURL)
	if err != nil {
		return "file"
	}
	host := strings.ToLower(u.Hostname())
	ext := strings.ToLower(filepath.Ext(u.Path))
	switch ext {
	case ".jpg", ".jpeg", ".png", ".webp", ".gif", ".avif", ".bmp":
		return "image"
	case ".mp3", ".wav", ".flac", ".m4a", ".opus", ".ogg", ".aac":
		return "file"
	case ".mp4", ".mkv", ".webm", ".mov", ".m4v", ".zip", ".rar", ".7z", ".tar", ".gz", ".iso", ".pdf", ".exe", ".msi", ".dmg":
		return "file"
	case ".m3u8", ".mpd":
		return "video"
	}
	if u.Query().Has("list") && (host == "youtube.com" || strings.HasSuffix(host, ".youtube.com") || host == "youtu.be") {
		return "playlist"
	}
	pathLower := strings.ToLower(u.Path)
	if strings.Contains(pathLower, "/video/") || strings.Contains(pathLower, "/watch") || strings.Contains(pathLower, "/embed/") {
		return "video"
	}
	for _, known := range []string{"youtube.com", "youtu.be", "instagram.com", "tiktok.com", "twitter.com", "x.com", "vimeo.com", "twitch.tv", "soundcloud.com", "dailymotion.com", "reddit.com", "facebook.com", "fb.watch"} {
		if host == known || strings.HasSuffix(host, "."+known) {
			return "video"
		}
	}
	return "file"
}

func deriveTitleFromURL(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return "Download"
	}
	base := strings.TrimSpace(filepath.Base(u.Path))
	if base != "" && base != "." && base != "/" {
		return base
	}
	if h := u.Hostname(); h != "" {
		return h
	}
	return "Download"
}

func isYouTubeURL(rawURL string) bool {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return false
	}
	host := strings.ToLower(u.Hostname())
	return host == "youtube.com" || strings.HasSuffix(host, ".youtube.com") || host == "youtu.be" || host == "youtube-nocookie.com" || strings.HasSuffix(host, ".youtube-nocookie.com")
}

func isYouTubeUMPURL(rawURL string) bool {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return false
	}
	if !strings.Contains(strings.ToLower(u.Path), "/videoplayback") {
		return false
	}
	q := u.Query()
	return q.Has("ump") || q.Has("sabr") || q.Has("range") || q.Has("rn") || q.Has("rbuf")
}

func preferredFilename(item Item) string {
	t := strings.TrimSpace(item.Title)
	if t == "" || strings.EqualFold(t, "download") {
		return ""
	}
	if filepath.Ext(t) != "" {
		return t
	}
	return ""
}

func randomID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func formatSpeed(bps float64) string {
	if bps <= 0 {
		return ""
	}
	switch {
	case bps >= 1024*1024:
		return fmt.Sprintf("%.2f MB/s", bps/(1024*1024))
	case bps >= 1024:
		return fmt.Sprintf("%.0f KB/s", bps/1024)
	default:
		return fmt.Sprintf("%.0f B/s", bps)
	}
}

func formatETA(sec int64) string {
	if sec <= 0 {
		return ""
	}
	if sec >= 3600 {
		return fmt.Sprintf("%dh %02dm", sec/3600, (sec%3600)/60)
	}
	if sec >= 60 {
		return fmt.Sprintf("%dm %02ds", sec/60, sec%60)
	}
	return fmt.Sprintf("%ds", sec)
}

func parseSpeedText(text string) float64 {
	t := strings.TrimSpace(text)
	if t == "" {
		return 0
	}
	parts := strings.Fields(t)
	unitPart := ""
	numPart := t
	if len(parts) == 2 {
		numPart, unitPart = parts[0], parts[1]
	} else {
		for i, r := range t {
			if (r < '0' || r > '9') && r != '.' {
				numPart = t[:i]
				unitPart = t[i:]
				break
			}
		}
	}
	val, err := strconv.ParseFloat(numPart, 64)
	if err != nil {
		return 0
	}
	switch strings.ToUpper(unitPart) {
	case "GIB/S", "GB/S":
		return val * 1024 * 1024 * 1024
	case "MIB/S", "MB/S":
		return val * 1024 * 1024
	case "KIB/S", "KB/S":
		return val * 1024
	default:
		return val
	}
}

// Keep unused import clean when compiled across platforms.
var _ = io.EOF
