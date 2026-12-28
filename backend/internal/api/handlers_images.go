package api

import (
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strconv"

	"github.com/vibexagencyoficial-bit/brave-video-downloader/internal/images"
)

func (s *Server) handlePrepareImage(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 128<<10)
	var req images.PrepareRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}

	item, err := s.images.Prepare(r.Context(), req)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, item)
}

func (s *Server) handleDownloadImageFile(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	f, item, cleanup, err := s.images.OpenFile(id)
	if err != nil {
		writeJSONError(w, http.StatusNotFound, "image file not found")
		return
	}
	defer f.Close()
	defer cleanup()

	encodedName := url.PathEscape(item.Filename)
	w.Header().Set("Content-Type", item.MimeType)
	w.Header().Set("Content-Disposition", `attachment; filename="`+asciiFallback(item.Filename)+`"; filename*=UTF-8''`+encodedName)
	if item.SizeBytes > 0 {
		w.Header().Set("Content-Length", strconv.FormatInt(item.SizeBytes, 10))
	}
	_, _ = io.Copy(w, f)
}
