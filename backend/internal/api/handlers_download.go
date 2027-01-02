package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"

	"github.com/vibexagencyoficial-bit/brave-video-downloader/internal/downloader"
)

type createDownloadRequest struct {
	VideoID      string `json:"video_id"`
	Quality      string `json:"quality,omitempty"`
	AudioBitrate string `json:"audio_bitrate,omitempty"`
}

func (s *Server) handleCreateDownload(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	var req createDownloadRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	if req.VideoID == "" {
		writeJSONError(w, http.StatusBadRequest, "video_id is required")
		return
	}

	item, ok := s.detector.Get(req.VideoID)
	if !ok {
		writeJSONError(w, http.StatusNotFound, "video_id not found; reload the page first")
		return
	}
	if item.DRMProtected {
		writeJSONError(w, http.StatusUnprocessableEntity, "video is protected by DRM and cannot be downloaded")
		return
	}

	snap, err := s.downloader.Enqueue(item, req.Quality, req.AudioBitrate)
	if err != nil {
		if errors.Is(err, downloader.ErrTooManyJobs) {
			writeJSONError(w, http.StatusTooManyRequests, err.Error())
			return
		}
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusAccepted, snap)
}

func (s *Server) handleGetDownload(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	snap, ok := s.downloader.Get(id)
	if !ok {
		writeJSONError(w, http.StatusNotFound, "download job not found")
		return
	}
	writeJSON(w, http.StatusOK, snap)
}

func (s *Server) handleDownloadEvents(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeJSONError(w, http.StatusInternalServerError, "streaming unsupported")
		return
	}

	ch, current, unsub, err := s.downloader.Subscribe(id)
	if err != nil {
		writeJSONError(w, http.StatusNotFound, "download job not found")
		return
	}
	defer unsub()

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")

	sendSSE := func(snap downloader.JobSnapshot) bool {
		b, err := json.Marshal(snap)
		if err != nil {
			return false
		}
		if _, err := fmt.Fprintf(w, "data: %s\n\n", b); err != nil {
			return false
		}
		flusher.Flush()
		return true
	}

	if !sendSSE(current) {
		return
	}
	if isTerminalStage(current.Stage) {
		return
	}

	for {
		select {
		case <-r.Context().Done():
			return
		case snap, open := <-ch:
			if !open {
				return
			}
			if !sendSSE(snap) || isTerminalStage(snap.Stage) {
				return
			}
		}
	}
}

func (s *Server) handleDownloadFile(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	f, filename, size, cleanup, err := s.downloader.OpenFile(id)
	if err != nil {
		if errors.Is(err, downloader.ErrJobNotFound) {
			writeJSONError(w, http.StatusNotFound, "download job not found")
			return
		}
		if errors.Is(err, downloader.ErrFileNotReady) {
			writeJSONError(w, http.StatusConflict, "file is not ready yet")
			return
		}
		writeJSONError(w, http.StatusInternalServerError, "failed to open file")
		return
	}
	defer f.Close()
	defer cleanup()

	encodedName := url.PathEscape(filename)
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"; filename*=UTF-8''%s`, asciiFallback(filename), encodedName))
	if size > 0 {
		w.Header().Set("Content-Length", strconv.FormatInt(size, 10))
	}
	_, _ = copyPooled(w, f)
}

func (s *Server) handleCancelDownload(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if err := s.downloader.Cancel(id); err != nil {
		writeJSONError(w, http.StatusNotFound, "download job not found")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "cancelling"})
}

func isTerminalStage(stage string) bool {
	return stage == downloader.StageReady || stage == downloader.StageError || stage == downloader.StageCancelled
}

func asciiFallback(name string) string {
	out := make([]byte, 0, len(name))
	for i := 0; i < len(name); i++ {
		c := name[i]
		if c >= 32 && c < 127 && c != '"' && c != '\\' {
			out = append(out, c)
		} else {
			out = append(out, '_')
		}
	}
	if len(out) == 0 {
		return "video.mp4"
	}
	return string(out)
}
