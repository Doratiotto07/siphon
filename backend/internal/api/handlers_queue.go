package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/vibexagencyoficial-bit/brave-video-downloader/internal/queue"
)

func (s *Server) SetQueueService(q *queue.Service) {
	if q != nil {
		s.queue = q
	}
}

func (s *Server) handleGetQueue(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.queue.Snapshot())
}

func (s *Server) handleEnqueue(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	var req queue.EnqueueRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	// Never allow HTTP callers to choose arbitrary host filesystem directories.
	req.TargetDir = ""
	if req.Source == "" {
		req.Source = "extension"
	}
	// Resolve real captured MediaURL/AudioURL/Referer/UserAgent from detector cache
	// whenever the extension passes video_id (MediaURL is intentionally hidden from JSON).
	if vid := strings.TrimSpace(req.VideoID); vid != "" {
		v, ok := s.detector.Get(vid)
		if !ok {
			writeJSONError(w, http.StatusNotFound, "video expired or not found; reload media and try again")
			return
		}
		if v.DRMProtected {
			writeJSONError(w, http.StatusBadRequest, "DRM-protected streams cannot be downloaded")
			return
		}
		if v.MediaURL != "" {
			req.URL = v.MediaURL
		}
		if v.AudioURL != "" {
			req.AudioURL = v.AudioURL
		}
		if v.Referer != "" {
			req.Referer = v.Referer
		}
		if v.UserAgent != "" {
			req.UserAgent = v.UserAgent
		}
		if v.PageURL != "" {
			req.PageURL = v.PageURL
		}
		if strings.TrimSpace(req.Title) == "" && v.Title != "" {
			req.Title = v.Title
		}
		req.SourceType = v.SourceType
		if v.IsPlaylist {
			req.Kind = "playlist"
		} else if req.Kind == "" || req.Kind == "auto" {
			if v.IsAudioOnly {
				req.Kind = "audio"
			} else {
				req.Kind = "video"
			}
		}
	}
	item, err := s.queue.Enqueue(r.Context(), req)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusAccepted, item)
}

func (s *Server) handleQueuePause(w http.ResponseWriter, r *http.Request) {
	if err := s.queue.Pause(r.PathValue("id")); err != nil {
		if errors.Is(err, queue.ErrNotFound) {
			writeJSONError(w, http.StatusNotFound, err.Error())
			return
		}
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "paused"})
}

func (s *Server) handleQueueResume(w http.ResponseWriter, r *http.Request) {
	if err := s.queue.Resume(r.PathValue("id")); err != nil {
		if errors.Is(err, queue.ErrNotFound) {
			writeJSONError(w, http.StatusNotFound, err.Error())
			return
		}
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "queued"})
}

func (s *Server) handleQueueRetry(w http.ResponseWriter, r *http.Request) {
	if err := s.queue.Retry(r.PathValue("id")); err != nil {
		if errors.Is(err, queue.ErrNotFound) {
			writeJSONError(w, http.StatusNotFound, err.Error())
			return
		}
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "queued"})
}

func (s *Server) handleQueueRemove(w http.ResponseWriter, r *http.Request) {
	deleteFile := r.URL.Query().Get("delete_file") == "true"
	if err := s.queue.Remove(r.PathValue("id"), deleteFile); err != nil {
		if errors.Is(err, queue.ErrNotFound) {
			writeJSONError(w, http.StatusNotFound, err.Error())
			return
		}
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "removed"})
}

func (s *Server) handleQueuePauseAll(w http.ResponseWriter, _ *http.Request) {
	s.queue.PauseAll()
	writeJSON(w, http.StatusOK, map[string]string{"status": "paused"})
}

func (s *Server) handleQueueResumeAll(w http.ResponseWriter, _ *http.Request) {
	s.queue.ResumeAll()
	writeJSON(w, http.StatusOK, map[string]string{"status": "queued"})
}

func (s *Server) handleQueueClearCompleted(w http.ResponseWriter, _ *http.Request) {
	removed := s.queue.ClearCompleted()
	writeJSON(w, http.StatusOK, map[string]int{"removed": removed})
}

func (s *Server) handleQueueEvents(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeJSONError(w, http.StatusInternalServerError, "streaming not supported")
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")

	ch, unsub := s.queue.Subscribe()
	defer unsub()

	for {
		select {
		case <-r.Context().Done():
			return
		case snap, open := <-ch:
			if !open {
				return
			}
			raw, err := json.Marshal(snap)
			if err != nil {
				continue
			}
			_, _ = fmt.Fprintf(w, "data: %s\n\n", raw)
			flusher.Flush()
		}
	}
}
