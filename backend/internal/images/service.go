package images

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/vibexagencyoficial-bit/brave-video-downloader/internal/procutil"
	"github.com/vibexagencyoficial-bit/brave-video-downloader/internal/security"
)

const (
	maxImageBytes     = 35 << 20 // 35 MiB
	maxPreparedImages = 100
)

var safeImageURLRe = regexp.MustCompile(`^https?://(?:[A-Za-z0-9.-]+|\[[0-9a-fA-F:]+\])(?::[0-9]{1,5})?(?:[/?][^\s\x00-\x1f\x7f]*)?$`)

var imageCopyBufPool = sync.Pool{
	New: func() any {
		b := make([]byte, 32*1024)
		return &b
	},
}

type PrepareRequest struct {
	URL         string `json:"url"`
	FallbackURL string `json:"fallback_url,omitempty"`
	Title       string `json:"title,omitempty"`
	Format      string `json:"format,omitempty"` // "original", "png", "jpg"
	Referer     string `json:"referer,omitempty"`
	UserAgent   string `json:"user_agent,omitempty"`
}

type PreparedImage struct {
	ID        string `json:"id"`
	Filename  string `json:"filename"`
	FileURL   string `json:"file_url"`
	SizeBytes int64  `json:"size_bytes"`
	MimeType  string `json:"mime_type"`
	SourceURL string `json:"source_url"`
	filePath  string
	dir       string
	createdAt time.Time
}

type Service struct {
	baseDir         string
	ffmpegBin       string
	validator       *security.URLValidator
	httpClient      *http.Client
	ttl             time.Duration
	allowTestClient bool

	mu    sync.RWMutex
	items map[string]PreparedImage
}

func NewService(tempDir, ffmpegBin string, validator *security.URLValidator, ttl time.Duration) *Service {
	baseDir := filepath.Join(tempDir, "images")
	_ = security.EnsurePrivateDir(baseDir)
	// Remove orphaned prepared-image directories left behind by previous runs.
	if entries, err := os.ReadDir(baseDir); err == nil {
		for _, e := range entries {
			_ = os.RemoveAll(filepath.Join(baseDir, e.Name()))
		}
	}
	if validator == nil {
		validator = security.NewURLValidator()
	}
	return &Service{
		baseDir:    baseDir,
		ffmpegBin:  ffmpegBin,
		validator:  validator,
		httpClient: validator.NewSafeHTTPClient(20 * time.Second),
		ttl:        ttl,
		items:      make(map[string]PreparedImage),
	}
}

// Shutdown removes all prepared-image temp directories on graceful exit.
func (s *Service) Shutdown() {
	s.mu.Lock()
	dirs := make([]string, 0, len(s.items))
	for id, item := range s.items {
		dirs = append(dirs, item.dir)
		delete(s.items, id)
	}
	s.mu.Unlock()
	for _, d := range dirs {
		_ = os.RemoveAll(d)
	}
}

func (s *Service) Prepare(ctx context.Context, req PrepareRequest) (PreparedImage, error) {
	primaryURL := strings.TrimSpace(req.URL)
	if primaryURL == "" {
		return PreparedImage{}, fmt.Errorf("image url is required")
	}

	candidates := []string{primaryURL}
	if fb := strings.TrimSpace(req.FallbackURL); fb != "" && fb != primaryURL {
		candidates = append(candidates, fb)
	}

	referer := sanitizeHTTPReferer(req.Referer)
	userAgent := security.SanitizeHeaderValue(req.UserAgent)

	id := newID()
	dir := filepath.Join(s.baseDir, id)
	if err := security.EnsurePrivateDir(dir); err != nil {
		return PreparedImage{}, err
	}
	tmpPath := filepath.Join(dir, "download.tmp")

	var written int64
	var mimeType string
	var usedURL string
	var lastErr error

	for _, candidate := range candidates {
		parsedURL, err := s.validator.Validate(ctx, candidate)
		if err != nil {
			lastErr = err
			continue
		}
		n, ct, err := s.fetchImageToFile(ctx, parsedURL, referer, userAgent, tmpPath)
		if err != nil {
			_ = os.Remove(tmpPath)
			lastErr = err
			continue
		}
		written = n
		mimeType = ct
		usedURL = parsedURL.String()
		break
	}
	if written == 0 {
		_ = os.RemoveAll(dir)
		if lastErr == nil {
			lastErr = fmt.Errorf("failed to download image")
		}
		return PreparedImage{}, lastErr
	}

	origExt := ExtFromMimeOrURL(mimeType, usedURL)
	rawName := rawFilenameForExt(origExt)
	rawPath := filepath.Join(dir, rawName)
	if err := os.Rename(tmpPath, rawPath); err != nil {
		_ = os.RemoveAll(dir)
		return PreparedImage{}, err
	}

	targetFmt := NormalizeFormat(req.Format)
	finalPath := rawPath
	finalExt := origExt
	finalMime := mimeType

	if (targetFmt == "png" || targetFmt == "jpg") && targetFmt != origExt && !(targetFmt == "jpg" && origExt == "jpeg") {
		if s.ffmpegBin == "" {
			_ = os.RemoveAll(dir)
			return PreparedImage{}, fmt.Errorf("ffmpeg indisponivel para conversao de imagem")
		}
		convName := convertedFilenameForFormat(targetFmt)
		convPath := filepath.Join(dir, convName)
		ffArgs := []string{"-y", "-loglevel", "error", "-protocol_whitelist", "file"}
		if origExt != "avif" {
			ffArgs = append(ffArgs, "-f", "image2")
		}
		ffArgs = append(ffArgs, "-i", rawPath, "-frames:v", "1", convPath)
		cmd := exec.CommandContext(ctx, s.ffmpegBin, ffArgs...)
		procutil.HideWindow(cmd)
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		if err := cmd.Run(); err != nil {
			_ = os.RemoveAll(dir)
			return PreparedImage{}, fmt.Errorf("falha ao converter imagem: %s", strings.TrimSpace(stderr.String()))
		}
		_ = os.Chmod(convPath, 0o600)
		_ = os.Remove(rawPath)
		finalPath = convPath
		finalExt = targetFmt
		if targetFmt == "png" {
			finalMime = "image/png"
		} else {
			finalMime = "image/jpeg"
		}
	}

	stat, err := os.Stat(finalPath)
	if err != nil {
		_ = os.RemoveAll(dir)
		return PreparedImage{}, err
	}

	title := strings.TrimSpace(req.Title)
	if title == "" {
		title = titleFromImageURL(usedURL)
	}
	filename := security.SanitizeFilename(title, finalExt)

	item := PreparedImage{
		ID:        id,
		Filename:  filename,
		FileURL:   "/api/v1/images/" + id + "/file",
		SizeBytes: stat.Size(),
		MimeType:  finalMime,
		SourceURL: usedURL,
		filePath:  finalPath,
		dir:       dir,
		createdAt: time.Now(),
	}

	var evictedDir string
	s.mu.Lock()
	s.items[id] = item
	if len(s.items) > maxPreparedImages {
		var oldestID string
		var oldestAt time.Time
		for curID, cur := range s.items {
			if curID == id {
				continue
			}
			if oldestID == "" || cur.createdAt.Before(oldestAt) {
				oldestID = curID
				oldestAt = cur.createdAt
			}
		}
		if oldestID != "" {
			evictedDir = s.items[oldestID].dir
			delete(s.items, oldestID)
		}
	}
	s.mu.Unlock()
	if evictedDir != "" {
		_ = os.RemoveAll(evictedDir)
	}
	return item, nil
}

func (s *Service) OpenFile(id string) (*os.File, PreparedImage, func(), error) {
	s.mu.Lock()
	item, ok := s.items[id]
	if !ok {
		s.mu.Unlock()
		return nil, PreparedImage{}, nil, fmt.Errorf("image not found")
	}
	if s.ttl > 0 && time.Since(item.createdAt) > s.ttl {
		delete(s.items, id)
		s.mu.Unlock()
		_ = os.RemoveAll(item.dir)
		return nil, PreparedImage{}, nil, fmt.Errorf("image expired")
	}
	s.mu.Unlock()

	if err := security.VerifyExistingFilePrivate(item.filePath); err != nil {
		return nil, PreparedImage{}, nil, fmt.Errorf("image path invalid")
	}
	f, err := os.Open(item.filePath)
	if err != nil {
		return nil, PreparedImage{}, nil, err
	}
	cleanup := func() {
		go func() {
			time.Sleep(30 * time.Second)
			_ = os.RemoveAll(item.dir)
		}()
	}
	return f, item, cleanup, nil
}

func (s *Service) CleanupExpired() {
	cutoff := time.Now().Add(-s.ttl)
	type expiredItem struct {
		id  string
		dir string
	}
	var expired []expiredItem
	s.mu.RLock()
	for id, item := range s.items {
		if item.createdAt.Before(cutoff) {
			expired = append(expired, expiredItem{id: id, dir: item.dir})
		}
	}
	s.mu.RUnlock()
	for _, e := range expired {
		if err := os.RemoveAll(e.dir); err == nil {
			s.mu.Lock()
			if cur, ok := s.items[e.id]; ok && cur.dir == e.dir {
				delete(s.items, e.id)
			}
			s.mu.Unlock()
		}
	}
}

func detectSafeRasterImage(head []byte) (string, bool) {
	if len(head) >= 3 && head[0] == 0xFF && head[1] == 0xD8 && head[2] == 0xFF {
		return "image/jpeg", true
	}
	if len(head) >= 8 && bytes.Equal(head[:8], []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}) {
		return "image/png", true
	}
	if len(head) >= 6 && (bytes.Equal(head[:6], []byte("GIF87a")) || bytes.Equal(head[:6], []byte("GIF89a"))) {
		return "image/gif", true
	}
	if len(head) >= 12 && bytes.Equal(head[:4], []byte("RIFF")) && bytes.Equal(head[8:12], []byte("WEBP")) {
		return "image/webp", true
	}
	if len(head) >= 12 && bytes.Equal(head[4:8], []byte("ftyp")) {
		brand := string(head[8:12])
		if brand == "avif" || brand == "avis" || brand == "mif1" || brand == "heic" || brand == "heix" {
			return "image/avif", true
		}
	}
	if len(head) >= 2 && head[0] == 'B' && head[1] == 'M' {
		return "image/bmp", true
	}
	return "", false
}

func sanitizeHTTPReferer(raw string) string {
	clean := security.SanitizeHeaderValue(raw)
	if clean == "" {
		return ""
	}
	u, err := url.Parse(clean)
	if err != nil {
		return ""
	}
	if !strings.EqualFold(u.Scheme, "http") && !strings.EqualFold(u.Scheme, "https") {
		return ""
	}
	if u.Host == "" {
		return ""
	}
	u.User = nil
	u.Fragment = ""
	return u.String()
}

func (s *Service) fetchImageToFile(ctx context.Context, target *url.URL, referer, userAgent, destPath string) (int64, string, error) {
	if target == nil {
		return 0, "", fmt.Errorf("image URL is required")
	}
	if s.validator != nil {
		validated, err := s.validator.Validate(ctx, target.String())
		if err != nil {
			return 0, "", err
		}
		target = validated
	} else if !s.allowTestClient {
		return 0, "", fmt.Errorf("SSRF URL validator is required")
	}

	safeScheme := "https"
	if strings.EqualFold(target.Scheme, "http") {
		safeScheme = "http"
	}
	cleanURL := &url.URL{
		Scheme:   safeScheme,
		Host:     target.Host,
		Path:     target.Path,
		RawPath:  target.RawPath,
		RawQuery: target.RawQuery,
	}
	requestURL := cleanURL.String()
	if !safeImageURLRe.MatchString(requestURL) {
		return 0, "", fmt.Errorf("invalid image URL")
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, requestURL, nil)
	if err != nil {
		return 0, "", err
	}
	if referer != "" {
		req.Header.Set("Referer", referer)
	}
	if userAgent != "" {
		req.Header.Set("User-Agent", userAgent)
	}
	req.Header.Set("Accept", "image/avif,image/webp,image/png,image/jpeg,image/*,*/*;q=0.8")

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return 0, "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		return 0, "", fmt.Errorf("upstream returned HTTP %d", resp.StatusCode)
	}
	if resp.ContentLength > maxImageBytes {
		return 0, "", fmt.Errorf("image exceeds maximum allowed size (35 MiB)")
	}

	ct := strings.ToLower(strings.TrimSpace(strings.Split(resp.Header.Get("Content-Type"), ";")[0]))
	if ct != "" && !strings.HasPrefix(ct, "image/") && ct != "application/octet-stream" {
		return 0, "", fmt.Errorf("URL did not return an image (Content-Type: %s)", ct)
	}
	if ct == "image/svg+xml" {
		return 0, "", fmt.Errorf("SVG images are not allowed")
	}

	limited := io.LimitReader(resp.Body, maxImageBytes+1)
	var head [512]byte
	headN, readErr := io.ReadFull(limited, head[:])
	if readErr != nil && readErr != io.EOF && readErr != io.ErrUnexpectedEOF {
		return 0, "", readErr
	}
	if headN == 0 {
		return 0, "", fmt.Errorf("empty image response")
	}
	detectedMime, ok := detectSafeRasterImage(head[:headN])
	if !ok {
		return 0, "", fmt.Errorf("response bytes do not match a supported raster image format")
	}
	ct = detectedMime

	out, err := os.OpenFile(destPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return 0, "", err
	}
	if _, err := out.Write(head[:headN]); err != nil {
		_ = out.Close()
		return 0, "", err
	}

	bp := imageCopyBufPool.Get().(*[]byte)
	copied, copyErr := io.CopyBuffer(out, limited, *bp)
	imageCopyBufPool.Put(bp)
	closeErr := out.Close()
	if copyErr != nil {
		return 0, "", copyErr
	}
	if closeErr != nil {
		return 0, "", closeErr
	}

	total := int64(headN) + copied
	if total > maxImageBytes {
		return 0, "", fmt.Errorf("image exceeds maximum allowed size (35 MiB)")
	}
	return total, ct, nil
}

func NormalizeFormat(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "png":
		return "png"
	case "jpg", "jpeg":
		return "jpg"
	default:
		return "original"
	}
}

func ExtFromMimeOrURL(mimeType, rawURL string) string {
	switch strings.ToLower(strings.TrimSpace(strings.Split(mimeType, ";")[0])) {
	case "image/png":
		return "png"
	case "image/webp":
		return "webp"
	case "image/gif":
		return "gif"
	case "image/avif":
		return "avif"
	case "image/jpeg", "image/jpg":
		return "jpg"
	}
	parsed, err := url.Parse(rawURL)
	if err == nil {
		switch strings.ToLower(strings.TrimPrefix(filepath.Ext(parsed.Path), ".")) {
		case "png":
			return "png"
		case "webp":
			return "webp"
		case "gif":
			return "gif"
		case "avif":
			return "avif"
		case "jpg", "jpeg":
			return "jpg"
		}
	}
	return "jpg"
}

func rawFilenameForExt(ext string) string {
	switch ext {
	case "png":
		return "raw.png"
	case "webp":
		return "raw.webp"
	case "gif":
		return "raw.gif"
	case "avif":
		return "raw.avif"
	default:
		return "raw.jpg"
	}
}

func convertedFilenameForFormat(targetFmt string) string {
	if targetFmt == "png" {
		return "converted.png"
	}
	return "converted.jpg"
}

func titleFromImageURL(rawURL string) string {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return "imagem"
	}
	base := filepath.Base(parsed.Path)
	base = strings.TrimSuffix(base, filepath.Ext(base))
	if base == "" || base == "." || base == "/" {
		return "imagem"
	}
	return base
}

func newID() string {
	var b [8]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}
