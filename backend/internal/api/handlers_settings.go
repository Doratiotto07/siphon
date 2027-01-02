package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/vibexagencyoficial-bit/brave-video-downloader/internal/settings"
)

var errStaleSettingsVersion = errors.New("stale settings snapshot")

func (s *Server) handleGetSettings(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.settings.Get())
}

// handleUpdateSettings restricts HTTP writes to extension-owned fields only.
// Desktop-only settings (startWithWindows, runInBackground, startMinimized, downloadDir,
// bandwidth/concurrency limits, videoEncoder, notifyOnComplete, organizeByType) are exclusively
// mutated through the trusted desktop Wails IPC.
func (s *Server) handleUpdateSettings(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	var patch map[string]json.RawMessage
	if err := json.NewDecoder(r.Body).Decode(&patch); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}

	var baseUpdatedAt int64
	hasBaseVersion := false
	if raw, ok := patch["baseUpdatedAt"]; ok {
		if json.Unmarshal(raw, &baseUpdatedAt) == nil {
			hasBaseVersion = true
		}
	}

	saved, err := s.settings.Update(func(cur settings.Settings) (settings.Settings, error) {
		if hasBaseVersion && cur.UpdatedAt > 0 && baseUpdatedAt < cur.UpdatedAt {
			return settings.Settings{}, errStaleSettingsVersion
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

		applyString("language", &cur.Language)
		applyBool("extensionEnabled", &cur.ExtensionEnabled)
		applyBool("routeExtensionToDesktop", &cur.RouteExtensionToDesktop)
		applyBool("overlayEnabled", &cur.OverlayEnabled)
		applyBool("overlayVideo", &cur.OverlayVideo)
		applyBool("overlayAudio", &cur.OverlayAudio)
		applyBool("overlayImages", &cur.OverlayImages)
		applyBool("overlayFeaturedImages", &cur.OverlayFeaturedImages)

		if raw, ok := patch["disabledSites"]; ok {
			var v []string
			if json.Unmarshal(raw, &v) == nil {
				if len(v) > 200 {
					v = v[:200]
				}
				cur.DisabledSites = v
			}
		}
		now := time.Now().UnixMilli()
		if now <= cur.UpdatedAt {
			now = cur.UpdatedAt + 1
		}
		cur.UpdatedAt = now
		return cur, nil
	})
	if err != nil {
		if errors.Is(err, errStaleSettingsVersion) {
			writeJSON(w, http.StatusConflict, map[string]any{
				"error":    "stale settings version",
				"settings": s.settings.Get(),
			})
			return
		}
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
