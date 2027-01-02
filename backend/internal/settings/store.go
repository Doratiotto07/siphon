package settings

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/vibexagencyoficial-bit/brave-video-downloader/internal/security"
)

type Settings struct {
	Language                string   `json:"language"` // "pt-BR" or "en"
	StartWithWindows        bool     `json:"startWithWindows"`
	StartMinimized          bool     `json:"startMinimized"`
	RunInBackground         bool     `json:"runInBackground"`
	NotifyOnComplete        bool     `json:"notifyOnComplete"`
	ExtensionEnabled        bool     `json:"extensionEnabled"`
	RouteExtensionToDesktop bool     `json:"routeExtensionToDesktop"`
	DisabledSites           []string `json:"disabledSites"`
	OverlayEnabled          bool     `json:"overlayEnabled"`
	OverlayVideo            bool     `json:"overlayVideo"`
	OverlayAudio            bool     `json:"overlayAudio"`
	OverlayImages           bool     `json:"overlayImages"`
	OverlayFeaturedImages   bool     `json:"overlayFeaturedImages"`
	DownloadDir             string   `json:"downloadDir"`
	OrganizeByType          bool     `json:"organizeByType"`
	MaxConcurrentDownloads  int      `json:"maxConcurrentDownloads"`
	ConnectionsPerDownload  int      `json:"connectionsPerDownload"`
	BandwidthLimitKBps      int      `json:"bandwidthLimitKBps"` // 0 = unlimited
	VideoEncoder            string   `json:"videoEncoder"`       // auto | nvenc | qsv | amf | cpu
	LastSeenVersion         string   `json:"lastSeenVersion,omitempty"`
	UpdatedAt               int64    `json:"updatedAt"`
}

func DefaultDownloadDir() string {
	home, err := os.UserHomeDir()
	if err == nil && strings.TrimSpace(home) != "" && !security.IsUNCOrDevicePath(home) {
		return filepath.Join(home, "Downloads", "Siphon")
	}
	if cacheDir, err := os.UserCacheDir(); err == nil && strings.TrimSpace(cacheDir) != "" && !security.IsUNCOrDevicePath(cacheDir) {
		return filepath.Join(cacheDir, "Siphon-Downloads")
	}
	if dir, err := os.MkdirTemp("", "siphon-downloads-*"); err == nil && dir != "" {
		_ = os.Chmod(dir, 0o700)
		return dir
	}
	return ""
}

func Default() Settings {
	return Settings{
		Language:                "pt-BR",
		StartWithWindows:        false,
		StartMinimized:          true,
		RunInBackground:         true,
		NotifyOnComplete:        true,
		ExtensionEnabled:        true,
		RouteExtensionToDesktop: true,
		DisabledSites:           []string{},
		OverlayEnabled:          true,
		OverlayVideo:            true,
		OverlayAudio:            true,
		OverlayImages:           true,
		OverlayFeaturedImages:   false,
		DownloadDir:             DefaultDownloadDir(),
		OrganizeByType:          true,
		MaxConcurrentDownloads:  3,
		ConnectionsPerDownload:  8,
		BandwidthLimitKBps:      0,
		VideoEncoder:            "auto",
	}
}

func Normalize(s Settings) Settings {
	lang := strings.ToLower(strings.TrimSpace(s.Language))
	if lang == "en" || strings.HasPrefix(lang, "en-") {
		s.Language = "en"
	} else {
		s.Language = "pt-BR"
	}
	seen := make(map[string]struct{}, len(s.DisabledSites))
	cleaned := make([]string, 0, len(s.DisabledSites))
	for _, raw := range s.DisabledSites {
		h := strings.ToLower(strings.TrimSpace(raw))
		if h == "" {
			continue
		}
		if _, dup := seen[h]; dup {
			continue
		}
		seen[h] = struct{}{}
		cleaned = append(cleaned, h)
	}
	s.DisabledSites = cleaned

	dir := strings.TrimSpace(s.DownloadDir)
	if dir == "" || !filepath.IsAbs(dir) || security.IsUNCOrDevicePath(dir) {
		dir = DefaultDownloadDir()
	}
	s.DownloadDir = filepath.Clean(dir)

	if s.MaxConcurrentDownloads < 1 {
		s.MaxConcurrentDownloads = 1
	} else if s.MaxConcurrentDownloads > 6 {
		s.MaxConcurrentDownloads = 6
	}

	if s.ConnectionsPerDownload < 1 {
		s.ConnectionsPerDownload = 1
	} else if s.ConnectionsPerDownload > 16 {
		s.ConnectionsPerDownload = 16
	}

	if s.BandwidthLimitKBps < 0 {
		s.BandwidthLimitKBps = 0
	} else if s.BandwidthLimitKBps > 10*1024*1024 {
		s.BandwidthLimitKBps = 10 * 1024 * 1024
	}

	switch strings.ToLower(strings.TrimSpace(s.VideoEncoder)) {
	case "nvenc", "qsv", "amf", "cpu":
		s.VideoEncoder = strings.ToLower(strings.TrimSpace(s.VideoEncoder))
	default:
		s.VideoEncoder = "auto"
	}

	s.LastSeenVersion = strings.TrimPrefix(strings.TrimSpace(s.LastSeenVersion), "v")

	return s
}

func DefaultPath() string {
	if cfgDir, err := os.UserConfigDir(); err == nil && strings.TrimSpace(cfgDir) != "" && !security.IsUNCOrDevicePath(cfgDir) {
		return filepath.Join(cfgDir, "Siphon", "settings.json")
	}
	if cacheDir, err := os.UserCacheDir(); err == nil && strings.TrimSpace(cacheDir) != "" && !security.IsUNCOrDevicePath(cacheDir) {
		return filepath.Join(cacheDir, "Siphon", "settings.json")
	}
	if dir, err := os.MkdirTemp("", "siphon-config-*"); err == nil && dir != "" {
		_ = os.Chmod(dir, 0o700)
		return filepath.Join(dir, "settings.json")
	}
	return ""
}

type Store struct {
	mu      sync.RWMutex
	path    string
	current Settings
}

func NewStore(path string) *Store {
	if strings.TrimSpace(path) == "" {
		path = DefaultPath()
	}
	st := &Store{
		path:    filepath.Clean(path),
		current: Default(),
	}
	st.load()
	return st
}

func (st *Store) load() {
	if st.path == "" || st.path == "." {
		return
	}
	if err := security.VerifyExistingFilePrivate(st.path); err != nil {
		return
	}
	data, err := os.ReadFile(st.path)
	if err != nil {
		return
	}
	// Seed defaults before unmarshaling so newly added boolean fields keep their defaults
	// when reading older settings.json files.
	loaded := Default()
	if err := json.Unmarshal(data, &loaded); err != nil {
		return
	}
	st.current = Normalize(loaded)
}

func (st *Store) Get() Settings {
	st.mu.RLock()
	defer st.mu.RUnlock()
	cp := st.current
	cp.DisabledSites = append([]string{}, st.current.DisabledSites...)
	return cp
}

func (st *Store) Save(next Settings) (Settings, error) {
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.saveLocked(next)
}

// Update atomically reads the current settings, transforms them with fn,
// persists the normalized result, and returns the saved copy.
func (st *Store) Update(fn func(Settings) (Settings, error)) (Settings, error) {
	st.mu.Lock()
	defer st.mu.Unlock()
	cp := st.current
	cp.DisabledSites = append([]string{}, st.current.DisabledSites...)
	next, err := fn(cp)
	if err != nil {
		return Settings{}, err
	}
	return st.saveLocked(next)
}

func (st *Store) saveLocked(next Settings) (Settings, error) {
	normalized := Normalize(next)
	raw, err := json.MarshalIndent(normalized, "", "  ")
	if err != nil {
		return Settings{}, err
	}
	if err := security.WriteFileAtomicPrivate(st.path, raw); err != nil {
		return Settings{}, err
	}
	st.current = normalized
	cp := normalized
	cp.DisabledSites = append([]string{}, normalized.DisabledSites...)
	return cp, nil
}
