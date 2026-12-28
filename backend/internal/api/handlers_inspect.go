package api

import (
	"encoding/json"
	"net/http"

	"github.com/vibexagencyoficial-bit/brave-video-downloader/internal/detector"
)

func (s *Server) handleInspect(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 2<<20) // 2 MiB max payload
	var req detector.InspectRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	if len(req.Candidates) > 100 {
		req.Candidates = req.Candidates[:100]
	}

	resp, err := s.detector.Inspect(r.Context(), req)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, resp)
}
