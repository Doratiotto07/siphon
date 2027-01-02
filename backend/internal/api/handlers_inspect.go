package api

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/vibexagencyoficial-bit/brave-video-downloader/internal/detector"
)

const maxInspectCandidates = 30

func (s *Server) handleInspect(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 512<<10) // 512 KiB max payload
	var req detector.InspectRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	if len(req.Candidates) > maxInspectCandidates {
		req.Candidates = req.Candidates[:maxInspectCandidates]
	}

	select {
	case s.inspectSem <- struct{}{}:
		defer func() { <-s.inspectSem }()
	case <-r.Context().Done():
		writeJSONError(w, http.StatusRequestTimeout, "request cancelled")
		return
	default:
		writeJSONError(w, http.StatusTooManyRequests, "too many concurrent inspect requests")
		return
	}

	totalTimeout := s.cfg.InspectTimeout + 15*time.Second
	if totalTimeout < 20*time.Second {
		totalTimeout = 20 * time.Second
	}
	ctx, cancel := context.WithTimeout(r.Context(), totalTimeout)
	defer cancel()

	resp, err := s.detector.Inspect(ctx, req)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, resp)
}
