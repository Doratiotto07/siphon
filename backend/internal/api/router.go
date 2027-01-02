package api

import (
	"context"
	"crypto/subtle"
	"io"
	"net/http"
	"os/exec"
	"strings"
	"sync"
	"time"

	"github.com/vibexagencyoficial-bit/brave-video-downloader/internal/config"
	"github.com/vibexagencyoficial-bit/brave-video-downloader/internal/detector"
	"github.com/vibexagencyoficial-bit/brave-video-downloader/internal/downloader"
	"github.com/vibexagencyoficial-bit/brave-video-downloader/internal/images"
	"github.com/vibexagencyoficial-bit/brave-video-downloader/internal/procutil"
	"github.com/vibexagencyoficial-bit/brave-video-downloader/internal/queue"
	"github.com/vibexagencyoficial-bit/brave-video-downloader/internal/security"
	"github.com/vibexagencyoficial-bit/brave-video-downloader/internal/settings"
)

type Server struct {
	cfg               config.Config
	detector          *detector.Service
	downloader        *downloader.Manager
	images            *images.Service
	validator         *security.URLValidator
	settings          *settings.Store
	queue             *queue.Service
	onSettingsChanged func(settings.Settings)
	localToken        string
	httpClient        *http.Client
	mux               *http.ServeMux
	inspectSem        chan struct{}

	extMu       sync.RWMutex
	lastExtSeen time.Time
}

func NewServer(cfg config.Config, det *detector.Service, dl *downloader.Manager, img *images.Service, validator *security.URLValidator) *Server {
	return NewServerWithDeps(cfg, det, dl, img, validator, nil, nil)
}

func NewServerWithDeps(
	cfg config.Config,
	det *detector.Service,
	dl *downloader.Manager,
	img *images.Service,
	validator *security.URLValidator,
	st *settings.Store,
	q *queue.Service,
) *Server {
	if validator == nil {
		validator = security.NewURLValidator()
	}
	if st == nil {
		st = settings.NewStore(settings.DefaultPath())
	}
	if q == nil {
		q = queue.NewService(queue.DefaultStorePath(), cfg.YTDLPBin, cfg.FFmpegBin, validator, st)
	}
	s := &Server{
		cfg:        cfg,
		detector:   det,
		downloader: dl,
		images:     img,
		validator:  validator,
		settings:   st,
		queue:      q,
		localToken: cfg.LocalToken,
		httpClient: validator.NewSafeHTTPClient(8 * time.Second),
		mux:        http.NewServeMux(),
		inspectSem: make(chan struct{}, 4),
	}
	s.routes()
	return s
}

var ioBufPool = sync.Pool{
	New: func() any {
		b := make([]byte, 32*1024)
		return &b
	},
}

func copyPooled(dst io.Writer, src io.Reader) (int64, error) {
	bp := ioBufPool.Get().(*[]byte)
	defer ioBufPool.Put(bp)
	return io.CopyBuffer(dst, src, *bp)
}

func (s *Server) Handler() http.Handler {
	return s.withCORSAndAuth(s.mux)
}

func (s *Server) routes() {
	s.mux.HandleFunc("GET /api/v1/health", s.handleHealth)
	s.mux.HandleFunc("GET /api/v1/settings", s.handleGetSettings)
	s.mux.HandleFunc("PUT /api/v1/settings", s.handleUpdateSettings)
	s.mux.HandleFunc("GET /api/v1/queue", s.handleGetQueue)
	s.mux.HandleFunc("POST /api/v1/queue", s.handleEnqueue)
	s.mux.HandleFunc("GET /api/v1/queue/events", s.handleQueueEvents)
	s.mux.HandleFunc("POST /api/v1/queue/pause-all", s.handleQueuePauseAll)
	s.mux.HandleFunc("POST /api/v1/queue/resume-all", s.handleQueueResumeAll)
	s.mux.HandleFunc("POST /api/v1/queue/clear-completed", s.handleQueueClearCompleted)
	s.mux.HandleFunc("POST /api/v1/queue/{id}/pause", s.handleQueuePause)
	s.mux.HandleFunc("POST /api/v1/queue/{id}/resume", s.handleQueueResume)
	s.mux.HandleFunc("POST /api/v1/queue/{id}/retry", s.handleQueueRetry)
	s.mux.HandleFunc("DELETE /api/v1/queue/{id}", s.handleQueueRemove)
	s.mux.HandleFunc("POST /api/v1/inspect", s.handleInspect)
	s.mux.HandleFunc("GET /api/v1/thumb/{id}", s.handleThumb)
	s.mux.HandleFunc("POST /api/v1/downloads", s.handleCreateDownload)
	s.mux.HandleFunc("GET /api/v1/downloads/{id}", s.handleGetDownload)
	s.mux.HandleFunc("GET /api/v1/downloads/{id}/events", s.handleDownloadEvents)
	s.mux.HandleFunc("GET /api/v1/downloads/{id}/file", s.handleDownloadFile)
	s.mux.HandleFunc("DELETE /api/v1/downloads/{id}", s.handleCancelDownload)
	s.mux.HandleFunc("POST /api/v1/images/prepare", s.handlePrepareImage)
	s.mux.HandleFunc("GET /api/v1/images/{id}/file", s.handleDownloadImageFile)
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	origin := r.Header.Get("Origin")
	isExtOrigin := strings.HasPrefix(origin, "chrome-extension://") || strings.HasPrefix(origin, "extension://")
	tokenOK := s.localToken == "" || subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Local-Token")), []byte(s.localToken)) == 1
	if tokenOK && isExtOrigin && strings.EqualFold(r.Header.Get("X-Siphon-Client"), "extension") {
		s.extMu.Lock()
		s.lastExtSeen = time.Now()
		s.extMu.Unlock()
	}
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()

	ytdlpVer := probeToolVersion(ctx, s.cfg.YTDLPBin, "--version")
	ffmpegVer := probeToolVersion(ctx, s.cfg.FFmpegBin, "-version")

	writeJSON(w, http.StatusOK, map[string]any{
		"status":              "ok",
		"ytdlp":               ytdlpVer != "",
		"ytdlp_version":       ytdlpVer,
		"ffmpeg":              ffmpegVer != "",
		"ffmpeg_version":      ffmpegVer,
		"token_required":      s.localToken != "",
		"extension_connected": s.ExtensionConnected(),
		"last_extension_seen": s.LastExtensionSeenUnix(),
		"desktop_queue":       true,
	})
}

var (
	toolVerMu       sync.Mutex
	toolVerCache    = make(map[string]cachedToolVer)
	toolVerInFlight = make(map[string]*probeCall)
)

type cachedToolVer struct {
	val   string
	ok    bool
	until time.Time
}

type probeCall struct {
	done chan struct{}
	val  string
}

func probeToolVersion(ctx context.Context, bin, flag string) string {
	key := bin + "|" + flag
	now := time.Now()
	toolVerMu.Lock()
	if c, ok := toolVerCache[key]; ok && now.Before(c.until) {
		toolVerMu.Unlock()
		return c.val
	}
	if call, running := toolVerInFlight[key]; running {
		toolVerMu.Unlock()
		select {
		case <-call.done:
			return call.val
		case <-ctx.Done():
			return ""
		}
	}
	call := &probeCall{done: make(chan struct{})}
	toolVerInFlight[key] = call
	toolVerMu.Unlock()

	// Run probe with an independent bounded timeout so one client disconnecting
	// cannot abort the shared probe or poison the cache for other callers.
	probeCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	cmd := exec.CommandContext(probeCtx, bin, flag)
	procutil.HideWindow(cmd)
	out, err := cmd.Output()
	val := ""
	ok := false
	if err == nil {
		firstLine := strings.Split(strings.TrimSpace(string(out)), "\n")[0]
		val = strings.TrimSpace(firstLine)
		ok = val != ""
	}

	toolVerMu.Lock()
	if ok {
		toolVerCache[key] = cachedToolVer{val: val, ok: true, until: time.Now().Add(5 * time.Minute)}
	} else if probeCtx.Err() == nil {
		// Short negative cache only on definitive non-cancelled errors, never overwriting a valid cache entry.
		if prev, exists := toolVerCache[key]; !exists || !prev.ok || time.Now().After(prev.until) {
			toolVerCache[key] = cachedToolVer{val: "", ok: false, until: time.Now().Add(10 * time.Second)}
		}
	}
	call.val = val
	delete(toolVerInFlight, key)
	close(call.done)
	toolVerMu.Unlock()

	return val
}
