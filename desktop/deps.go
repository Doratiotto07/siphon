package main

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"time"
)

const (
	ytdlpLatestAPIURL  = "https://api.github.com/repos/yt-dlp/yt-dlp/releases/latest"
	gyanFFmpegAPIURL   = "https://api.github.com/repos/GyanD/codexffmpeg/releases/latest"
	ytdlpFFmpegAPIURL  = "https://api.github.com/repos/yt-dlp/FFmpeg-Builds/releases/tags/latest"
	nodeDistIndexURL   = "https://nodejs.org/dist/index.json"
	nodeDistBasePrefix = "https://nodejs.org/dist/"

	maxYTDLPBytes       = 120 << 20 // 120 MiB
	maxFFmpegZipBytes   = 300 << 20 // 300 MiB
	maxNodeZipBytes     = 150 << 20 // 150 MiB
	maxSingleBinarySize = 250 << 20 // 250 MiB extracted binary ceiling
	maxNodeIndexBytes   = 24 << 20  // 24 MiB
)

var (
	strictNodeVerRe  = regexp.MustCompile(`^v[0-9]{1,3}\.[0-9]{1,3}\.[0-9]{1,3}$`)
	allowedDepsHosts = map[string]bool{
		"github.com":                            true,
		"api.github.com":                        true,
		"objects.githubusercontent.com":         true,
		"release-assets.githubusercontent.com":  true,
		"github-releases.githubusercontent.com": true,
		"nodejs.org":                            true,
	}
)

type DepsProgress struct {
	Stage   string  `json:"stage"` // checking | downloading | verifying | extracting | path | done | error
	Tool    string  `json:"tool"`  // yt-dlp | ffmpeg | node | all
	Percent float64 `json:"percent"`
	Message string  `json:"message"`
	Error   string  `json:"error,omitempty"`
}

type ghDepsAsset struct {
	Name               string `json:"name"`
	Size               int64  `json:"size"`
	Digest             string `json:"digest"`
	BrowserDownloadURL string `json:"browser_download_url"`
}

type ghDepsRelease struct {
	TagName string        `json:"tag_name"`
	Assets  []ghDepsAsset `json:"assets"`
}

type nodeDistEntry struct {
	Version string   `json:"version"`
	LTS     any      `json:"lts"`
	Files   []string `json:"files"`
}

type depsManager struct {
	mu         sync.Mutex
	installing bool
	client     *http.Client
}

func newDepsManager() *depsManager {
	return &depsManager{
		client: newDepsHTTPClient(15 * time.Minute),
	}
}

func newDepsHTTPClient(timeout time.Duration) *http.Client {
	return &http.Client{
		Timeout: timeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 6 {
				return errors.New("too many redirects")
			}
			if _, err := validateDepsURL(req.URL.String()); err != nil {
				return err
			}
			return nil
		},
	}
}

func validateDepsURL(raw string) (*url.URL, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return nil, fmt.Errorf("invalid dependency URL: %w", err)
	}
	if !strings.EqualFold(u.Scheme, "https") {
		return nil, errors.New("only HTTPS dependency URLs are allowed")
	}
	host := strings.ToLower(u.Hostname())
	if !allowedDepsHosts[host] {
		return nil, fmt.Errorf("untrusted dependency host %q", host)
	}
	return u, nil
}

func parseGitHubDigestSHA256(digest string) string {
	d := strings.ToLower(strings.TrimSpace(digest))
	if !strings.HasPrefix(d, "sha256:") {
		return ""
	}
	h := strings.TrimPrefix(d, "sha256:")
	if len(h) != 64 {
		return ""
	}
	if _, err := hex.DecodeString(h); err != nil {
		return ""
	}
	return h
}

func (m *depsManager) IsInstalling() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.installing
}

type missingTools struct {
	ytdlp  bool
	ffmpeg bool
	node   bool
}

func (mt missingTools) any() bool {
	return mt.ytdlp || mt.ffmpeg || mt.node
}

func (m *depsManager) Install(
	ctx context.Context,
	binDir string,
	lang string,
	need missingTools,
	emit func(DepsProgress),
) error {
	if runtime.GOOS != "windows" {
		return errors.New(localizedMsg(lang,
			"Instalacao automatica disponivel apenas no Windows.",
			"Automatic dependency installation is currently available on Windows only.",
		))
	}
	if !need.any() {
		return nil
	}
	m.mu.Lock()
	if m.installing {
		m.mu.Unlock()
		return errors.New(localizedMsg(lang,
			"Instalacao das dependencias ja esta em andamento.",
			"Dependency installation is already in progress.",
		))
	}
	m.installing = true
	m.mu.Unlock()
	defer func() {
		m.mu.Lock()
		m.installing = false
		m.mu.Unlock()
	}()

	cleanDir := filepath.Clean(strings.TrimSpace(binDir))
	if cleanDir == "" || cleanDir == "." || isUNCOrDevicePath(cleanDir) {
		return errors.New("invalid managed bin directory")
	}
	if err := ensurePrivateDir(cleanDir); err != nil {
		return fmt.Errorf("create bin dir: %w", err)
	}

	report := func(stage, tool string, pct float64, msg string) {
		if emit != nil {
			emit(DepsProgress{Stage: stage, Tool: tool, Percent: pct, Message: msg})
		}
	}

	type step struct {
		name string
		fn   func(basePct, spanPct float64) error
	}
	var steps []step
	if need.ytdlp {
		steps = append(steps, step{
			name: "yt-dlp",
			fn: func(base, span float64) error {
				return m.installYTDLP(ctx, cleanDir, lang, base, span, report)
			},
		})
	}
	if need.ffmpeg {
		steps = append(steps, step{
			name: "ffmpeg",
			fn: func(base, span float64) error {
				return m.installFFmpeg(ctx, cleanDir, lang, base, span, report)
			},
		})
	}
	if need.node {
		steps = append(steps, step{
			name: "node",
			fn: func(base, span float64) error {
				return m.installNode(ctx, cleanDir, lang, base, span, report)
			},
		})
	}

	spanEach := 92.0 / float64(len(steps))
	for idx, st := range steps {
		basePct := float64(idx) * spanEach
		if err := st.fn(basePct, spanEach); err != nil {
			if emit != nil {
				emit(DepsProgress{
					Stage:   "error",
					Tool:    st.name,
					Percent: basePct,
					Message: localizedMsg(lang, "Falha ao instalar "+st.name+": "+err.Error(), "Failed to install "+st.name+": "+err.Error()),
					Error:   err.Error(),
				})
			}
			return err
		}
	}

	report("path", "all", 95, localizedMsg(lang,
		"Registrando yt-dlp, FFmpeg, FFprobe e Node no PATH do Windows...",
		"Adding yt-dlp, FFmpeg, FFprobe and Node to Windows user PATH...",
	))
	if err := ensureDirInUserPath(cleanDir); err != nil {
		// Non-fatal: Siphon still uses managed binDir directly even if registry is restricted.
		_ = err
	}

	report("done", "all", 100, localizedMsg(lang,
		"Motor completo instalado (yt-dlp, FFmpeg, FFprobe e Node.js prontos)!",
		"Full media engine ready (yt-dlp, FFmpeg, FFprobe and Node.js installed)!",
	))
	return nil
}

func (m *depsManager) fetchJSON(ctx context.Context, rawURL string, maxBytes int64, dst any) error {
	if _, err := validateDepsURL(rawURL); err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "Siphon-Desktop/"+appVersion)
	req.Header.Set("Accept", "application/json")
	resp, err := m.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %d from %s", resp.StatusCode, rawURL)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes))
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, dst)
}

func (m *depsManager) fetchText(ctx context.Context, rawURL string, maxBytes int64) (string, error) {
	if _, err := validateDepsURL(rawURL); err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "Siphon-Desktop/"+appVersion)
	resp, err := m.client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("HTTP %d from %s", resp.StatusCode, rawURL)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes))
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

func (m *depsManager) downloadVerifiedToTemp(
	ctx context.Context,
	rawURL, expectedSHA string,
	maxBytes int64,
	onPct func(frac float64),
) (string, error) {
	expected := strings.ToLower(strings.TrimSpace(expectedSHA))
	if len(expected) != 64 {
		return "", errors.New("missing SHA-256 checksum for downloaded dependency")
	}
	if _, err := validateDepsURL(rawURL); err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "Siphon-Desktop/"+appVersion)
	resp, err := m.client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("download failed with HTTP %d", resp.StatusCode)
	}
	if resp.ContentLength > maxBytes {
		return "", errors.New("remote dependency exceeds maximum allowed size")
	}

	tmp, err := os.CreateTemp("", "siphon-dep-*.tmp")
	if err != nil {
		return "", err
	}
	tmpPath := tmp.Name()
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
	}

	hasher := sha256.New()
	limited := io.LimitReader(resp.Body, maxBytes+1)
	buf := make([]byte, 64*1024)
	var written int64
	lastTick := time.Now()

	for {
		n, readErr := limited.Read(buf)
		if n > 0 {
			written += int64(n)
			if written > maxBytes {
				cleanup()
				return "", errors.New("downloaded file exceeded maximum allowed size")
			}
			if _, wErr := tmp.Write(buf[:n]); wErr != nil {
				cleanup()
				return "", wErr
			}
			_, _ = hasher.Write(buf[:n])
			if onPct != nil && resp.ContentLength > 0 && time.Since(lastTick) >= 180*time.Millisecond {
				onPct(float64(written) / float64(resp.ContentLength))
				lastTick = time.Now()
			}
		}
		if errors.Is(readErr, io.EOF) {
			break
		}
		if readErr != nil {
			cleanup()
			return "", readErr
		}
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return "", err
	}

	actual := strings.ToLower(hex.EncodeToString(hasher.Sum(nil)))
	if actual != expected {
		_ = os.Remove(tmpPath)
		return "", fmt.Errorf("SHA-256 verification failed (expected %s..., got %s...)", expected[:12], actual[:12])
	}
	if onPct != nil {
		onPct(1.0)
	}
	return tmpPath, nil
}

func (m *depsManager) installYTDLP(
	ctx context.Context,
	binDir, lang string,
	basePct, spanPct float64,
	report func(stage, tool string, pct float64, msg string),
) error {
	report("checking", "yt-dlp", basePct+spanPct*0.05, localizedMsg(lang,
		"Consultando ultima versao oficial do yt-dlp...",
		"Checking latest official yt-dlp release...",
	))
	var rel ghDepsRelease
	if err := m.fetchJSON(ctx, ytdlpLatestAPIURL, 2<<20, &rel); err != nil {
		return err
	}
	var binAsset, sumsAsset *ghDepsAsset
	for i := range rel.Assets {
		a := &rel.Assets[i]
		if a.Name == "yt-dlp.exe" {
			binAsset = a
		} else if a.Name == "SHA2-256SUMS" {
			sumsAsset = a
		}
	}
	if binAsset == nil || binAsset.BrowserDownloadURL == "" {
		return errors.New("yt-dlp.exe asset not found in latest release")
	}

	expectedSHA := parseGitHubDigestSHA256(binAsset.Digest)
	if expectedSHA == "" && sumsAsset != nil && sumsAsset.BrowserDownloadURL != "" {
		if text, err := m.fetchText(ctx, sumsAsset.BrowserDownloadURL, maxChecksumsBytes); err == nil {
			expectedSHA = parseSHA256Sums(text, "yt-dlp.exe")
		}
	}
	if expectedSHA == "" {
		return errors.New("could not retrieve official SHA-256 checksum for yt-dlp.exe")
	}

	report("downloading", "yt-dlp", basePct+spanPct*0.15, localizedMsg(lang,
		"Baixando yt-dlp "+rel.TagName+"...",
		"Downloading yt-dlp "+rel.TagName+"...",
	))
	tmpPath, err := m.downloadVerifiedToTemp(ctx, binAsset.BrowserDownloadURL, expectedSHA, maxYTDLPBytes, func(frac float64) {
		report("downloading", "yt-dlp", basePct+spanPct*(0.15+0.75*frac), localizedMsg(lang,
			fmt.Sprintf("Baixando yt-dlp %s (%.0f%%)...", rel.TagName, frac*100),
			fmt.Sprintf("Downloading yt-dlp %s (%.0f%%)...", rel.TagName, frac*100),
		))
	})
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmpPath) }()

	report("extracting", "yt-dlp", basePct+spanPct*0.95, localizedMsg(lang,
		"Instalando yt-dlp.exe...",
		"Installing yt-dlp.exe...",
	))
	return atomicInstallBinaryFromFile(tmpPath, binDir, "yt-dlp.exe")
}

func (m *depsManager) installFFmpeg(
	ctx context.Context,
	binDir, lang string,
	basePct, spanPct float64,
	report func(stage, tool string, pct float64, msg string),
) error {
	report("checking", "ffmpeg", basePct+spanPct*0.05, localizedMsg(lang,
		"Consultando ultima versao oficial do FFmpeg + FFprobe...",
		"Checking latest official FFmpeg + FFprobe release...",
	))

	zipURL, zipName, expectedSHA, err := m.resolveFFmpegAsset(ctx)
	if err != nil {
		return err
	}

	report("downloading", "ffmpeg", basePct+spanPct*0.12, localizedMsg(lang,
		"Baixando FFmpeg + FFprobe ("+zipName+")...",
		"Downloading FFmpeg + FFprobe ("+zipName+")...",
	))
	tmpZip, err := m.downloadVerifiedToTemp(ctx, zipURL, expectedSHA, maxFFmpegZipBytes, func(frac float64) {
		report("downloading", "ffmpeg", basePct+spanPct*(0.12+0.73*frac), localizedMsg(lang,
			fmt.Sprintf("Baixando FFmpeg + FFprobe (%.0f%%)...", frac*100),
			fmt.Sprintf("Downloading FFmpeg + FFprobe (%.0f%%)...", frac*100),
		))
	})
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmpZip) }()

	report("extracting", "ffmpeg", basePct+spanPct*0.90, localizedMsg(lang,
		"Extraindo ffmpeg.exe e ffprobe.exe (SHA-256 verificado)...",
		"Extracting ffmpeg.exe and ffprobe.exe (SHA-256 verified)...",
	))
	return extractNamedBinariesFromZip(tmpZip, binDir, []string{"ffmpeg.exe", "ffprobe.exe"})
}

func (m *depsManager) resolveFFmpegAsset(ctx context.Context) (zipURL, zipName, sha string, err error) {
	// Primary: GyanD/codexffmpeg essentials_build (smaller ~114 MB, static ffmpeg.exe + ffprobe.exe).
	var gyan ghDepsRelease
	if gErr := m.fetchJSON(ctx, gyanFFmpegAPIURL, 2<<20, &gyan); gErr == nil {
		for _, a := range gyan.Assets {
			low := strings.ToLower(a.Name)
			if strings.HasSuffix(low, "-essentials_build.zip") {
				if d := parseGitHubDigestSHA256(a.Digest); d != "" && a.BrowserDownloadURL != "" {
					return a.BrowserDownloadURL, a.Name, d, nil
				}
			}
		}
	}

	// Fallback: yt-dlp/FFmpeg-Builds win64-gpl + checksums.sha256.
	var ytff ghDepsRelease
	if yErr := m.fetchJSON(ctx, ytdlpFFmpegAPIURL, 2<<20, &ytff); yErr != nil {
		return "", "", "", fmt.Errorf("failed to resolve FFmpeg release: %w", yErr)
	}
	var target, sums *ghDepsAsset
	for i := range ytff.Assets {
		a := &ytff.Assets[i]
		if a.Name == "ffmpeg-master-latest-win64-gpl.zip" {
			target = a
		} else if a.Name == "checksums.sha256" {
			sums = a
		}
	}
	if target == nil || target.BrowserDownloadURL == "" {
		return "", "", "", errors.New("FFmpeg Windows x64 zip asset not found")
	}
	d := parseGitHubDigestSHA256(target.Digest)
	if d == "" && sums != nil && sums.BrowserDownloadURL != "" {
		if text, tErr := m.fetchText(ctx, sums.BrowserDownloadURL, maxChecksumsBytes); tErr == nil {
			d = parseSHA256Sums(text, target.Name)
		}
	}
	if d == "" {
		return "", "", "", errors.New("could not retrieve official SHA-256 checksum for FFmpeg")
	}
	return target.BrowserDownloadURL, target.Name, d, nil
}

func (m *depsManager) installNode(
	ctx context.Context,
	binDir, lang string,
	basePct, spanPct float64,
	report func(stage, tool string, pct float64, msg string),
) error {
	report("checking", "node", basePct+spanPct*0.05, localizedMsg(lang,
		"Consultando ultima versao LTS oficial do Node.js...",
		"Checking latest official Node.js LTS release...",
	))
	var dist []nodeDistEntry
	if err := m.fetchJSON(ctx, nodeDistIndexURL, maxNodeIndexBytes, &dist); err != nil {
		return err
	}
	nodeVer, err := pickLatestNodeLTSWin64(dist)
	if err != nil {
		return err
	}

	zipName := fmt.Sprintf("node-%s-win-x64.zip", nodeVer)
	sumsURL := nodeDistBasePrefix + nodeVer + "/SHASUMS256.txt"
	zipURL := nodeDistBasePrefix + nodeVer + "/" + zipName

	sumsText, err := m.fetchText(ctx, sumsURL, maxChecksumsBytes)
	if err != nil {
		return fmt.Errorf("fetch Node.js SHASUMS256: %w", err)
	}
	expectedSHA := parseSHA256Sums(sumsText, zipName)
	if expectedSHA == "" {
		return errors.New("could not find SHA-256 checksum for " + zipName)
	}

	report("downloading", "node", basePct+spanPct*0.15, localizedMsg(lang,
		"Baixando Node.js "+nodeVer+" LTS...",
		"Downloading Node.js "+nodeVer+" LTS...",
	))
	tmpZip, err := m.downloadVerifiedToTemp(ctx, zipURL, expectedSHA, maxNodeZipBytes, func(frac float64) {
		report("downloading", "node", basePct+spanPct*(0.15+0.70*frac), localizedMsg(lang,
			fmt.Sprintf("Baixando Node.js %s LTS (%.0f%%)...", nodeVer, frac*100),
			fmt.Sprintf("Downloading Node.js %s LTS (%.0f%%)...", nodeVer, frac*100),
		))
	})
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmpZip) }()

	report("extracting", "node", basePct+spanPct*0.92, localizedMsg(lang,
		"Extraindo node.exe (SHA-256 verificado)...",
		"Extracting node.exe (SHA-256 verified)...",
	))
	return extractNamedBinariesFromZip(tmpZip, binDir, []string{"node.exe"})
}

func pickLatestNodeLTSWin64(entries []nodeDistEntry) (string, error) {
	for _, e := range entries {
		ver := strings.TrimSpace(e.Version)
		if !strictNodeVerRe.MatchString(ver) {
			continue
		}
		isLTS := false
		switch v := e.LTS.(type) {
		case string:
			isLTS = strings.TrimSpace(v) != ""
		case bool:
			isLTS = v
		}
		if !isLTS {
			continue
		}
		for _, f := range e.Files {
			if f == "win-x64-zip" {
				return ver, nil
			}
		}
	}
	return "", errors.New("no official Node.js LTS win-x64 zip found")
}

func extractNamedBinariesFromZip(zipPath, destDir string, wanted []string) error {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return err
	}
	defer zr.Close()

	wantMap := make(map[string]string, len(wanted))
	for _, name := range wanted {
		wantMap[strings.ToLower(name)] = name
	}
	found := make(map[string]bool, len(wanted))

	root, err := os.OpenRoot(destDir)
	if err != nil {
		return err
	}
	defer root.Close()

	for _, f := range zr.File {
		if f.FileInfo().IsDir() || (f.Mode()&os.ModeSymlink) != 0 {
			continue
		}
		if strings.Contains(f.Name, "..") {
			continue
		}
		base := filepath.Base(strings.ReplaceAll(f.Name, "\\", "/"))
		canonical, ok := wantMap[strings.ToLower(base)]
		if !ok || found[canonical] {
			continue
		}
		if f.UncompressedSize64 > maxSingleBinarySize {
			return fmt.Errorf("%s exceeds maximum allowed binary size", canonical)
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		tmpName := canonical + ".tmp"
		dst, err := root.Create(tmpName)
		if err != nil {
			_ = rc.Close()
			return err
		}
		written, copyErr := io.CopyN(dst, rc, maxSingleBinarySize+1)
		_ = rc.Close()
		closeErr := dst.Close()
		if copyErr != nil && !errors.Is(copyErr, io.EOF) {
			_ = root.Remove(tmpName)
			return copyErr
		}
		if closeErr != nil {
			_ = root.Remove(tmpName)
			return closeErr
		}
		if written == 0 || written > maxSingleBinarySize {
			_ = root.Remove(tmpName)
			return fmt.Errorf("%s extracted with invalid size %d", canonical, written)
		}
		if err := replaceBinaryFile(filepath.Join(destDir, tmpName), filepath.Join(destDir, canonical)); err != nil {
			_ = root.Remove(tmpName)
			return err
		}
		found[canonical] = true
	}

	for _, name := range wanted {
		if !found[name] {
			return fmt.Errorf("expected binary %q not found inside archive", name)
		}
	}
	return nil
}

func atomicInstallBinaryFromFile(srcPath, destDir, targetName string) error {
	root, err := os.OpenRoot(destDir)
	if err != nil {
		return err
	}
	defer root.Close()

	src, err := os.Open(srcPath)
	if err != nil {
		return err
	}
	defer src.Close()

	tmpName := targetName + ".tmp"
	dst, err := root.Create(tmpName)
	if err != nil {
		return err
	}
	written, copyErr := io.CopyN(dst, src, maxSingleBinarySize+1)
	closeErr := dst.Close()
	if copyErr != nil && !errors.Is(copyErr, io.EOF) {
		_ = root.Remove(tmpName)
		return copyErr
	}
	if closeErr != nil {
		_ = root.Remove(tmpName)
		return closeErr
	}
	if written == 0 || written > maxSingleBinarySize {
		_ = root.Remove(tmpName)
		return fmt.Errorf("%s has invalid size %d", targetName, written)
	}
	if err := replaceBinaryFile(filepath.Join(destDir, tmpName), filepath.Join(destDir, targetName)); err != nil {
		_ = root.Remove(tmpName)
		return err
	}
	return nil
}

func replaceBinaryFile(tmpPath, finalPath string) error {
	_ = os.Chmod(tmpPath, 0o755)
	for attempt := 0; attempt < 5; attempt++ {
		_ = os.Remove(finalPath)
		if err := os.Rename(tmpPath, finalPath); err == nil {
			return nil
		}
		time.Sleep(150 * time.Millisecond)
	}
	return os.Rename(tmpPath, finalPath)
}
