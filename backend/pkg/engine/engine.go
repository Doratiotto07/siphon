package engine

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"runtime/debug"
	"sync"
	"time"

	"github.com/vibexagencyoficial-bit/brave-video-downloader/internal/api"
	"github.com/vibexagencyoficial-bit/brave-video-downloader/internal/config"
	"github.com/vibexagencyoficial-bit/brave-video-downloader/internal/detector"
	"github.com/vibexagencyoficial-bit/brave-video-downloader/internal/downloader"
	"github.com/vibexagencyoficial-bit/brave-video-downloader/internal/hwaccel"
	"github.com/vibexagencyoficial-bit/brave-video-downloader/internal/images"
	"github.com/vibexagencyoficial-bit/brave-video-downloader/internal/queue"
	"github.com/vibexagencyoficial-bit/brave-video-downloader/internal/security"
	"github.com/vibexagencyoficial-bit/brave-video-downloader/internal/settings"
)

// Settings mirrors the persisted configuration shared between the desktop app and browser extension.
type Settings = settings.Settings

// QueueItem mirrors a persisted accelerated download item.
type QueueItem = queue.Item

// QueueRequest mirrors a request to enqueue a new accelerated download.
type QueueRequest = queue.EnqueueRequest

// QueueSnapshot mirrors the live queue status and aggregate throughput.
type QueueSnapshot = queue.Snapshot

// HardwareCapabilities mirrors the probed video encoders (NVIDIA/Intel/AMD/CPU).
type HardwareCapabilities = hwaccel.Capabilities

// EncoderStatus mirrors a single probed encoder's availability.
type EncoderStatus = hwaccel.EncoderStatus

// Engine hosts the local Siphon HTTP API, persistent download accelerator queue,
// and shared settings store for desktop hosts.
type Engine struct {
	cfg        config.Config
	store      *settings.Store
	queue      *queue.Service
	det        *detector.Service
	dlMgr      *downloader.Manager
	imgSvc     *images.Service
	validator  *security.URLValidator
	apiServer  *api.Server
	httpServer *http.Server
	cleanStop  context.CancelFunc

	mu      sync.RWMutex
	running bool
	errMsg  string
}

// New creates a new Engine using environment configuration and default persistent store paths.
func New() *Engine {
	cfg := config.Load()
	st := settings.NewStore(settings.DefaultPath())
	val := security.NewURLValidator()
	q := queue.NewService(queue.DefaultStorePath(), cfg.YTDLPBin, cfg.FFmpegBin, val, st)
	q.SetBinaries(cfg.YTDLPBin, cfg.FFmpegBin, cfg.NodeBin)
	return &Engine{
		cfg:       cfg,
		store:     st,
		queue:     q,
		validator: val,
	}
}

func (e *Engine) Addr() string { return e.cfg.Addr }

func (e *Engine) YTDLPBin() string {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.cfg.YTDLPBin
}

func (e *Engine) FFmpegBin() string {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.cfg.FFmpegBin
}

func (e *Engine) FFprobeBin() string {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.cfg.FFprobeBin
}

func (e *Engine) NodeBin() string {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.cfg.NodeBin
}

func (e *Engine) ManagedBinDir() string { return config.ManagedBinDir() }

// RefreshBinaries re-resolves yt-dlp, ffmpeg, ffprobe and node after an install/update
// and pushes the new paths into every running subsystem without restarting the app.
func (e *Engine) RefreshBinaries() {
	if binDir := config.ManagedBinDir(); binDir != "" {
		config.AddDirToProcessPath(binDir)
	}
	ytdlp := config.ResolveBinary("YTDLP_BIN", "yt-dlp")
	ffmpeg := config.ResolveBinary("FFMPEG_BIN", "ffmpeg")
	ffprobe := config.ResolveBinary("FFPROBE_BIN", "ffprobe")
	node := config.ResolveBinary("NODE_BIN", "node")

	e.mu.Lock()
	e.cfg.YTDLPBin = ytdlp
	e.cfg.FFmpegBin = ffmpeg
	e.cfg.FFprobeBin = ffprobe
	e.cfg.NodeBin = node
	det := e.det
	dl := e.dlMgr
	e.mu.Unlock()

	e.queue.SetBinaries(ytdlp, ffmpeg, node)
	if det != nil {
		det.SetBinaries(ytdlp, ffmpeg, ffprobe, node)
	}
	if dl != nil {
		dl.SetBinaries(ytdlp, ffmpeg, node)
	}
}

func (e *Engine) GetSettings() Settings { return e.store.Get() }

func (e *Engine) SaveSettings(next Settings) (Settings, error) {
	saved, err := e.store.Save(next)
	if err != nil {
		return Settings{}, err
	}
	e.queue.ApplySettings(saved)
	e.mu.RLock()
	dl := e.dlMgr
	e.mu.RUnlock()
	if dl != nil {
		dl.SetVideoEncoder(saved.VideoEncoder)
	}
	return saved, nil
}

func (e *Engine) DetectHardware(force bool) HardwareCapabilities {
	return hwaccel.Detect(e.cfg.FFmpegBin, force)
}

func (e *Engine) QueueSnapshot() QueueSnapshot { return e.queue.Snapshot() }

func (e *Engine) Enqueue(ctx context.Context, req QueueRequest) (QueueItem, error) {
	return e.queue.Enqueue(ctx, req)
}

func (e *Engine) PauseDownload(id string) error  { return e.queue.Pause(id) }
func (e *Engine) ResumeDownload(id string) error { return e.queue.Resume(id) }
func (e *Engine) RetryDownload(id string) error  { return e.queue.Retry(id) }
func (e *Engine) RemoveDownload(id string, deleteFile bool) error {
	return e.queue.Remove(id, deleteFile)
}
func (e *Engine) PauseAll()           { e.queue.PauseAll() }
func (e *Engine) ResumeAll()          { e.queue.ResumeAll() }
func (e *Engine) ClearCompleted() int { return e.queue.ClearCompleted() }

func (e *Engine) SetQueueCallbacks(onUpdate func(QueueSnapshot), onComplete func(QueueItem)) {
	e.queue.SetOnUpdate(onUpdate)
	e.queue.SetOnComplete(onComplete)
}

func (e *Engine) ExtensionConnected() bool {
	e.mu.RLock()
	srv := e.apiServer
	e.mu.RUnlock()
	if srv == nil {
		return false
	}
	return srv.ExtensionConnected()
}

func (e *Engine) LastExtensionSeenUnix() int64 {
	e.mu.RLock()
	srv := e.apiServer
	e.mu.RUnlock()
	if srv == nil {
		return 0
	}
	return srv.LastExtensionSeenUnix()
}

func (e *Engine) Status() (bool, string) {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.running, e.errMsg
}

func (e *Engine) Start(onSettingsChanged func(Settings)) error {
	if err := security.EnsurePrivateDir(e.cfg.TempDir); err != nil {
		e.setState(false, err.Error())
		return err
	}

	det := detector.NewService(
		e.cfg.YTDLPBin, e.cfg.FFmpegBin, e.cfg.FFprobeBin,
		e.cfg.TempDir, e.validator, e.cfg.InspectTimeout, e.cfg.FileTTL,
	)
	det.SetBinaries(e.cfg.YTDLPBin, e.cfg.FFmpegBin, e.cfg.FFprobeBin, e.cfg.NodeBin)
	dl := downloader.NewManager(
		e.cfg.YTDLPBin, e.cfg.FFmpegBin, e.cfg.TempDir,
		e.cfg.MaxConcurrentDownloads, e.cfg.DownloadTimeout, e.cfg.FileTTL,
	)
	dl.SetBinaries(e.cfg.YTDLPBin, e.cfg.FFmpegBin, e.cfg.NodeBin)
	dl.SetValidator(e.validator)
	dl.SetVideoEncoder(e.store.Get().VideoEncoder)
	imgSvc := images.NewService(e.cfg.TempDir, e.cfg.FFmpegBin, e.validator, e.cfg.FileTTL)

	srv := api.NewServerWithDeps(e.cfg, det, dl, imgSvc, e.validator, e.store, e.queue)
	srv.SetOnSettingsChanged(func(next Settings) {
		e.queue.ApplySettings(next)
		dl.SetVideoEncoder(next.VideoEncoder)
		if onSettingsChanged != nil {
			onSettingsChanged(next)
		}
	})

	ln, err := net.Listen("tcp", e.cfg.Addr)
	if err != nil {
		msg := fmt.Sprintf("port %s unavailable: %v", e.cfg.Addr, err)
		e.setState(false, msg)
		return errors.New(msg)
	}

	httpSrv := &http.Server{
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	cleanCtx, cancel := context.WithCancel(context.Background())
	e.mu.Lock()
	e.apiServer = srv
	e.det = det
	e.dlMgr = dl
	e.imgSvc = imgSvc
	e.httpServer = httpSrv
	e.cleanStop = cancel
	e.running = true
	e.errMsg = ""
	e.mu.Unlock()

	go func() {
		ticker := time.NewTicker(2 * time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-cleanCtx.Done():
				return
			case <-ticker.C:
				det.CleanupExpired()
				dl.CleanupExpired()
				imgSvc.CleanupExpired()
				if e.queue.ActiveCount() == 0 {
					debug.FreeOSMemory()
				}
			}
		}
	}()

	go func() {
		if serveErr := httpSrv.Serve(ln); serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
			e.setState(false, serveErr.Error())
		}
	}()

	return nil
}

func (e *Engine) Shutdown(ctx context.Context) error {
	e.queue.Shutdown()

	e.mu.Lock()
	stop := e.cleanStop
	httpSrv := e.httpServer
	det := e.det
	dl := e.dlMgr
	imgSvc := e.imgSvc
	e.cleanStop = nil
	e.httpServer = nil
	e.running = false
	e.mu.Unlock()

	if stop != nil {
		stop()
	}
	var err error
	if httpSrv != nil {
		err = httpSrv.Shutdown(ctx)
	}
	if dl != nil {
		dl.Shutdown()
	}
	if imgSvc != nil {
		imgSvc.Shutdown()
	}
	if det != nil {
		det.Shutdown()
	}
	return err
}

func (e *Engine) setState(running bool, errMsg string) {
	e.mu.Lock()
	e.running = running
	e.errMsg = errMsg
	e.mu.Unlock()
}
