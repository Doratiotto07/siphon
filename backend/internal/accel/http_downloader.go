package accel

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"

	"github.com/vibexagencyoficial-bit/brave-video-downloader/internal/security"
	"github.com/vibexagencyoficial-bit/brave-video-downloader/internal/throttle"
)

const (
	defaultMinSegmentSize = 2 << 20  // 2 MiB
	maxDownloadBytes      = 20 << 30 // 20 GiB safety ceiling
	userAgent             = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"
)

var (
	ErrHTMLPage       = errors.New("url points to an HTML webpage, not a direct downloadable file")
	ErrNonMediaStream = errors.New("url returned a YouTube UMP/SABR control stream instead of a playable media file")
	ErrFileTooLarge   = errors.New("download exceeds maximum allowed size")
	invalidNameRe     = regexp.MustCompile(`[<>:"/\\|?*\x00-\x1f]+`)
	multiSpaceRe      = regexp.MustCompile(`\s+`)
	safeDownloadExts  = map[string]struct{}{
		"mp4": {}, "mkv": {}, "webm": {}, "mov": {}, "m4v": {}, "avi": {}, "flv": {}, "ts": {},
		"m4a": {}, "mp3": {}, "wav": {}, "opus": {}, "flac": {}, "ogg": {}, "aac": {},
		"jpg": {}, "jpeg": {}, "png": {}, "webp": {}, "gif": {}, "avif": {}, "bmp": {},
		"zip": {}, "rar": {}, "7z": {}, "tar": {}, "gz": {}, "pdf": {}, "txt": {}, "srt": {}, "vtt": {}, "bin": {},
	}
	reservedNames = map[string]struct{}{
		"CON": {}, "PRN": {}, "AUX": {}, "NUL": {},
		"COM1": {}, "COM2": {}, "COM3": {}, "COM4": {}, "COM5": {}, "COM6": {}, "COM7": {}, "COM8": {}, "COM9": {},
		"LPT1": {}, "LPT2": {}, "LPT3": {}, "LPT4": {}, "LPT5": {}, "LPT6": {}, "LPT7": {}, "LPT8": {}, "LPT9": {},
	}
	copyBufPool = sync.Pool{
		New: func() any {
			b := make([]byte, 64*1024)
			return &b
		},
	}
)

type Segment struct {
	Start  int64 `json:"start"`
	End    int64 `json:"end"`
	Offset int64 `json:"offset"` // bytes already written for this segment
}

type Meta struct {
	URL            string    `json:"url"`
	FinalPath      string    `json:"finalPath"`
	PartPath       string    `json:"partPath"`
	TotalBytes     int64     `json:"totalBytes"`
	SupportsRanges bool      `json:"supportsRanges"`
	Segments       []Segment `json:"segments"`
}

type Progress struct {
	DownloadedBytes int64
	TotalBytes      int64
	SpeedBytesPerS  float64
	ETASeconds      int64
	Connections     int
	Filename        string
}

type Request struct {
	URL            string
	Referer        string
	UserAgent      string
	DestDir        string
	PreferredName  string
	Connections    int
	MinSegmentSize int64
	ResumeMetaPath string
	Limiter        *throttle.Limiter
	OnProgress     func(Progress)
}

type Result struct {
	FinalPath   string
	MetaPath    string
	Filename    string
	TotalBytes  int64
	Connections int
}

type Downloader struct {
	validator  *security.URLValidator
	httpClient *http.Client
	skipSSRF   bool
}

// New creates a hardened multi-connection HTTP downloader backed by the 7-layer SSRF URLValidator.
func New(validator *security.URLValidator) *Downloader {
	if validator == nil {
		validator = security.NewURLValidator()
	}
	return &Downloader{
		validator:  validator,
		httpClient: validator.NewSafeHTTPClient(0), // no overall timeout; controlled via request ctx
	}
}

// NewWithClient is used by unit tests against local httptest servers.
func NewWithClient(client *http.Client) *Downloader {
	return &Downloader{
		httpClient: client,
		skipSSRF:   true,
	}
}

func (d *Downloader) Download(ctx context.Context, req Request) (Result, error) {
	if !d.skipSSRF {
		if _, err := d.validator.Validate(ctx, req.URL); err != nil {
			return Result{}, err
		}
	}
	if req.DestDir == "" || security.IsUNCOrDevicePath(req.DestDir) {
		return Result{}, errors.New("valid local destination directory is required")
	}
	if err := security.EnsurePrivateDir(req.DestDir); err != nil {
		return Result{}, err
	}

	conns := req.Connections
	if conns < 1 {
		conns = 1
	} else if conns > 16 {
		conns = 16
	}
	minSeg := req.MinSegmentSize
	if minSeg <= 0 {
		minSeg = defaultMinSegmentSize
	}

	var meta *Meta
	var reservedFile *os.File
	resuming := false
	metaPath := strings.TrimSpace(req.ResumeMetaPath)
	if metaPath != "" {
		if loaded, err := loadMeta(metaPath); err == nil && loaded.URL == req.URL && loaded.SupportsRanges && len(loaded.Segments) > 0 {
			if _, okErr := security.PathWithinRoot(req.DestDir, loaded.PartPath); okErr == nil {
				if _, okFinal := security.PathWithinRoot(req.DestDir, loaded.FinalPath); okFinal == nil {
					if _, statErr := os.Stat(loaded.PartPath); statErr == nil && loaded.TotalBytes <= maxDownloadBytes {
						meta = loaded
						conns = len(meta.Segments)
						resuming = true
					}
				}
			}
		}
	}

	if meta == nil {
		probed, filename, err := d.probe(ctx, req.URL, req.Referer, req.UserAgent, req.PreferredName)
		if err != nil {
			return Result{}, err
		}
		if probed.totalBytes > maxDownloadBytes {
			return Result{}, ErrFileTooLarge
		}
		finalPath, partPath, partFile, err := reserveUniquePartFile(req.DestDir, filename)
		if err != nil {
			return Result{}, err
		}
		reservedFile = partFile
		metaPath = finalPath + ".siphonmeta.json"

		if probed.supportsRanges && probed.totalBytes >= minSeg && conns > 1 {
			maxConns := int(probed.totalBytes / (minSeg / 2))
			if maxConns < 1 {
				maxConns = 1
			}
			if conns > maxConns {
				conns = maxConns
			}
			meta = &Meta{
				URL:            req.URL,
				FinalPath:      finalPath,
				PartPath:       partPath,
				TotalBytes:     probed.totalBytes,
				SupportsRanges: true,
				Segments:       buildSegments(probed.totalBytes, conns),
			}
		} else {
			conns = 1
			meta = &Meta{
				URL:            req.URL,
				FinalPath:      finalPath,
				PartPath:       partPath,
				TotalBytes:     probed.totalBytes,
				SupportsRanges: false,
				Segments:       nil,
			}
		}
	}

	if !meta.SupportsRanges {
		res, err := d.downloadSingle(ctx, req, meta, reservedFile)
		if err != nil {
			return Result{MetaPath: metaPath, FinalPath: meta.FinalPath, Filename: filepath.Base(meta.FinalPath)}, err
		}
		_ = os.Remove(metaPath)
		return res, nil
	}

	if err := saveMeta(metaPath, meta); err != nil {
		if reservedFile != nil {
			_ = reservedFile.Close()
			_ = os.Remove(meta.PartPath)
		}
		return Result{}, err
	}

	var file *os.File
	if reservedFile != nil {
		file = reservedFile
	} else {
		var err error
		file, err = os.OpenFile(meta.PartPath, os.O_RDWR, 0o600)
		if err != nil {
			return Result{}, err
		}
	}
	if meta.TotalBytes > maxDownloadBytes {
		_ = file.Close()
		return Result{}, ErrFileTooLarge
	}
	if meta.TotalBytes > 0 && !resuming {
		if st, stErr := file.Stat(); stErr == nil && st.Size() < meta.TotalBytes {
			if err := file.Truncate(meta.TotalBytes); err != nil {
				_ = file.Close()
				return Result{}, err
			}
		}
	}

	var downloaded atomic.Int64
	segOffsets := make([]atomic.Int64, len(meta.Segments))
	for i, seg := range meta.Segments {
		segOffsets[i].Store(seg.Offset)
		downloaded.Add(seg.Offset)
	}

	syncMetaOffsets := func() {
		for i := range meta.Segments {
			meta.Segments[i].Offset = segOffsets[i].Load()
		}
	}

	var metaMu sync.Mutex
	segCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	// Periodic progress reporter + dirty-checked checkpoint persistence.
	stopReport := make(chan struct{})
	var reportWG sync.WaitGroup
	reportWG.Add(1)
	go func() {
		defer reportWG.Done()
		ticker := time.NewTicker(350 * time.Millisecond)
		defer ticker.Stop()
		lastBytes := downloaded.Load()
		lastSavedBytes := lastBytes
		lastTime := time.Now()
		lastSaveTime := lastTime
		var smoothSpeed float64
		for {
			select {
			case <-stopReport:
				return
			case now := <-ticker.C:
				cur := downloaded.Load()
				dt := now.Sub(lastTime).Seconds()
				if dt > 0 {
					inst := float64(cur-lastBytes) / dt
					if smoothSpeed == 0 {
						smoothSpeed = inst
					} else {
						smoothSpeed = smoothSpeed*0.65 + inst*0.35
					}
					lastBytes = cur
					lastTime = now
				}
				var eta int64
				if smoothSpeed > 1 && meta.TotalBytes > cur {
					eta = int64(float64(meta.TotalBytes-cur) / smoothSpeed)
				}
				if req.OnProgress != nil {
					req.OnProgress(Progress{
						DownloadedBytes: cur,
						TotalBytes:      meta.TotalBytes,
						SpeedBytesPerS:  smoothSpeed,
						ETASeconds:      eta,
						Connections:     len(meta.Segments),
						Filename:        filepath.Base(meta.FinalPath),
					})
				}
				if cur != lastSavedBytes && now.Sub(lastSaveTime) >= 1500*time.Millisecond {
					metaMu.Lock()
					syncMetaOffsets()
					_ = saveMeta(metaPath, meta)
					metaMu.Unlock()
					lastSavedBytes = cur
					lastSaveTime = now
				}
			}
		}
	}()

	var firstErr error
	var errOnce sync.Once
	var wg sync.WaitGroup
	for idx := range meta.Segments {
		segIdx := idx
		wg.Add(1)
		go func() {
			defer wg.Done()
			if segErr := d.downloadSegment(segCtx, req, file, meta.Segments[segIdx], &segOffsets[segIdx], &downloaded, segIdx); segErr != nil {
				errOnce.Do(func() {
					firstErr = segErr
					cancel()
				})
			}
		}()
	}
	wg.Wait()
	close(stopReport)
	reportWG.Wait()

	metaMu.Lock()
	syncMetaOffsets()
	_ = saveMeta(metaPath, meta)
	metaMu.Unlock()

	if closeErr := file.Close(); closeErr != nil && firstErr == nil {
		firstErr = closeErr
	}
	if firstErr != nil {
		return Result{
			FinalPath:   meta.FinalPath,
			MetaPath:    metaPath,
			Filename:    filepath.Base(meta.FinalPath),
			TotalBytes:  meta.TotalBytes,
			Connections: len(meta.Segments),
		}, firstErr
	}

	finalPath, err := finalizePartFile(meta.PartPath, meta.FinalPath)
	if err != nil {
		return Result{}, err
	}
	meta.FinalPath = finalPath
	_ = os.Remove(metaPath)

	if req.OnProgress != nil {
		req.OnProgress(Progress{
			DownloadedBytes: meta.TotalBytes,
			TotalBytes:      meta.TotalBytes,
			Connections:     len(meta.Segments),
			Filename:        filepath.Base(meta.FinalPath),
		})
	}
	return Result{
		FinalPath:   meta.FinalPath,
		Filename:    filepath.Base(meta.FinalPath),
		TotalBytes:  meta.TotalBytes,
		Connections: len(meta.Segments),
	}, nil
}

func (d *Downloader) downloadSegment(
	ctx context.Context,
	req Request,
	file *os.File,
	seg Segment,
	segOffset *atomic.Int64,
	downloaded *atomic.Int64,
	idx int,
) error {
	start := seg.Start + segOffset.Load()
	end := seg.End

	if start > end {
		return nil
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodGet, req.URL, nil)
	if err != nil {
		return err
	}
	ua := strings.TrimSpace(req.UserAgent)
	if ua == "" {
		ua = userAgent
	}
	httpReq.Header.Set("User-Agent", security.SanitizeHeaderValue(ua))
	httpReq.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", start, end))
	if req.Referer != "" {
		httpReq.Header.Set("Referer", security.SanitizeHeaderValue(req.Referer))
	}

	resp, err := d.httpClient.Do(httpReq)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusPartialContent && resp.StatusCode != http.StatusOK {
		return fmt.Errorf("segment %d unexpected HTTP %d", idx, resp.StatusCode)
	}
	if resp.StatusCode == http.StatusOK && start != 0 {
		return fmt.Errorf("server ignored range request for segment %d", idx)
	}

	var reader io.Reader = resp.Body
	if req.Limiter != nil {
		reader = req.Limiter.WrapReader(ctx, reader)
	}

	bp := copyBufPool.Get().(*[]byte)
	defer copyBufPool.Put(bp)
	buf := *bp
	writePos := start
	remaining := end - start + 1
	for remaining > 0 {
		if err := ctx.Err(); err != nil {
			return err
		}
		chunk := len(buf)
		if int64(chunk) > remaining {
			chunk = int(remaining)
		}
		n, readErr := reader.Read(buf[:chunk])
		if n > 0 {
			if _, wErr := file.WriteAt(buf[:n], writePos); wErr != nil {
				return wErr
			}
			writePos += int64(n)
			remaining -= int64(n)
			downloaded.Add(int64(n))
			segOffset.Add(int64(n))
		}
		if readErr != nil {
			if errors.Is(readErr, io.EOF) {
				if remaining == 0 {
					return nil
				}
				return io.ErrUnexpectedEOF
			}
			return readErr
		}
	}
	return nil
}

func (d *Downloader) downloadSingle(ctx context.Context, req Request, meta *Meta, reservedFile *os.File) (Result, error) {
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodGet, req.URL, nil)
	if err != nil {
		if reservedFile != nil {
			_ = reservedFile.Close()
		}
		return Result{}, err
	}
	ua := strings.TrimSpace(req.UserAgent)
	if ua == "" {
		ua = userAgent
	}
	httpReq.Header.Set("User-Agent", security.SanitizeHeaderValue(ua))
	if req.Referer != "" {
		httpReq.Header.Set("Referer", security.SanitizeHeaderValue(req.Referer))
	}
	resp, err := d.httpClient.Do(httpReq)
	if err != nil {
		if reservedFile != nil {
			_ = reservedFile.Close()
		}
		return Result{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		if reservedFile != nil {
			_ = reservedFile.Close()
		}
		return Result{}, fmt.Errorf("unexpected HTTP status %d", resp.StatusCode)
	}
	if meta.TotalBytes <= 0 && resp.ContentLength > 0 {
		meta.TotalBytes = resp.ContentLength
	}
	if meta.TotalBytes > maxDownloadBytes {
		if reservedFile != nil {
			_ = reservedFile.Close()
		}
		return Result{}, ErrFileTooLarge
	}

	out := reservedFile
	if out == nil {
		out, err = os.OpenFile(meta.PartPath, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
		if err != nil {
			return Result{}, err
		}
	}

	maxAllowed := int64(maxDownloadBytes)
	if meta.TotalBytes > 0 && meta.TotalBytes < maxAllowed {
		maxAllowed = meta.TotalBytes
	}

	var reader io.Reader = resp.Body
	if req.Limiter != nil {
		reader = req.Limiter.WrapReader(ctx, reader)
	}

	bp := copyBufPool.Get().(*[]byte)
	defer copyBufPool.Put(bp)
	buf := *bp
	var total int64
	lastReport := time.Now()
	lastBytes := int64(0)
	for {
		if err := ctx.Err(); err != nil {
			_ = out.Close()
			return Result{}, err
		}
		n, readErr := reader.Read(buf)
		if n > 0 {
			if total+int64(n) > maxAllowed {
				_ = out.Close()
				_ = os.Remove(meta.PartPath)
				return Result{}, ErrFileTooLarge
			}
			if _, wErr := out.Write(buf[:n]); wErr != nil {
				_ = out.Close()
				return Result{}, wErr
			}
			total += int64(n)
			if req.OnProgress != nil && time.Since(lastReport) >= 300*time.Millisecond {
				dt := time.Since(lastReport).Seconds()
				speed := float64(total-lastBytes) / dt
				var eta int64
				if speed > 1 && meta.TotalBytes > total {
					eta = int64(float64(meta.TotalBytes-total) / speed)
				}
				req.OnProgress(Progress{
					DownloadedBytes: total,
					TotalBytes:      meta.TotalBytes,
					SpeedBytesPerS:  speed,
					ETASeconds:      eta,
					Connections:     1,
					Filename:        filepath.Base(meta.FinalPath),
				})
				lastReport = time.Now()
				lastBytes = total
			}
		}
		if readErr != nil {
			if errors.Is(readErr, io.EOF) {
				break
			}
			_ = out.Close()
			return Result{}, readErr
		}
	}
	if err := out.Close(); err != nil {
		return Result{}, err
	}
	finalPath, err := finalizePartFile(meta.PartPath, meta.FinalPath)
	if err != nil {
		return Result{}, err
	}
	meta.FinalPath = finalPath
	if meta.TotalBytes <= 0 {
		meta.TotalBytes = total
	}
	if req.OnProgress != nil {
		req.OnProgress(Progress{
			DownloadedBytes: total,
			TotalBytes:      meta.TotalBytes,
			Connections:     1,
			Filename:        filepath.Base(meta.FinalPath),
		})
	}
	return Result{
		FinalPath:   meta.FinalPath,
		Filename:    filepath.Base(meta.FinalPath),
		TotalBytes:  total,
		Connections: 1,
	}, nil
}

type probeInfo struct {
	totalBytes     int64
	supportsRanges bool
}

func (d *Downloader) probe(ctx context.Context, rawURL, referer, customUA, preferredName string) (probeInfo, string, error) {
	info := probeInfo{}
	var disposition, contentType string
	ua := strings.TrimSpace(customUA)
	if ua == "" {
		ua = userAgent
	}
	ua = security.SanitizeHeaderValue(ua)

	headReq, err := http.NewRequestWithContext(ctx, http.MethodHead, rawURL, nil)
	if err == nil {
		headReq.Header.Set("User-Agent", ua)
		if referer != "" {
			headReq.Header.Set("Referer", security.SanitizeHeaderValue(referer))
		}
		if resp, doErr := d.httpClient.Do(headReq); doErr == nil {
			_ = resp.Body.Close()
			if resp.StatusCode >= 200 && resp.StatusCode < 300 {
				if resp.ContentLength > 0 {
					info.totalBytes = resp.ContentLength
				}
				if strings.Contains(strings.ToLower(resp.Header.Get("Accept-Ranges")), "bytes") {
					info.supportsRanges = true
				}
				disposition = resp.Header.Get("Content-Disposition")
				contentType = resp.Header.Get("Content-Type")
			}
		}
	}

	// Some servers block HEAD or omit Accept-Ranges; probe with Range: bytes=0-0.
	if info.totalBytes <= 0 || !info.supportsRanges {
		getReq, gErr := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
		if gErr != nil {
			return info, "", gErr
		}
		getReq.Header.Set("User-Agent", ua)
		getReq.Header.Set("Range", "bytes=0-0")
		if referer != "" {
			getReq.Header.Set("Referer", security.SanitizeHeaderValue(referer))
		}
		resp, doErr := d.httpClient.Do(getReq)
		if doErr != nil {
			return info, "", doErr
		}
		_ = resp.Body.Close()
		if resp.StatusCode == http.StatusPartialContent {
			info.supportsRanges = true
			if total := parseContentRangeTotal(resp.Header.Get("Content-Range")); total > 0 {
				info.totalBytes = total
			}
		} else if resp.StatusCode >= 200 && resp.StatusCode < 300 {
			if resp.ContentLength > 0 && info.totalBytes <= 0 {
				info.totalBytes = resp.ContentLength
			}
		} else {
			return info, "", fmt.Errorf("probe failed with HTTP %d", resp.StatusCode)
		}
		if disposition == "" {
			disposition = resp.Header.Get("Content-Disposition")
		}
		if contentType == "" {
			contentType = resp.Header.Get("Content-Type")
		}
	}

	ctLower := strings.ToLower(contentType)
	if strings.Contains(ctLower, "application/vnd.yt-ump") {
		return info, "", ErrNonMediaStream
	}
	if (strings.Contains(ctLower, "text/html") || strings.Contains(ctLower, "application/xhtml+xml")) &&
		!strings.HasSuffix(strings.ToLower(strings.TrimSpace(preferredName)), ".html") &&
		!strings.HasSuffix(strings.ToLower(strings.TrimSpace(preferredName)), ".htm") {
		return info, "", ErrHTMLPage
	}

	filename := pickFilename(preferredName, disposition, rawURL, contentType)
	return info, filename, nil
}

func parseContentRangeTotal(header string) int64 {
	// Format: "bytes 0-0/12345"
	slash := strings.LastIndex(header, "/")
	if slash < 0 || slash+1 >= len(header) {
		return 0
	}
	totalStr := strings.TrimSpace(header[slash+1:])
	if totalStr == "*" {
		return 0
	}
	n, err := strconv.ParseInt(totalStr, 10, 64)
	if err != nil || n < 0 {
		return 0
	}
	return n
}

func buildSegments(total int64, count int) []Segment {
	segs := make([]Segment, 0, count)
	size := total / int64(count)
	var start int64
	for i := 0; i < count; i++ {
		end := start + size - 1
		if i == count-1 {
			end = total - 1
		}
		segs = append(segs, Segment{Start: start, End: end})
		start = end + 1
	}
	return segs
}

func pickFilename(preferred, disposition, rawURL, contentType string) string {
	candidate := strings.TrimSpace(preferred)
	if candidate == "" && disposition != "" {
		if _, params, err := mime.ParseMediaType(disposition); err == nil {
			if fn := strings.TrimSpace(params["filename"]); fn != "" {
				candidate = fn
			}
		}
	}
	if candidate == "" {
		if u, err := url.Parse(rawURL); err == nil {
			base := strings.TrimSpace(filepath.Base(u.Path))
			if base != "" && base != "." && base != "/" {
				candidate = base
			}
		}
	}
	if candidate == "" {
		candidate = "download"
	}

	ext := strings.TrimPrefix(filepath.Ext(candidate), ".")
	stem := strings.TrimSuffix(candidate, filepath.Ext(candidate))
	if ext == "" && contentType != "" {
		if mt, _, err := mime.ParseMediaType(contentType); err == nil {
			if exts, _ := mime.ExtensionsByType(mt); len(exts) > 0 {
				ext = strings.TrimPrefix(exts[0], ".")
			}
		}
	}
	return SanitizeDownloadFilename(stem, ext)
}

func SanitizeDownloadFilename(stem, ext string) string {
	clean := strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, stem)
	clean = invalidNameRe.ReplaceAllString(clean, " ")
	clean = multiSpaceRe.ReplaceAllString(strings.TrimSpace(clean), " ")
	clean = strings.Trim(clean, ". ")
	clean = filepath.Base(clean)
	if clean == "" || clean == "." || clean == ".." {
		clean = "download"
	}
	if _, isReserved := reservedNames[strings.ToUpper(clean)]; isReserved {
		clean = "_" + clean
	}
	runes := []rune(clean)
	if len(runes) > 120 {
		clean = strings.TrimSpace(string(runes[:120]))
	}

	safeExt := strings.ToLower(strings.Trim(strings.TrimSpace(ext), "."))
	if safeExt != "" {
		if _, allowed := safeDownloadExts[safeExt]; !allowed {
			safeExt = "bin"
		}
	}
	if safeExt == "" {
		return clean
	}
	return clean + "." + safeExt
}

func reserveUniquePartFile(dir, filename string) (finalPath, partPath string, file *os.File, err error) {
	base := filepath.Base(filename)
	ext := filepath.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	for i := 0; i < 1000; i++ {
		name := base
		if i > 0 {
			name = fmt.Sprintf("%s (%d)%s", stem, i, ext)
		}
		candFinal := filepath.Join(dir, name)
		if _, statErr := os.Stat(candFinal); !errors.Is(statErr, os.ErrNotExist) {
			continue
		}
		candPart := candFinal + ".siphonpart"
		f, openErr := os.OpenFile(candPart, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0o600)
		if openErr == nil {
			return candFinal, candPart, f, nil
		}
		if !errors.Is(openErr, os.ErrExist) {
			return "", "", nil, openErr
		}
	}
	candFinal := filepath.Join(dir, fmt.Sprintf("%s-%d%s", stem, time.Now().UnixNano(), ext))
	candPart := candFinal + ".siphonpart"
	f, openErr := os.OpenFile(candPart, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0o600)
	if openErr != nil {
		return "", "", nil, openErr
	}
	return candFinal, candPart, f, nil
}

func finalizePartFile(partPath, finalPath string) (string, error) {
	target := finalPath
	if _, err := os.Stat(target); !errors.Is(err, os.ErrNotExist) {
		dir := filepath.Dir(finalPath)
		base := filepath.Base(finalPath)
		ext := filepath.Ext(base)
		stem := strings.TrimSuffix(base, ext)
		found := ""
		for i := 1; i < 1000; i++ {
			cand := filepath.Join(dir, fmt.Sprintf("%s (%d)%s", stem, i, ext))
			if _, sErr := os.Stat(cand); errors.Is(sErr, os.ErrNotExist) {
				found = cand
				break
			}
		}
		if found == "" {
			found = filepath.Join(dir, fmt.Sprintf("%s-%d%s", stem, time.Now().UnixNano(), ext))
		}
		target = found
	}
	if err := os.Rename(partPath, target); err != nil {
		return "", err
	}
	return target, nil
}

func saveMeta(path string, meta *Meta) error {
	raw, err := json.Marshal(meta)
	if err != nil {
		return err
	}
	return security.WriteFileAtomicPrivate(path, raw)
}

func loadMeta(path string) (*Meta, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var m Meta
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, err
	}
	return &m, nil
}
