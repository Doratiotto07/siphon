package main

import (
	"bufio"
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
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	githubRepoSlug         = "Doratiotto07/siphon"
	githubLatestReleaseAPI = "https://api.github.com/repos/" + githubRepoSlug + "/releases/latest"
	githubTagReleasePrefix = "https://api.github.com/repos/" + githubRepoSlug + "/releases/tags/v"
	githubReleasesPageURL  = "https://github.com/" + githubRepoSlug + "/releases"
	maxInstallerBytes      = 512 << 20 // 512 MiB
	maxChecksumsBytes      = 1 << 20   // 1 MiB
	updateCacheTTL         = 15 * time.Minute
)

var (
	strictSemverRe      = regexp.MustCompile(`^[0-9]{1,4}\.[0-9]{1,4}\.[0-9]{1,4}$`)
	safeInstallerNameRe = regexp.MustCompile(`^[A-Za-z0-9._-]+\.exe$`)
	allowedReleaseHosts = map[string]bool{
		"github.com":                            true,
		"api.github.com":                        true,
		"objects.githubusercontent.com":         true,
		"release-assets.githubusercontent.com":  true,
		"github-releases.githubusercontent.com": true,
	}
)

type UpdateInfo struct {
	CurrentVersion  string `json:"currentVersion"`
	LatestVersion   string `json:"latestVersion"`
	UpdateAvailable bool   `json:"updateAvailable"`
	ReleaseTitle    string `json:"releaseTitle"`
	ReleaseNotes    string `json:"releaseNotes"`
	ReleaseURL      string `json:"releaseUrl"`
	PublishedAt     string `json:"publishedAt"`
	AssetName       string `json:"assetName"`
	AssetURL        string `json:"assetUrl"`
	AssetSize       int64  `json:"assetSize"`
	ChecksumsURL    string `json:"checksumsUrl"`
	CheckedAtMs     int64  `json:"checkedAtMs"`
	Error           string `json:"error,omitempty"`
}

type UpdateProgress struct {
	Stage           string  `json:"stage"` // checking | downloading | verifying | launching | done | error
	Percent         float64 `json:"percent"`
	DownloadedBytes int64   `json:"downloadedBytes"`
	TotalBytes      int64   `json:"totalBytes"`
	Message         string  `json:"message"`
}

type PostUpdateNotice struct {
	Show        bool   `json:"show"`
	Version     string `json:"version"`
	FromVersion string `json:"fromVersion"`
	Title       string `json:"title"`
	Notes       string `json:"notes"`
	ReleaseURL  string `json:"releaseUrl"`
	PublishedAt string `json:"publishedAt"`
}

type pendingUpdateRecord struct {
	FromVersion string `json:"fromVersion"`
	ToVersion   string `json:"toVersion"`
	Title       string `json:"title"`
	Notes       string `json:"notes"`
	ReleaseURL  string `json:"releaseUrl"`
	PublishedAt string `json:"publishedAt"`
	CreatedAtMs int64  `json:"createdAtMs"`
}

type ghReleaseAsset struct {
	Name               string `json:"name"`
	Size               int64  `json:"size"`
	BrowserDownloadURL string `json:"browser_download_url"`
}

type ghReleaseResponse struct {
	TagName     string           `json:"tag_name"`
	Name        string           `json:"name"`
	Body        string           `json:"body"`
	HTMLURL     string           `json:"html_url"`
	PublishedAt string           `json:"published_at"`
	Draft       bool             `json:"draft"`
	Prerelease  bool             `json:"prerelease"`
	Assets      []ghReleaseAsset `json:"assets"`
}

type updaterService struct {
	mu                sync.Mutex
	cached            UpdateInfo
	checkedAt         time.Time
	notifiedVersion   string
	installing        bool
	pendingFilePath   string
	latestAPIOverride string
}

func newUpdaterService() *updaterService {
	return &updaterService{
		cached: UpdateInfo{
			CurrentVersion: appVersion,
			LatestVersion:  appVersion,
			ReleaseURL:     githubReleasesPageURL,
		},
		pendingFilePath: defaultPendingUpdatePath(),
	}
}

var (
	fallbackPendingPathOnce sync.Once
	fallbackPendingPathVal  string
)

func defaultPendingUpdatePath() string {
	if cfgDir, err := os.UserConfigDir(); err == nil && cfgDir != "" {
		return filepath.Join(cfgDir, "Siphon", "pending-update.json")
	}
	if cacheDir, err := os.UserCacheDir(); err == nil && cacheDir != "" {
		return filepath.Join(cacheDir, "Siphon", "pending-update.json")
	}
	fallbackPendingPathOnce.Do(func() {
		if dir, err := os.MkdirTemp("", "siphon-state-*"); err == nil {
			_ = os.Chmod(dir, 0o700)
			fallbackPendingPathVal = filepath.Join(dir, "pending-update.json")
		}
	})
	return fallbackPendingPathVal
}

func normalizeVersion(v string) string {
	s := strings.TrimSpace(v)
	s = strings.TrimPrefix(s, "v")
	s = strings.TrimPrefix(s, "V")
	return s
}

// compareSemver compares two semantic versions (e.g. "1.2.0" vs "1.3.0").
// Returns 1 if a > b, -1 if a < b, 0 if equal.
func compareSemver(a, b string) int {
	pa, preA := splitVersionParts(a)
	pb, preB := splitVersionParts(b)
	for i := 0; i < 3; i++ {
		if pa[i] > pb[i] {
			return 1
		}
		if pa[i] < pb[i] {
			return -1
		}
	}
	if preA == "" && preB != "" {
		return 1
	}
	if preA != "" && preB == "" {
		return -1
	}
	if preA > preB {
		return 1
	}
	if preA < preB {
		return -1
	}
	return 0
}

func splitVersionParts(raw string) ([3]int, string) {
	var parts [3]int
	s := normalizeVersion(raw)
	if idx := strings.IndexByte(s, '+'); idx >= 0 {
		s = s[:idx]
	}
	pre := ""
	if idx := strings.IndexByte(s, '-'); idx >= 0 {
		pre = s[idx+1:]
		s = s[:idx]
	}
	segs := strings.Split(s, ".")
	for i := 0; i < 3 && i < len(segs); i++ {
		n, err := strconv.Atoi(strings.TrimSpace(segs[i]))
		if err == nil && n >= 0 {
			parts[i] = n
		}
	}
	return parts, pre
}

func isNewerVersion(latest, current string) bool {
	if normalizeVersion(latest) == "" {
		return false
	}
	return compareSemver(latest, current) > 0
}

func validateReleaseAssetURL(rawURL string) (*url.URL, error) {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return nil, fmt.Errorf("invalid release url: %w", err)
	}
	if !strings.EqualFold(u.Scheme, "https") {
		return nil, errors.New("only https release urls are allowed")
	}
	if u.User != nil {
		return nil, errors.New("credentials in release url are not allowed")
	}
	host := strings.ToLower(u.Hostname())
	if !allowedReleaseHosts[host] {
		return nil, fmt.Errorf("untrusted release host: %s", host)
	}
	return u, nil
}

func newGitHubHTTPClient(timeout time.Duration) *http.Client {
	return &http.Client{
		Timeout: timeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 6 {
				return errors.New("too many redirects")
			}
			if _, err := validateReleaseAssetURL(req.URL.String()); err != nil {
				return err
			}
			return nil
		},
	}
}

func selectInstallerAsset(assets []ghReleaseAsset) (installer ghReleaseAsset, checksumsURL string) {
	var fallbackAMD64 ghReleaseAsset
	var fallbackAnyExe ghReleaseAsset

	for _, a := range assets {
		lower := strings.ToLower(strings.TrimSpace(a.Name))
		if lower == "sha256sums.txt" {
			if _, err := validateReleaseAssetURL(a.BrowserDownloadURL); err == nil {
				checksumsURL = a.BrowserDownloadURL
			}
			continue
		}
		if !strings.HasSuffix(lower, ".exe") || !strings.Contains(lower, "setup") {
			continue
		}
		if _, err := validateReleaseAssetURL(a.BrowserDownloadURL); err != nil {
			continue
		}
		if strings.Contains(lower, "windows-x64") {
			installer = a
			continue
		}
		if strings.Contains(lower, "windows-amd64") && fallbackAMD64.Name == "" {
			fallbackAMD64 = a
			continue
		}
		if fallbackAnyExe.Name == "" {
			fallbackAnyExe = a
		}
	}

	if installer.Name == "" {
		if fallbackAMD64.Name != "" {
			installer = fallbackAMD64
		} else {
			installer = fallbackAnyExe
		}
	}
	return installer, checksumsURL
}

func parseSHA256Sums(content, targetName string) string {
	want := strings.ToLower(strings.TrimSpace(targetName))
	if want == "" {
		return ""
	}
	sc := bufio.NewScanner(strings.NewReader(content))
	for sc.Scan() {
		fields := strings.Fields(strings.TrimSpace(sc.Text()))
		if len(fields) < 2 {
			continue
		}
		hash := strings.ToLower(fields[0])
		name := strings.ToLower(strings.TrimPrefix(fields[1], "*"))
		if len(hash) != 64 {
			continue
		}
		if name == want || filepath.Base(name) == want {
			return hash
		}
	}
	return ""
}

func sanitizeInstallerFilename(name string) (string, error) {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" || strings.Contains(trimmed, "..") || strings.ContainsAny(trimmed, `/\`) {
		return "", fmt.Errorf("invalid installer asset name: %s", name)
	}
	base := filepath.Base(trimmed)
	if base != trimmed || !safeInstallerNameRe.MatchString(base) {
		return "", fmt.Errorf("invalid installer asset name: %s", name)
	}
	return base, nil
}

func (u *updaterService) GetCached() UpdateInfo {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.cached
}

func (u *updaterService) Check(ctx context.Context, force bool) UpdateInfo {
	u.mu.Lock()
	if !force && !u.checkedAt.IsZero() && time.Since(u.checkedAt) < updateCacheTTL && u.cached.Error == "" {
		cp := u.cached
		u.mu.Unlock()
		return cp
	}
	endpoint := githubLatestReleaseAPI
	if u.latestAPIOverride != "" {
		endpoint = u.latestAPIOverride
	}
	u.mu.Unlock()

	info := UpdateInfo{
		CurrentVersion: appVersion,
		LatestVersion:  appVersion,
		ReleaseURL:     githubReleasesPageURL,
		CheckedAtMs:    time.Now().UnixMilli(),
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		info.Error = err.Error()
		return info
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "Siphon-Desktop/"+appVersion)

	client := newGitHubHTTPClient(10 * time.Second)
	if u.latestAPIOverride != "" {
		// Allow local test server during unit tests only.
		client = &http.Client{Timeout: 5 * time.Second}
	}
	resp, err := client.Do(req)
	if err != nil {
		info.Error = err.Error()
		u.storeCache(info)
		return info
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		// No release published yet; treat cleanly as up-to-date.
		u.storeCache(info)
		return info
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		info.Error = fmt.Sprintf("github releases status %d", resp.StatusCode)
		u.storeCache(info)
		return info
	}

	var rel ghReleaseResponse
	if err := json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&rel); err != nil {
		info.Error = err.Error()
		u.storeCache(info)
		return info
	}

	latestVer := normalizeVersion(rel.TagName)
	if latestVer == "" {
		latestVer = appVersion
	}
	installerAsset, checksumsURL := selectInstallerAsset(rel.Assets)

	info.LatestVersion = latestVer
	info.UpdateAvailable = !rel.Draft && !rel.Prerelease && isNewerVersion(latestVer, appVersion)
	info.ReleaseTitle = strings.TrimSpace(rel.Name)
	if info.ReleaseTitle == "" {
		info.ReleaseTitle = "Siphon v" + latestVer
	}
	info.ReleaseNotes = strings.TrimSpace(rel.Body)
	if rel.HTMLURL != "" {
		if _, err := validateReleaseAssetURL(rel.HTMLURL); err == nil {
			info.ReleaseURL = rel.HTMLURL
		}
	}
	info.PublishedAt = strings.TrimSpace(rel.PublishedAt)
	info.AssetName = installerAsset.Name
	info.AssetURL = installerAsset.BrowserDownloadURL
	info.AssetSize = installerAsset.Size
	info.ChecksumsURL = checksumsURL

	u.storeCache(info)
	return info
}

func (u *updaterService) storeCache(info UpdateInfo) {
	u.mu.Lock()
	u.cached = info
	u.checkedAt = time.Now()
	u.mu.Unlock()
}

func (u *updaterService) markNotified(version string) bool {
	u.mu.Lock()
	defer u.mu.Unlock()
	v := normalizeVersion(version)
	if v == "" || u.notifiedVersion == v {
		return false
	}
	u.notifiedVersion = v
	return true
}

func (u *updaterService) fetchReleaseByVersion(ctx context.Context, version string) (*ghReleaseResponse, error) {
	clean := normalizeVersion(version)
	if !strictSemverRe.MatchString(clean) {
		return nil, errors.New("invalid semver tag")
	}
	endpoint := githubTagReleasePrefix + clean
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "Siphon-Desktop/"+appVersion)

	client := newGitHubHTTPClient(6 * time.Second)
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("release tag lookup status %d", resp.StatusCode)
	}
	var rel ghReleaseResponse
	if err := json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&rel); err != nil {
		return nil, err
	}
	return &rel, nil
}

func (u *updaterService) savePendingUpdate(rec pendingUpdateRecord) error {
	if strings.TrimSpace(u.pendingFilePath) == "" {
		return errors.New("pending update path unavailable")
	}
	raw, err := json.MarshalIndent(rec, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomicPrivate(u.pendingFilePath, raw)
}

func (u *updaterService) loadPendingUpdate() *pendingUpdateRecord {
	data, err := os.ReadFile(u.pendingFilePath)
	if err != nil {
		return nil
	}
	var rec pendingUpdateRecord
	if err := json.Unmarshal(data, &rec); err != nil {
		return nil
	}
	return &rec
}

func (u *updaterService) clearPendingUpdate() {
	_ = os.Remove(u.pendingFilePath)
}

func (u *updaterService) DownloadAndLaunch(ctx context.Context, lang string, onProgress func(UpdateProgress)) error {
	u.mu.Lock()
	if u.installing {
		u.mu.Unlock()
		return errors.New("update download already in progress")
	}
	u.installing = true
	u.mu.Unlock()
	defer func() {
		u.mu.Lock()
		u.installing = false
		u.mu.Unlock()
	}()

	emit := func(p UpdateProgress) {
		if onProgress != nil {
			onProgress(p)
		}
	}

	emit(UpdateProgress{
		Stage:   "checking",
		Percent: 0,
		Message: localizedMsg(lang, "Verificando nova versao no GitHub Releases...", "Checking latest GitHub Release..."),
	})

	info := u.Check(ctx, true)
	if info.Error != "" {
		return errors.New(info.Error)
	}
	if !info.UpdateAvailable {
		return errors.New(localizedMsg(lang, "Voce ja esta usando a versao mais recente.", "You are already on the latest version."))
	}
	if info.AssetURL == "" || info.AssetName == "" {
		return errors.New(localizedMsg(lang, "Instalador Windows (.exe) nao encontrado nesta release.", "Windows installer (.exe) not found in this release."))
	}

	safeName, err := sanitizeInstallerFilename(info.AssetName)
	if err != nil {
		return err
	}
	if _, err := validateReleaseAssetURL(info.AssetURL); err != nil {
		return err
	}

	client := newGitHubHTTPClient(10 * time.Minute)

	// Fail closed: require SHA256SUMS.txt checksum matching safeName before downloading or launching.
	if info.ChecksumsURL == "" {
		return errors.New(localizedMsg(lang,
			"Verificacao de integridade (SHA256SUMS.txt) obrigatoria nao encontrada nesta release.",
			"Required SHA-256 checksum manifest (SHA256SUMS.txt) not found in this release.",
		))
	}
	if _, err := validateReleaseAssetURL(info.ChecksumsURL); err != nil {
		return err
	}
	reqSum, err := http.NewRequestWithContext(ctx, http.MethodGet, info.ChecksumsURL, nil)
	if err != nil {
		return err
	}
	reqSum.Header.Set("User-Agent", "Siphon-Desktop/"+appVersion)
	respSum, err := client.Do(reqSum)
	if err != nil {
		return fmt.Errorf("failed to download SHA256SUMS.txt: %w", err)
	}
	rawSums, readSumsErr := io.ReadAll(io.LimitReader(respSum.Body, maxChecksumsBytes))
	sumStatus := respSum.StatusCode
	_ = respSum.Body.Close()
	if sumStatus != http.StatusOK || readSumsErr != nil {
		return errors.New(localizedMsg(lang,
			"Falha ao obter SHA256SUMS.txt da release; atualizacao cancelada por seguranca.",
			"Failed to fetch SHA256SUMS.txt from release; update aborted for safety.",
		))
	}
	expectedSHA := parseSHA256Sums(string(rawSums), safeName)
	if expectedSHA == "" {
		return errors.New(localizedMsg(lang,
			"Hash SHA-256 do instalador ausente em SHA256SUMS.txt; atualizacao cancelada.",
			"Installer SHA-256 checksum missing in SHA256SUMS.txt; update aborted.",
		))
	}

	emit(UpdateProgress{
		Stage:      "downloading",
		Percent:    2,
		TotalBytes: info.AssetSize,
		Message:    localizedMsg(lang, "Baixando instalador "+safeName+"...", "Downloading installer "+safeName+"..."),
	})

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, info.AssetURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "Siphon-Desktop/"+appVersion)
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("installer download status %d", resp.StatusCode)
	}

	totalBytes := resp.ContentLength
	if totalBytes <= 0 {
		totalBytes = info.AssetSize
	}

	// Stage installer inside a private randomized directory under the user's cache dir (never predictable os.TempDir()/Siphon-Update).
	var baseUpdatesDir string
	if cacheDir, cacheErr := os.UserCacheDir(); cacheErr == nil && cacheDir != "" {
		candidate := filepath.Join(cacheDir, "Siphon", "updates")
		if err := ensurePrivateDir(candidate); err == nil {
			baseUpdatesDir = candidate
		}
	}
	updateDir, err := os.MkdirTemp(baseUpdatesDir, "update-*")
	if err != nil {
		return err
	}
	_ = os.Chmod(updateDir, 0o700)
	if isSymlinkPath(updateDir) {
		return errors.New("update staging directory failed symlink safety check")
	}
	root, err := os.OpenRoot(updateDir)
	if err != nil {
		return err
	}
	defer root.Close()

	dst, err := root.OpenFile(safeName, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}

	hasher := sha256.New()
	limited := io.LimitReader(resp.Body, maxInstallerBytes+1)
	buf := make([]byte, 64*1024)
	var downloaded int64
	lastEmit := time.Now()

	for {
		n, readErr := limited.Read(buf)
		if n > 0 {
			downloaded += int64(n)
			if downloaded > maxInstallerBytes {
				_ = dst.Close()
				_ = root.Remove(safeName)
				return errors.New("installer exceeds maximum allowed size")
			}
			if _, err := dst.Write(buf[:n]); err != nil {
				_ = dst.Close()
				_ = root.Remove(safeName)
				return err
			}
			_, _ = hasher.Write(buf[:n])
			if time.Since(lastEmit) >= 120*time.Millisecond {
				pct := 0.0
				if totalBytes > 0 {
					pct = (float64(downloaded) / float64(totalBytes)) * 95.0
				}
				emit(UpdateProgress{
					Stage:           "downloading",
					Percent:         pct,
					DownloadedBytes: downloaded,
					TotalBytes:      totalBytes,
					Message:         localizedMsg(lang, "Baixando atualizacao...", "Downloading update..."),
				})
				lastEmit = time.Now()
			}
		}
		if errors.Is(readErr, io.EOF) {
			break
		}
		if readErr != nil {
			_ = dst.Close()
			_ = root.Remove(safeName)
			return readErr
		}
	}
	if err := dst.Close(); err != nil {
		_ = root.Remove(safeName)
		return err
	}

	emit(UpdateProgress{
		Stage:           "verifying",
		Percent:         97,
		DownloadedBytes: downloaded,
		TotalBytes:      totalBytes,
		Message:         localizedMsg(lang, "Verificando integridade SHA-256...", "Verifying SHA-256 integrity..."),
	})
	actualSHA := strings.ToLower(hex.EncodeToString(hasher.Sum(nil)))
	if actualSHA != expectedSHA {
		_ = root.Remove(safeName)
		return errors.New(localizedMsg(lang, "Falha na verificacao SHA-256 do instalador.", "Installer SHA-256 checksum verification failed."))
	}

	installerFullPath := filepath.Join(updateDir, safeName)
	// Re-verify the written file on disk right before launch to detect tampering/TOCTOU.
	if err := verifyFileSHA256(installerFullPath, expectedSHA); err != nil {
		_ = root.Remove(safeName)
		return errors.New(localizedMsg(lang, "Falha na reverificacao SHA-256 do instalador no disco.", "Installer on-disk SHA-256 re-verification failed."))
	}

	// Persist release changelog so the upgraded Siphon shows the "What's New" modal on next launch.
	_ = u.savePendingUpdate(pendingUpdateRecord{
		FromVersion: appVersion,
		ToVersion:   info.LatestVersion,
		Title:       info.ReleaseTitle,
		Notes:       info.ReleaseNotes,
		ReleaseURL:  info.ReleaseURL,
		PublishedAt: info.PublishedAt,
		CreatedAtMs: time.Now().UnixMilli(),
	})

	emit(UpdateProgress{
		Stage:           "launching",
		Percent:         100,
		DownloadedBytes: downloaded,
		TotalBytes:      totalBytes,
		Message:         localizedMsg(lang, "Abrindo instalador da atualizacao...", "Launching update installer..."),
	})

	if err := openFileInOS(installerFullPath); err != nil {
		return err
	}

	emit(UpdateProgress{
		Stage:           "done",
		Percent:         100,
		DownloadedBytes: downloaded,
		TotalBytes:      totalBytes,
		Message:         localizedMsg(lang, "Instalador iniciado! Conclua a instalacao para aplicar a atualizacao.", "Installer launched! Finish setup to apply the update."),
	})
	return nil
}

func defaultChangelogForVersion(version, lang string) string {
	if strings.EqualFold(lang, "en") {
		return strings.Join([]string{
			"### What's New in Siphon v" + version,
			"- **Comprehensive security hardening across Desktop, Go engine, Installer, and MV3 Extension:** strict loopback Host/CORS protection against DNS rebinding, fail-closed DNS/port SSRF validation, raster-only thumbnail & image verification (blocking SVG/HTML/HLS), and isolated extension settings sync",
			"- **Mandatory SHA-256 self-updater verification:** updates now require a valid `SHA256SUMS.txt` digest, stage into a private per-user directory, and re-verify on-disk SHA-256 before launching",
			"- **Safer local file handling & Windows binary resolution:** removed shared `%ProgramData%\\chocolatey\\bin` search path, blocked opening executable/script/UNC paths from Desktop, enforced safe download extensions & non-overwriting downloads, and added clean extension removal on uninstall",
			"- **Hardened browser extension (MV3):** closed Shadow DOM + `isTrusted` event checks, strict sender authorization on every background message handler, and SSRF-hardened image previews (reload the updated extension package to apply)",
			"- **Includes all v1.3.3 improvements:** automatic SHA-256 verified `yt-dlp`/`ffmpeg`/`ffprobe`/`node` engine setup and YouTube UMP/SABR 31-byte fix",
		}, "\n")
	}
	return strings.Join([]string{
		"### Novidades do Siphon v" + version,
		"- **Endurecimento completo de seguranca no Desktop, motor Go, Instalador e Extensao MV3:** protecao contra DNS rebinding (Host/CORS), validacao SSRF fail-closed (DNS e portas 80/443), validacao raster em miniaturas/imagens (bloqueando SVG/HTML/HLS) e isolamento das configuracoes do Desktop na API local",
		"- **Verificacao obrigatoria de SHA-256 no atualizador automatico:** atualizacoes agora exigem `SHA256SUMS.txt` valido, usam diretorio privado por usuario e reverificam o hash SHA-256 no disco antes de executar o instalador",
		"- **Protecao de arquivos locais e binarios no Windows:** removido caminho compartilhado `%ProgramData%\\chocolatey\\bin`, bloqueada abertura de executaveis/scripts/UNC pelo Desktop, extensoes seguras sem sobrescrita no acelerador e limpeza da extensao ao desinstalar",
		"- **Extensao do navegador (MV3) blindada:** Shadow DOM fechado (`closed`) + validacao `isTrusted`, autorizacao por remetente em todos os handlers do service worker e previa de imagens protegida contra SSRF (recarregue a extensao atualizada no navegador)",
		"- **Inclui todas as melhorias da v1.3.3:** instalacao automatica do motor (`yt-dlp`, `FFmpeg`, `FFprobe`, `Node.js`) com SHA-256 e correcao definitiva do YouTube 31 B",
	}, "\n")
}

func localizedMsg(lang, ptBR, en string) string {
	if strings.EqualFold(lang, "en") {
		return en
	}
	return ptBR
}
