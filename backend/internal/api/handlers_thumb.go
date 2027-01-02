package api

import (
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"

	"github.com/vibexagencyoficial-bit/brave-video-downloader/internal/security"
)

const maxThumbBytes = 5 << 20 // 5 MiB

func safeRasterThumbContentType(raw string) (string, bool) {
	base := strings.ToLower(strings.TrimSpace(strings.Split(raw, ";")[0]))
	switch base {
	case "image/jpeg", "image/jpg":
		return "image/jpeg", true
	case "image/png":
		return "image/png", true
	case "image/webp":
		return "image/webp", true
	case "image/gif":
		return "image/gif", true
	case "image/avif":
		return "image/avif", true
	case "image/svg+xml":
		return "", false
	default:
		return "image/jpeg", true
	}
}

func (s *Server) handleThumb(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	item, ok := s.detector.Get(id)
	if !ok {
		writeJSONError(w, http.StatusNotFound, "thumbnail not found")
		return
	}

	if item.LocalThumbPath != "" {
		if err := security.VerifyExistingFilePrivate(item.LocalThumbPath); err == nil {
			f, err := os.Open(item.LocalThumbPath)
			if err == nil {
				defer f.Close()
				w.Header().Set("Content-Type", "image/jpeg")
				w.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
				w.Header().Set("Cache-Control", "private, max-age=300")
				_, _ = copyPooled(w, io.LimitReader(f, maxThumbBytes))
				return
			}
		}
	}

	if item.RawThumbURL == "" {
		writeJSONError(w, http.StatusNotFound, "no thumbnail available")
		return
	}
	parsedThumb, err := s.validator.Validate(r.Context(), item.RawThumbURL)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "blocked thumbnail URL")
		return
	}
	safeScheme := "https"
	if strings.EqualFold(parsedThumb.Scheme, "http") {
		safeScheme = "http"
	}
	cleanThumbURL := &url.URL{
		Scheme:   safeScheme,
		Host:     parsedThumb.Host,
		Path:     parsedThumb.Path,
		RawPath:  parsedThumb.RawPath,
		RawQuery: parsedThumb.RawQuery,
	}

	req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, cleanThumbURL.String(), nil)
	if err != nil {
		writeJSONError(w, http.StatusBadGateway, "failed to create thumbnail request")
		return
	}
	if item.Referer != "" {
		req.Header.Set("Referer", item.Referer)
	}
	if item.UserAgent != "" {
		req.Header.Set("User-Agent", item.UserAgent)
	}

	resp, err := s.httpClient.Do(req)
	if err != nil {
		writeJSONError(w, http.StatusBadGateway, "failed to fetch thumbnail")
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		writeJSONError(w, http.StatusBadGateway, "upstream thumbnail unavailable")
		return
	}

	ct, allowed := safeRasterThumbContentType(resp.Header.Get("Content-Type"))
	if !allowed {
		writeJSONError(w, http.StatusUnsupportedMediaType, "SVG thumbnails are not permitted")
		return
	}
	w.Header().Set("Content-Type", ct)
	w.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
	w.Header().Set("Cache-Control", "private, max-age=300")
	_, _ = copyPooled(w, io.LimitReader(resp.Body, maxThumbBytes))
}
