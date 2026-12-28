package security

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode"
)

var (
	ErrInvalidScheme = errors.New("only http and https URLs are allowed")
	ErrMissingHost   = errors.New("URL host is required")
	ErrUserInfo      = errors.New("URL userinfo is not allowed")
	ErrBlockedHost   = errors.New("host resolves to a blocked or internal address")
)

type Resolver interface {
	LookupNetIP(ctx context.Context, network, host string) ([]netip.Addr, error)
}

type URLValidator struct {
	resolver Resolver
}

func NewURLValidator() *URLValidator {
	return &URLValidator{resolver: net.DefaultResolver}
}

func NewURLValidatorWithResolver(r Resolver) *URLValidator {
	return &URLValidator{resolver: r}
}

func (v *URLValidator) Validate(ctx context.Context, raw string) (*url.URL, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, ErrMissingHost
	}
	parsed, err := url.Parse(trimmed)
	if err != nil {
		return nil, fmt.Errorf("invalid URL: %w", err)
	}

	scheme := strings.ToLower(parsed.Scheme)
	if scheme != "http" && scheme != "https" {
		return nil, ErrInvalidScheme
	}
	if parsed.User != nil {
		return nil, ErrUserInfo
	}

	host := strings.TrimSpace(parsed.Hostname())
	if host == "" {
		return nil, ErrMissingHost
	}

	lowerHost := strings.ToLower(host)
	if lowerHost == "localhost" || strings.HasSuffix(lowerHost, ".localhost") || strings.HasSuffix(lowerHost, ".local") || strings.HasSuffix(lowerHost, ".internal") {
		return nil, ErrBlockedHost
	}

	if addr, err := netip.ParseAddr(host); err == nil {
		if isBlockedIP(addr) {
			return nil, ErrBlockedHost
		}
		return parsed, nil
	}

	if v.resolver != nil {
		lookupCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
		defer cancel()
		addrs, err := v.resolver.LookupNetIP(lookupCtx, "ip", host)
		if err == nil {
			for _, addr := range addrs {
				if isBlockedIP(addr) {
					return nil, ErrBlockedHost
				}
			}
		}
	}

	return parsed, nil
}

func isBlockedIP(addr netip.Addr) bool {
	unmapped := addr.Unmap()
	return unmapped.IsLoopback() ||
		unmapped.IsPrivate() ||
		unmapped.IsLinkLocalUnicast() ||
		unmapped.IsLinkLocalMulticast() ||
		unmapped.IsMulticast() ||
		unmapped.IsUnspecified()
}

var (
	invalidFilenameRe = regexp.MustCompile(`[<>:"/\\|?*\x00-\x1f]+`)
	multiSpaceRe      = regexp.MustCompile(`\s+`)
)

func SanitizeFilename(title, ext string) string {
	clean := strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, title)
	clean = invalidFilenameRe.ReplaceAllString(clean, " ")
	clean = multiSpaceRe.ReplaceAllString(strings.TrimSpace(clean), " ")
	clean = strings.Trim(clean, ". ")
	if clean == "" {
		clean = "video"
	}

	runes := []rune(clean)
	if len(runes) > 100 {
		clean = strings.TrimSpace(string(runes[:100]))
	}

	safeExt := strings.ToLower(strings.Trim(strings.TrimSpace(ext), "."))
	switch safeExt {
	case "mp4", "mkv", "webm", "mov", "m4v", "m4a", "mp3", "wav", "opus", "flac", "zip", "jpg", "jpeg", "png", "webp", "gif", "avif":
	default:
		safeExt = "mp4"
	}
	return filepath.Base(clean) + "." + safeExt
}

// SanitizeHeaderValue removes CR/LF characters to prevent header injection.
func SanitizeHeaderValue(v string) string {
	v = strings.ReplaceAll(v, "\r", "")
	v = strings.ReplaceAll(v, "\n", "")
	return strings.TrimSpace(v)
}
