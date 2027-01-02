package downloader

import (
	"archive/zip"
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/vibexagencyoficial-bit/brave-video-downloader/internal/detector"
	"github.com/vibexagencyoficial-bit/brave-video-downloader/internal/hwaccel"
	"github.com/vibexagencyoficial-bit/brave-video-downloader/internal/procutil"
	"github.com/vibexagencyoficial-bit/brave-video-downloader/internal/security"
)

var numericHeightRe = regexp.MustCompile(`^[1-9][0-9]{2,3}$`)

var (
	ErrJobNotFound   = errors.New("download job not found")
	ErrFileNotReady  = errors.New("download file is not ready")
	ErrTooManyJobs   = errors.New("too many pending download jobs")
	ErrBlockedSource = errors.New("blocked or invalid media URL")
)

const maxPendingJobs = 32

type JobSnapshot struct {
	ID           string    `json:"id"`
	VideoID      string    `json:"video_id"`
	Title        string    `json:"title"`
	Quality      string    `json:"quality,omitempty"`
	AudioBitrate string    `json:"audio_bitrate,omitempty"`
	IsPlaylist   bool      `json:"is_playlist,omitempty"`
	ItemIndex    int       `json:"item_index,omitempty"`
	ItemTotal    int       `json:"item_total,omitempty"`
	Filename     string    `json:"filename,omitempty"`
	Stage        string    `json:"stage"`
	Percent      float64   `json:"percent"`
	Speed        string    `json:"speed,omitempty"`
	ETA          string    `json:"eta,omitempty"`
	Error        string    `json:"error,omitempty"`
	FileURL      string    `json:"file_url,omitempty"`
	SizeBytes    int64     `json:"size_bytes,omitempty"`
	UpdatedAt    time.Time `json:"updated_at"`
}

type job struct {
	snapshot     JobSnapshot
	video        detector.VideoItem
	quality      string
	audioBitrate string
	dir          string
	filePath     string
	cancel       context.CancelFunc
	subscribers  map[chan JobSnapshot]struct{}
	done         bool
}

type Manager struct {
	ytdlpBin     string
	ffmpegBin    string
	nodeBin      string
	baseDir      string
	validator    *security.URLValidator
	timeout      time.Duration
	ttl          time.Duration
	sem          chan struct{}
	videoEncoder string

	mu   sync.RWMutex
	jobs map[string]*job
}

func (m *Manager) SetBinaries(ytdlpBin, ffmpegBin, nodeBin string) {
	m.mu.Lock()
	if strings.TrimSpace(ytdlpBin) != "" {
		m.ytdlpBin = strings.TrimSpace(ytdlpBin)
	}
	if strings.TrimSpace(ffmpegBin) != "" {
		m.ffmpegBin = strings.TrimSpace(ffmpegBin)
	}
	if strings.TrimSpace(nodeBin) != "" {
		m.nodeBin = strings.TrimSpace(nodeBin)
	}
	m.mu.Unlock()
}

func (m *Manager) getBinaries() (ytdlpBin, ffmpegBin, nodeBin string) {
	m.mu.RLock()
	ytdlpBin = m.ytdlpBin
	ffmpegBin = m.ffmpegBin
	nodeBin = m.nodeBin
	m.mu.RUnlock()
	return
}

func (m *Manager) SetVideoEncoder(pref string) {
	m.mu.Lock()
	m.videoEncoder = hwaccel.NormalizePref(pref)
	m.mu.Unlock()
}

func (m *Manager) getVideoEncoder() string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.videoEncoder == "" {
		return hwaccel.PrefAuto
	}
	return m.videoEncoder
}

func NewManager(ytdlpBin, ffmpegBin, tempDir string, maxConcurrent int, timeout, ttl time.Duration) *Manager {
	if maxConcurrent < 1 {
		maxConcurrent = 1
	}
	baseDir := filepath.Join(tempDir, "jobs")
	_ = security.EnsurePrivateDir(baseDir)
	// Clean up orphaned job directories left behind by previous crashes or restarts.
	if entries, err := os.ReadDir(baseDir); err == nil {
		for _, e := range entries {
			_ = os.RemoveAll(filepath.Join(baseDir, e.Name()))
		}
	}
	return &Manager{
		ytdlpBin:  ytdlpBin,
		ffmpegBin: ffmpegBin,
		baseDir:   baseDir,
		validator: security.NewURLValidator(),
		timeout:   timeout,
		ttl:       ttl,
		sem:       make(chan struct{}, maxConcurrent),
		jobs:      make(map[string]*job),
	}
}

func (m *Manager) SetValidator(v *security.URLValidator) {
	if v == nil {
		return
	}
	m.mu.Lock()
	m.validator = v
	m.mu.Unlock()
}

// Shutdown cancels running download jobs and cleans up temporary job directories.
func (m *Manager) Shutdown() {
	m.mu.Lock()
	cancels := make([]context.CancelFunc, 0, len(m.jobs))
	dirs := make([]string, 0, len(m.jobs))
	for id, j := range m.jobs {
		if j.cancel != nil {
			cancels = append(cancels, j.cancel)
		}
		if j.dir != "" {
			dirs = append(dirs, j.dir)
		}
		delete(m.jobs, id)
	}
	m.mu.Unlock()
	for _, c := range cancels {
		c()
	}
	for _, d := range dirs {
		_ = os.RemoveAll(d)
	}
}

func (m *Manager) Enqueue(video detector.VideoItem, quality, audioBitrate string) (JobSnapshot, error) {
	m.mu.RLock()
	val := m.validator
	m.mu.RUnlock()
	if val != nil {
		vCtx, vCancel := context.WithTimeout(context.Background(), 5*time.Second)
		if _, err := val.Validate(vCtx, video.MediaURL); err != nil {
			vCancel()
			return JobSnapshot{}, fmt.Errorf("%w: %v", ErrBlockedSource, err)
		}
		if strings.TrimSpace(video.AudioURL) != "" {
			if _, err := val.Validate(vCtx, video.AudioURL); err != nil {
				vCancel()
				return JobSnapshot{}, fmt.Errorf("%w: %v", ErrBlockedSource, err)
			}
		}
		vCancel()
	}

	m.mu.Lock()
	pending := 0
	for _, existing := range m.jobs {
		if !existing.done {
			pending++
		}
	}
	if pending >= maxPendingJobs {
		m.mu.Unlock()
		return JobSnapshot{}, ErrTooManyJobs
	}
	m.mu.Unlock()

	q := NormalizeQuality(quality)
	br := NormalizeAudioBitrate(audioBitrate)
	id := newJobID()
	jobDir := filepath.Join(m.baseDir, id)
	if err := security.EnsurePrivateDir(jobDir); err != nil {
		return JobSnapshot{}, err
	}

	ctx, cancel := context.WithTimeout(context.Background(), m.timeout)
	j := &job{
		snapshot: JobSnapshot{
			ID:           id,
			VideoID:      video.ID,
			Title:        video.Title,
			Quality:      q,
			AudioBitrate: br,
			IsPlaylist:   video.IsPlaylist,
			ItemTotal:    video.ItemCount,
			Stage:        StageQueued,
			Percent:      0,
			UpdatedAt:    time.Now(),
		},
		video:        video,
		quality:      q,
		audioBitrate: br,
		dir:          jobDir,
		cancel:       cancel,
		subscribers:  make(map[chan JobSnapshot]struct{}),
	}

	m.mu.Lock()
	m.jobs[id] = j
	m.mu.Unlock()

	go m.run(ctx, j)
	return j.snapshot, nil
}

func NormalizeQuality(raw string) string {
	q := strings.ToLower(strings.TrimSpace(raw))
	switch q {
	case "", "best":
		return "best"
	case "audio", "audio-m4a", "m4a":
		return "audio-m4a"
	case "audio-mp3", "mp3":
		return "audio-mp3"
	case "audio-wav", "wav":
		return "audio-wav"
	case "audio-flac", "flac":
		return "audio-flac"
	case "audio-opus", "opus":
		return "audio-opus"
	}
	if numericHeightRe.MatchString(q) {
		return q
	}
	return "best"
}

func NormalizeAudioBitrate(raw string) string {
	br := strings.ToLower(strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(raw), "kbps")))
	br = strings.TrimSuffix(br, "k")
	switch br {
	case "320", "256", "192", "128", "96", "64":
		return br
	default:
		return "0"
	}
}

func IsAudioQuality(quality string) bool {
	switch quality {
	case "audio-mp3", "audio-wav", "audio-flac", "audio-m4a", "audio-opus":
		return true
	default:
		return false
	}
}

func BuildFormatArgs(quality, audioBitrate, container string) []string {
	if IsAudioQuality(quality) {
		audioFmt := strings.TrimPrefix(quality, "audio-")
		args := []string{
			"-f", "bestaudio/best",
			"-x",
			"--audio-format", audioFmt,
		}
		if audioFmt != "wav" && audioFmt != "flac" {
			br := NormalizeAudioBitrate(audioBitrate)
			if br == "0" {
				args = append(args, "--audio-quality", "0")
			} else {
				args = append(args, "--audio-quality", br+"K")
			}
		}
		if audioFmt != "wav" {
			args = append(args, "--embed-metadata")
		}
		return args
	}
	selector := "bestvideo*+bestaudio/best"
	if numericHeightRe.MatchString(quality) {
		selector = fmt.Sprintf("bestvideo[height<=%s]+bestaudio/best[height<=%s]/best", quality, quality)
	}
	return []string{
		"-f", selector,
		"-S", "res,fps,vcodec:h264,acodec:m4a,vbr,abr,ext:mp4:m4a",
		"--merge-output-format", container,
	}
}

func (m *Manager) Get(id string) (JobSnapshot, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	j, ok := m.jobs[id]
	if !ok {
		return JobSnapshot{}, false
	}
	return j.snapshot, true
}

func (m *Manager) Subscribe(id string) (<-chan JobSnapshot, JobSnapshot, func(), error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	j, ok := m.jobs[id]
	if !ok {
		return nil, JobSnapshot{}, nil, ErrJobNotFound
	}
	ch := make(chan JobSnapshot, 16)
	snap := j.snapshot
	if !j.done {
		j.subscribers[ch] = struct{}{}
	} else {
		close(ch)
	}
	unsub := func() {
		m.mu.Lock()
		if _, exists := j.subscribers[ch]; exists {
			delete(j.subscribers, ch)
			close(ch)
		}
		m.mu.Unlock()
	}
	return ch, snap, unsub, nil
}

func (m *Manager) Cancel(id string) error {
	m.mu.Lock()
	j, ok := m.jobs[id]
	if !ok {
		m.mu.Unlock()
		return ErrJobNotFound
	}
	cancel := j.cancel
	alreadyDone := j.done
	m.mu.Unlock()

	if !alreadyDone && cancel != nil {
		cancel()
	}
	return nil
}

func (m *Manager) OpenFile(id string) (file *os.File, filename string, size int64, cleanup func(), err error) {
	m.mu.RLock()
	j, ok := m.jobs[id]
	if !ok {
		m.mu.RUnlock()
		return nil, "", 0, nil, ErrJobNotFound
	}
	if j.snapshot.Stage != StageReady || j.filePath == "" {
		m.mu.RUnlock()
		return nil, "", 0, nil, ErrFileNotReady
	}
	path := j.filePath
	filename = j.snapshot.Filename
	size = j.snapshot.SizeBytes
	dir := j.dir
	m.mu.RUnlock()

	f, err := os.Open(path)
	if err != nil {
		return nil, "", 0, nil, err
	}
	cleanup = func() {
		// Schedule short delayed removal so retries/HEAD checks don't race immediately.
		go func() {
			time.Sleep(30 * time.Second)
			_ = os.RemoveAll(dir)
		}()
	}
	return f, filename, size, cleanup, nil
}

func (m *Manager) CleanupExpired() {
	cutoff := time.Now().Add(-m.ttl)
	var dirs []string
	m.mu.Lock()
	for id, j := range m.jobs {
		if j.done && j.snapshot.UpdatedAt.Before(cutoff) {
			dirs = append(dirs, j.dir)
			delete(m.jobs, id)
		}
	}
	m.mu.Unlock()
	for _, dir := range dirs {
		_ = os.RemoveAll(dir)
	}
}

func (m *Manager) run(ctx context.Context, j *job) {
	defer j.cancel()

	select {
	case m.sem <- struct{}{}:
		defer func() { <-m.sem }()
	case <-ctx.Done():
		m.finish(j, StageCancelled, 0, "", "", "", 0, "Download cancelado")
		return
	}

	m.update(j, func(s *JobSnapshot) {
		s.Stage = StageDownloading
		s.Percent = 0
	})

	log.Printf("download[%s] start source=%s quality=%s has_audio_pair=%v title=%q", j.snapshot.ID, j.video.SourceType, j.quality, j.video.AudioURL != "", j.video.Title)

	var filePath string
	var err error
	if j.video.AudioURL != "" && m.ffmpegBin != "" {
		// Paired separate video+audio streams (e.g., Instagram/Facebook DASH MP4s).
		filePath, err = m.executeDirectFFmpeg(ctx, j, "mp4")
		if err != nil && ctx.Err() == nil && !IsAudioQuality(j.quality) {
			_ = cleanJobDir(j.dir)
			m.update(j, func(s *JobSnapshot) {
				s.Stage = StageMerging
				s.Percent = 90
			})
			filePath, err = m.executeDirectFFmpeg(ctx, j, "mkv")
		}
	} else {
		filePath, err = m.executeYTDLP(ctx, j, "mp4")
		if err != nil && ctx.Err() == nil && j.video.SourceType == "direct" && m.ffmpegBin != "" {
			_ = cleanJobDir(j.dir)
			m.update(j, func(s *JobSnapshot) {
				s.Stage = StageDownloading
				s.Percent = 10
			})
			filePath, err = m.executeDirectFFmpeg(ctx, j, "mp4")
		}
		if err != nil && ctx.Err() == nil && !IsAudioQuality(j.quality) {
			// Fallback to MKV if best quality codecs could not be remuxed into MP4.
			_ = cleanJobDir(j.dir)
			m.update(j, func(s *JobSnapshot) {
				s.Stage = StageMerging
				s.Percent = 95
			})
			filePath, err = m.executeYTDLP(ctx, j, "mkv")
		}
	}

	if ctx.Err() == context.Canceled {
		_ = os.RemoveAll(j.dir)
		m.finish(j, StageCancelled, 0, "", "", "", 0, "Download cancelado")
		return
	}
	if ctx.Err() == context.DeadlineExceeded {
		_ = os.RemoveAll(j.dir)
		m.finish(j, StageError, 0, "", "", "", 0, "Tempo limite excedido")
		return
	}
	if err != nil {
		log.Printf("download[%s] error: %s", j.snapshot.ID, compactDownloadError(err))
		_ = os.RemoveAll(j.dir)
		m.finish(j, StageError, 0, "", "", "", 0, compactDownloadError(err))
		return
	}

	stat, err := os.Stat(filePath)
	if err != nil {
		_ = os.RemoveAll(j.dir)
		m.finish(j, StageError, 0, "", "", "", 0, "Arquivo final nao encontrado")
		return
	}

	ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(filePath), "."))
	if ext == "mp4" && !IsAudioQuality(j.quality) && m.ffmpegBin != "" {
		if compatPath, convErr := m.ensureMP4Compatibility(ctx, j, filePath); convErr == nil {
			filePath = compatPath
			if newStat, sErr := os.Stat(filePath); sErr == nil {
				stat = newStat
			}
		} else {
			log.Printf("download[%s] compatibility check/transcode skipped: %s", j.snapshot.ID, convErr)
		}
	}

	if ctx.Err() == context.Canceled {
		_ = os.RemoveAll(j.dir)
		m.finish(j, StageCancelled, 0, "", "", "", 0, "Download cancelado")
		return
	}
	filename := security.SanitizeFilename(j.video.Title, ext)
	_ = os.Chmod(filePath, 0o600)
	m.finish(j, StageReady, 100, filePath, filename, "/api/v1/downloads/"+j.snapshot.ID+"/file", stat.Size(), "")
}

func (m *Manager) executeYTDLP(ctx context.Context, j *job, container string) (string, error) {
	itemsDir := filepath.Join(j.dir, "items")
	outputTmpl := filepath.Join(j.dir, "output.%(ext)s")
	if j.video.IsPlaylist {
		_ = security.EnsurePrivateDir(itemsDir)
		outputTmpl = filepath.Join(itemsDir, "%(playlist_index)02d - %(title).80s.%(ext)s")
	}

	args := BuildFormatArgs(j.quality, j.audioBitrate, container)
	args = append(args,
		"--newline",
		"--no-warnings",
		"--no-part",
		"--progress-template", "download:"+ProgressPrefix+"%(progress._percent_str)s|%(progress._speed_str)s|%(progress._eta_str)s|%(progress.status)s",
		"-o", outputTmpl,
	)
	if j.video.IsPlaylist {
		args = append(args, "--yes-playlist", "--ignore-errors")
	} else {
		args = append(args, "--no-playlist")
	}
	ytdlpBin, ffmpegBin, nodeBin := m.getBinaries()
	if ffmpegBin != "" {
		if _, err := os.Stat(ffmpegBin); err == nil {
			args = append(args, "--ffmpeg-location", filepath.Dir(ffmpegBin))
		}
	}
	if nodeBin != "" {
		if _, err := os.Stat(nodeBin); err == nil {
			args = append(args, "--js-runtimes", "node:"+nodeBin)
		}
	}
	if j.video.Referer != "" {
		args = append(args, "--referer", j.video.Referer)
	}
	if j.video.UserAgent != "" {
		args = append(args, "--user-agent", j.video.UserAgent)
	}
	args = append(args, "--", j.video.MediaURL)

	cmd := exec.CommandContext(ctx, ytdlpBin, args...)
	procutil.HideWindow(cmd)
	stdoutPipe, err := cmd.StdoutPipe()
	if err != nil {
		return "", err
	}
	stderrPipe, err := cmd.StderrPipe()
	if err != nil {
		return "", err
	}
	if err := cmd.Start(); err != nil {
		return "", err
	}

	var stderrLines []string
	var errMu sync.Mutex
	var wg sync.WaitGroup
	wg.Add(2)

	readStream := func(r io.Reader, captureErr bool) {
		defer wg.Done()
		scanner := bufio.NewScanner(r)
		scanner.Buffer(make([]byte, 0, 64*1024), 512*1024)
		for scanner.Scan() {
			line := scanner.Text()
			if prog, ok := ParseProgressLine(line); ok {
				m.update(j, func(s *JobSnapshot) {
					if prog.ItemIndex > 0 {
						s.ItemIndex = prog.ItemIndex
					}
					if prog.ItemTotal > 0 {
						s.ItemTotal = prog.ItemTotal
					}
					s.Stage = prog.Stage
					if prog.Percent > 0 || prog.Stage == StageMerging {
						if j.video.IsPlaylist && s.ItemTotal > 0 && s.ItemIndex > 0 {
							overall := ((float64(s.ItemIndex-1) + prog.Percent/100.0) / float64(s.ItemTotal)) * 96.0
							if overall > 96 {
								overall = 96
							}
							s.Percent = overall
						} else {
							s.Percent = prog.Percent
						}
					}
					if prog.Speed != "" {
						s.Speed = prog.Speed
					}
					if prog.ETA != "" {
						s.ETA = prog.ETA
					}
				})
				continue
			}
			if captureErr && strings.TrimSpace(line) != "" {
				errMu.Lock()
				if len(stderrLines) < 20 {
					stderrLines = append(stderrLines, strings.TrimSpace(line))
				}
				errMu.Unlock()
			}
		}
	}

	go readStream(stdoutPipe, false)
	go readStream(stderrPipe, true)

	wg.Wait()
	if err := cmd.Wait(); err != nil {
		errMu.Lock()
		msg := strings.Join(stderrLines, " | ")
		errMu.Unlock()
		if msg != "" {
			return "", fmt.Errorf("%s", msg)
		}
		return "", err
	}

	if j.video.IsPlaylist {
		m.update(j, func(s *JobSnapshot) {
			s.Stage = StageZipping
			s.Percent = 98
		})
		zipPath := filepath.Join(j.dir, "playlist.zip")
		if err := ZipDirectory(itemsDir, zipPath); err != nil {
			return "", err
		}
		return zipPath, nil
	}

	return findOutputFile(j.dir)
}

func (m *Manager) executeDirectFFmpeg(ctx context.Context, j *job, container string) (string, error) {
	headers := buildDirectFFmpegHeaders(j.video.Referer, j.video.UserAgent)
	addInput := func(args []string, mediaURL string) []string {
		args = append(args, "-protocol_whitelist", "http,https,tls,tcp,crypto")
		if headers != "" {
			args = append(args, "-headers", headers)
		}
		return append(args, "-i", mediaURL)
	}

	args := []string{"-y", "-loglevel", "error"}
	var outPath string

	if IsAudioQuality(j.quality) {
		srcURL := j.video.MediaURL
		if j.video.AudioURL != "" {
			srcURL = j.video.AudioURL
		}
		args = addInput(args, srcURL)
		audioFmt := strings.TrimPrefix(j.quality, "audio-")
		outPath = filepath.Join(j.dir, "output."+audioFmt)
		br := NormalizeAudioBitrate(j.audioBitrate)
		switch audioFmt {
		case "mp3":
			args = append(args, "-vn", "-c:a", "libmp3lame")
			if br != "0" {
				args = append(args, "-b:a", br+"k")
			} else {
				args = append(args, "-q:a", "0")
			}
		case "wav":
			args = append(args, "-vn", "-c:a", "pcm_s16le")
		case "flac":
			args = append(args, "-vn", "-c:a", "flac")
		case "m4a":
			args = append(args, "-vn", "-c:a", "aac")
			if br != "0" {
				args = append(args, "-b:a", br+"k")
			}
		case "opus":
			args = append(args, "-vn", "-c:a", "libopus")
			if br != "0" {
				args = append(args, "-b:a", br+"k")
			}
		default:
			args = append(args, "-vn", "-c:a", "libmp3lame", "-q:a", "0")
			outPath = filepath.Join(j.dir, "output.mp3")
		}
		args = append(args, outPath)
	} else {
		args = addInput(args, j.video.MediaURL)
		if j.video.AudioURL != "" {
			args = addInput(args, j.video.AudioURL)
			args = append(args, "-map", "0:v:0", "-map", "1:a:0?")
		}
		args = append(args, "-c", "copy")
		if container == "mp4" {
			args = append(args, "-movflags", "+faststart")
		}
		outPath = filepath.Join(j.dir, "output."+container)
		args = append(args, outPath)
	}

	m.update(j, func(s *JobSnapshot) {
		s.Stage = StageMerging
		s.Percent = 50
	})

	cmd := exec.CommandContext(ctx, m.ffmpegBin, args...)
	procutil.HideWindow(cmd)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg != "" {
			return "", fmt.Errorf("ffmpeg failed: %s", msg)
		}
		return "", err
	}
	return outPath, nil
}

func buildDirectFFmpegHeaders(referer, userAgent string) string {
	var b strings.Builder
	if r := security.SanitizeHeaderValue(referer); r != "" {
		b.WriteString("Referer: ")
		b.WriteString(r)
		b.WriteString("\r\n")
	}
	if ua := security.SanitizeHeaderValue(userAgent); ua != "" {
		b.WriteString("User-Agent: ")
		b.WriteString(ua)
		b.WriteString("\r\n")
	}
	return b.String()
}

type mp4CodecInfo struct {
	HasVideo     bool
	VideoCodec   string
	PixFmt       string
	HasAudio     bool
	AudioCodec   string
	AudioProfile string
}

func NeedsMP4Transcode(info mp4CodecInfo) (transcodeVideo, transcodeAudio bool) {
	if info.HasVideo {
		if !strings.EqualFold(info.VideoCodec, "h264") || !strings.EqualFold(info.PixFmt, "yuv420p") {
			transcodeVideo = true
		}
	}
	if info.HasAudio {
		isAAC := strings.EqualFold(info.AudioCodec, "aac")
		isHEAAC := strings.Contains(strings.ToUpper(info.AudioProfile), "HE-AAC")
		if !isAAC || isHEAAC {
			transcodeAudio = true
		}
	}
	return transcodeVideo, transcodeAudio
}

func (m *Manager) findFFprobeBin() string {
	if m.ffmpegBin != "" {
		dir := filepath.Dir(m.ffmpegBin)
		for _, name := range []string{"ffprobe.exe", "ffprobe"} {
			candidate := filepath.Join(dir, name)
			if _, err := os.Stat(candidate); err == nil {
				return candidate
			}
		}
	}
	if p, err := exec.LookPath("ffprobe"); err == nil {
		return p
	}
	return ""
}

func (m *Manager) probeMP4Codecs(ctx context.Context, path string) (mp4CodecInfo, error) {
	ffprobeBin := m.findFFprobeBin()
	if ffprobeBin == "" {
		return mp4CodecInfo{}, fmt.Errorf("ffprobe unavailable")
	}
	cmd := exec.CommandContext(ctx, ffprobeBin,
		"-v", "error",
		"-print_format", "json",
		"-show_entries", "stream=codec_type,codec_name,profile,pix_fmt",
		path,
	)
	procutil.HideWindow(cmd)
	out, err := cmd.Output()
	if err != nil {
		return mp4CodecInfo{}, err
	}
	var parsed struct {
		Streams []struct {
			CodecType string `json:"codec_type"`
			CodecName string `json:"codec_name"`
			Profile   string `json:"profile"`
			PixFmt    string `json:"pix_fmt"`
		} `json:"streams"`
	}
	if err := json.Unmarshal(out, &parsed); err != nil {
		return mp4CodecInfo{}, err
	}
	var info mp4CodecInfo
	for _, st := range parsed.Streams {
		switch st.CodecType {
		case "video":
			if !info.HasVideo {
				info.HasVideo = true
				info.VideoCodec = st.CodecName
				info.PixFmt = st.PixFmt
			}
		case "audio":
			if !info.HasAudio {
				info.HasAudio = true
				info.AudioCodec = st.CodecName
				info.AudioProfile = st.Profile
			}
		}
	}
	return info, nil
}

// ensureMP4Compatibility transcodes non-H.264/non-AAC-LC streams (such as Instagram/YouTube
// VP9, AV1 or HE-AAC) into universally playable H.264 (yuv420p) + AAC-LC MP4 with faststart
// so WhatsApp, iOS, Android and Windows accept the file.
func (m *Manager) ensureMP4Compatibility(ctx context.Context, j *job, srcPath string) (string, error) {
	info, err := m.probeMP4Codecs(ctx, srcPath)
	if err != nil {
		return "", err
	}
	transcodeVideo, transcodeAudio := NeedsMP4Transcode(info)
	if !transcodeVideo && !transcodeAudio {
		return srcPath, nil
	}

	log.Printf("download[%s] converting mp4 for WhatsApp/universal compatibility (video=%s/%s -> h264/yuv420p:%v, audio=%s/%s -> aac-lc:%v)",
		j.snapshot.ID, info.VideoCodec, info.PixFmt, transcodeVideo, info.AudioCodec, info.AudioProfile, transcodeAudio)

	m.update(j, func(s *JobSnapshot) {
		s.Stage = StageMerging
		s.Percent = 96
	})

	outPath := filepath.Join(j.dir, "compat.mp4")
	buildArgs := func(vArgs []string) []string {
		a := []string{"-y", "-loglevel", "error", "-i", srcPath}
		if transcodeVideo {
			a = append(a, vArgs...)
		} else {
			a = append(a, "-c:v", "copy")
		}
		if transcodeAudio {
			a = append(a,
				"-c:a", "aac",
				"-profile:a", "aac_low",
				"-b:a", "160k",
				"-ac", "2",
			)
		} else if info.HasAudio {
			a = append(a, "-c:a", "copy")
		}
		return append(a, "-movflags", "+faststart", outPath)
	}

	resolvedID, vArgs := hwaccel.VideoCodecArgs(m.ffmpegBin, m.getVideoEncoder())
	log.Printf("download[%s] using video encoder=%s", j.snapshot.ID, resolvedID)
	runFFmpeg := func(args []string) error {
		cmd := exec.CommandContext(ctx, m.ffmpegBin, args...)
		procutil.HideWindow(cmd)
		var stderr strings.Builder
		cmd.Stderr = &stderr
		if err := cmd.Run(); err != nil {
			msg := strings.TrimSpace(stderr.String())
			if msg != "" {
				return fmt.Errorf("ffmpeg compat transcode failed: %s", msg)
			}
			return err
		}
		return nil
	}

	if err := runFFmpeg(buildArgs(vArgs)); err != nil {
		// Automatic safe fallback to CPU libx264 (Intel & AMD compatible) if a GPU encoder fails at runtime.
		if transcodeVideo && resolvedID != hwaccel.PrefCPU {
			log.Printf("download[%s] encoder %s failed (%v); retrying with CPU libx264", j.snapshot.ID, resolvedID, err)
			cpuArgs := []string{"-c:v", "libx264", "-preset", "fast", "-crf", "22", "-pix_fmt", "yuv420p"}
			if fbErr := runFFmpeg(buildArgs(cpuArgs)); fbErr != nil {
				return "", fbErr
			}
		} else {
			return "", err
		}
	}
	_ = os.Remove(srcPath)
	return outPath, nil
}

func ZipDirectory(srcDir, zipPath string) error {
	entries, err := os.ReadDir(srcDir)
	if err != nil {
		return err
	}
	var files []os.DirEntry
	for _, e := range entries {
		if !e.IsDir() {
			files = append(files, e)
		}
	}
	if len(files) == 0 {
		return fmt.Errorf("nenhum arquivo foi baixado na playlist")
	}

	out, err := os.Create(zipPath)
	if err != nil {
		return err
	}
	defer out.Close()

	zw := zip.NewWriter(out)
	for _, e := range files {
		full := filepath.Join(srcDir, e.Name())
		info, err := e.Info()
		if err != nil {
			_ = zw.Close()
			return err
		}
		hdr, err := zip.FileInfoHeader(info)
		if err != nil {
			_ = zw.Close()
			return err
		}
		hdr.Name = e.Name()
		hdr.Method = zip.Store // Media files are already compressed.
		w, err := zw.CreateHeader(hdr)
		if err != nil {
			_ = zw.Close()
			return err
		}
		f, err := os.Open(full)
		if err != nil {
			_ = zw.Close()
			return err
		}
		_, copyErr := io.Copy(w, f)
		_ = f.Close()
		if copyErr != nil {
			_ = zw.Close()
			return copyErr
		}
	}
	return zw.Close()
}

func findOutputFile(dir string) (string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", err
	}
	var bestPath string
	var bestSize int64
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		if info.Size() > bestSize {
			bestSize = info.Size()
			bestPath = filepath.Join(dir, e.Name())
		}
	}
	if bestPath == "" {
		return "", fmt.Errorf("nenhum arquivo de saida foi gerado")
	}
	return bestPath, nil
}

func cleanJobDir(dir string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, e := range entries {
		_ = os.RemoveAll(filepath.Join(dir, e.Name()))
	}
	return nil
}

func (m *Manager) update(j *job, fn func(s *JobSnapshot)) {
	m.mu.Lock()
	fn(&j.snapshot)
	j.snapshot.UpdatedAt = time.Now()
	snap := j.snapshot
	for ch := range j.subscribers {
		select {
		case ch <- snap:
		default:
		}
	}
	m.mu.Unlock()
}

func (m *Manager) finish(j *job, stage string, pct float64, filePath, filename, fileURL string, size int64, errMsg string) {
	m.mu.Lock()
	j.filePath = filePath
	j.snapshot.Stage = stage
	j.snapshot.Percent = pct
	j.snapshot.Filename = filename
	j.snapshot.FileURL = fileURL
	j.snapshot.SizeBytes = size
	j.snapshot.Speed = ""
	j.snapshot.ETA = ""
	j.snapshot.Error = errMsg
	j.snapshot.UpdatedAt = time.Now()
	j.done = true
	snap := j.snapshot
	for ch := range j.subscribers {
		select {
		case ch <- snap:
		default:
		}
		close(ch)
		delete(j.subscribers, ch)
	}
	m.mu.Unlock()
}

func compactDownloadError(err error) string {
	msg := strings.TrimSpace(err.Error())
	if len(msg) > 220 {
		return msg[:220]
	}
	return msg
}

func newJobID() string {
	var b [8]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}
