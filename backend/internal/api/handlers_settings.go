package api

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/vibexagencyoficial-bit/brave-video-downloader/internal/settings"
)

func (s *Server) handleGetSettings(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.settings.Get())
}

func (s *Server) handleUpdateSettings(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	cur := s.settings.Get()
	var patch map[string]json.RawMessage
	if err := json.NewDecoder(r.Body).Decode(&patch); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}

	applyString := func(key string, dst *string) {
		if raw, ok := patch[key]; ok {
			var v string
			if json.Unmarshal(raw, &v) == nil {
				*dst = v
			}
		}
	}
	applyBool := func(key string, dst *bool) {
		if raw, ok := patch[key]; ok {
			var v bool
			if json.Unmarshal(raw, &v) == nil {
				*dst = v
			}
		}
	}
	applyInt := func(key string, dst *int) {
		if raw, ok := patch[key]; ok {
			var v int
			if json.Unmarshal(raw, &v) == nil {
				*dst = v
			}
		}
	}

	applyString("language", &cur.Language)
	applyBool("startWithWindows", &cur.StartWithWindows)
	applyBool("startMinimized", &cur.StartMinimized)
	applyBool("runInBackground", &cur.RunInBackground)
	applyBool("notifyOnComplete", &cur.NotifyOnComplete)
	applyBool("extensionEnabled", &cur.ExtensionEnabled)
	applyBool("routeExtensionToDesktop", &cur.RouteExtensionToDesktop)
	applyBool("overlayEnabled", &cur.OverlayEnabled)
	applyBool("overlayVideo", &cur.OverlayVideo)
	applyBool("overlayAudio", &cur.OverlayAudio)
	applyBool("overlayImages", &cur.OverlayImages)
	applyBool("overlayFeaturedImages", &cur.OverlayFeaturedImages)
	applyString("downloadDir", &cur.DownloadDir)
	applyBool("organizeByType", &cur.OrganizeByType)
	applyInt("maxConcurrentDownloads", &cur.MaxConcurrentDownloads)
	applyInt("connectionsPerDownload", &cur.ConnectionsPerDownload)
	applyInt("bandwidthLimitKBps", &cur.BandwidthLimitKBps)
	applyString("videoEncoder", &cur.VideoEncoder)

	if raw, ok := patch["disabledSites"]; ok {
		var v []string
		if json.Unmarshal(raw, &v) == nil {
			cur.DisabledSites = v
		}
	}
	cur.UpdatedAt = time.Now().UnixMilli()

	saved, err := s.settings.Save(cur)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "failed to save settings")
		return
	}
	if s.onSettingsChanged != nil {
		s.onSettingsChanged(saved)
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) SetSettingsStore(store *settings.Store) {
	if store != nil {
		s.settings = store
	}
}

func (s *Server) SetOnSettingsChanged(fn func(settings.Settings)) {
	s.onSettingsChanged = fn
}

func (s *Server) ExtensionConnected() bool {
	s.extMu.RLock()
	last := s.lastExtSeen
	s.extMu.RUnlock()
	if last.IsZero() {
		return false
	}
	return time.Since(last) <= 60*time.Second
}

func (s *Server) LastExtensionSeenUnix() int64 {
	s.extMu.RLock()
	last := s.lastExtSeen
	s.extMu.RUnlock()
	if last.IsZero() {
		return 0
	}
	return last.UnixMilli()
}
