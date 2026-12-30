package api

import (
	"crypto/subtle"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
)

func (s *Server) withCORSAndAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin != "" {
			if !isAllowedOrigin(origin) {
				writeJSONError(w, http.StatusForbidden, "origin not allowed")
				return
			}
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Vary", "Origin")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, X-Local-Token, X-Siphon-Client")
		}

		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}

		// Health check stays open for quick diagnostics without exposing sensitive data.
		if s.localToken != "" && r.URL.Path != "/api/v1/health" {
			got := r.Header.Get("X-Local-Token")
			if subtle.ConstantTimeCompare([]byte(got), []byte(s.localToken)) != 1 {
				writeJSONError(w, http.StatusUnauthorized, "invalid or missing X-Local-Token")
				return
			}
		}

		w.Header().Set("X-Content-Type-Options", "nosniff")
		next.ServeHTTP(w, r)
	})
}

func isAllowedOrigin(origin string) bool {
	if strings.HasPrefix(origin, "chrome-extension://") || strings.HasPrefix(origin, "extension://") {
		return true
	}
	parsed, err := url.Parse(origin)
	if err != nil || parsed.User != nil {
		return false
	}
	return strings.EqualFold(parsed.Scheme, "http") && parsed.Hostname() == "127.0.0.1"
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeJSONError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}
