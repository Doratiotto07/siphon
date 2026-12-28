package downloader

import (
	"archive/zip"
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/vibexagencyoficial-bit/brave-video-downloader/internal/detector"
	"github.com/vibexagencyoficial-bit/brave-video-downloader/internal/security"
)

var numericHeightRe = regexp.MustCompile(`^[1-9][0-9]{2,3}$`)

var (
	ErrJobNotFound  = errors.New("download job not found")
	ErrFileNotReady = errors.New("download file is not ready")
)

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
	ytdlpBin  string
	ffmpegBin string
	baseDir   string
	timeout   time.Duration
	ttl       time.Duration
	sem       chan struct{}

	mu   sync.RWMutex
	jobs map[string]*job
}

func NewManager(ytdlpBin, ffmpegBin, tempDir string, maxConcurrent int, timeout, ttl time.Duration) *Manager {
	if maxConcurrent < 1 {
		maxConcurrent = 1
	}
	baseDir := filepath.Join(tempDir, "jobs")
	_ = os.MkdirAll(baseDir, 0o755)
	return &Manager{
		ytdlpBin:  ytdlpBin,
		ffmpegBin: ffmpegBin,
		baseDir:   baseDir,
		timeout:   timeout,
		ttl:       ttl,
		sem:       make(chan struct{}, maxConcurrent),
		jobs:      make(map[string]*job),
	}
}

func (m *Manager) Enqueue(video detector.VideoItem, quality, audioBitrate string) JobSnapshot {
	q := NormalizeQuality(quality)
	br := NormalizeAudioBitrate(audioBitrate)
	id := newJobID()
	jobDir := filepath.Join(m.baseDir, id)
	_ = os.MkdirAll(jobDir, 0o755)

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
	return j.snapshot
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
		"-S", "res,fps,vbr,abr,ext:mp4:m4a",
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

	filePath, err := m.executeYTDLP(ctx, j, "mp4")
	if err != nil && ctx.Err() == nil && !IsAudioQuality(j.quality) {
		// Fallback to MKV if best quality codecs could not be remuxed into MP4.
		_ = cleanJobDir(j.dir)
		m.update(j, func(s *JobSnapshot) {
			s.Stage = StageMerging
			s.Percent = 95
		})
		filePath, err = m.executeYTDLP(ctx, j, "mkv")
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

	ext := strings.TrimPrefix(filepath.Ext(filePath), ".")
	filename := security.SanitizeFilename(j.video.Title, ext)
	m.finish(j, StageReady, 100, filePath, filename, "/api/v1/downloads/"+j.snapshot.ID+"/file", stat.Size(), "")
}

func (m *Manager) executeYTDLP(ctx context.Context, j *job, container string) (string, error) {
	itemsDir := filepath.Join(j.dir, "items")
	outputTmpl := filepath.Join(j.dir, "output.%(ext)s")
	if j.video.IsPlaylist {
		_ = os.MkdirAll(itemsDir, 0o755)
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
	if m.ffmpegBin != "" {
		if _, err := os.Stat(m.ffmpegBin); err == nil {
			args = append(args, "--ffmpeg-location", filepath.Dir(m.ffmpegBin))
		}
	}
	if j.video.Referer != "" {
		args = append(args, "--referer", j.video.Referer)
	}
	if j.video.UserAgent != "" {
		args = append(args, "--user-agent", j.video.UserAgent)
	}
	args = append(args, "--", j.video.MediaURL)

	cmd := exec.CommandContext(ctx, m.ytdlpBin, args...)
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
