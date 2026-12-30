package settings

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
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
	if err == nil && home != "" {
		return filepath.Join(home, "Downloads", "Siphon")
	}
	return filepath.Join(os.TempDir(), "Siphon-Downloads")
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
	if dir == "" || !filepath.IsAbs(dir) {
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
	if cfgDir, err := os.UserConfigDir(); err == nil && cfgDir != "" {
		return filepath.Join(cfgDir, "Siphon", "settings.json")
	}
	return filepath.Join(os.TempDir(), "Siphon", "settings.json")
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
	normalized := Normalize(next)
	if err := os.MkdirAll(filepath.Dir(st.path), 0o755); err != nil {
		return Settings{}, err
	}
	raw, err := json.MarshalIndent(normalized, "", "  ")
	if err != nil {
		return Settings{}, err
	}
	if err := os.WriteFile(st.path, raw, 0o644); err != nil {
		return Settings{}, err
	}
	st.mu.Lock()
	st.current = normalized
	st.mu.Unlock()
	cp := normalized
	cp.DisabledSites = append([]string{}, normalized.DisabledSites...)
	return cp, nil
}
