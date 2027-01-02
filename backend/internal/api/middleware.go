package api

import (
	"crypto/subtle"
	"encoding/json"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
)

func (s *Server) withCORSAndAuth(next http.Handler) http.Handler {
	allowedPort := listenPortFromAddr(s.cfg.Addr)
	allowedExtID := strings.ToLower(strings.TrimSpace(os.Getenv("ALLOWED_EXTENSION_ID")))

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !isAllowedHost(r.Host) {
			writeJSONError(w, http.StatusForbidden, "host not allowed")
			return
		}

		origin := r.Header.Get("Origin")
		if origin != "" {
			if !isAllowedOriginFor(origin, allowedPort, allowedExtID) {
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
		w.Header().Set("Referrer-Policy", "no-referrer")
		next.ServeHTTP(w, r)
	})
}

func listenPortFromAddr(addr string) string {
	_, port, err := net.SplitHostPort(strings.TrimSpace(addr))
	if err != nil || port == "" || port == "0" {
		return "8787"
	}
	return port
}

func isAllowedHost(rawHost string) bool {
	h := strings.TrimSpace(rawHost)
	if h == "" {
		return false
	}
	host := h
	if parsedHost, _, err := net.SplitHostPort(h); err == nil {
		host = parsedHost
	} else if strings.HasPrefix(h, "[") && strings.HasSuffix(h, "]") {
		host = strings.TrimSuffix(strings.TrimPrefix(h, "["), "]")
	}
	host = strings.ToLower(strings.TrimRight(host, "."))
	return host == "127.0.0.1" || host == "localhost" || host == "::1"
}

func isAllowedOriginFor(origin, allowedPort, allowedExtID string) bool {
	parsed, err := url.Parse(origin)
	if err != nil || parsed.User != nil || parsed.Path != "" || parsed.RawQuery != "" || parsed.Fragment != "" {
		return false
	}
	scheme := strings.ToLower(parsed.Scheme)
	host := strings.ToLower(parsed.Hostname())
	if scheme == "chrome-extension" || scheme == "extension" {
		if host == "" {
			return false
		}
		if allowedExtID != "" && host != allowedExtID {
			return false
		}
		return true
	}
	if scheme == "http" && host == "127.0.0.1" {
		port := parsed.Port()
		if port == "" {
			return false
		}
		return port == allowedPort
	}
	return false
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeJSONError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}
