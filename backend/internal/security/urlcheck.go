package security

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode"
)

var (
	ErrInvalidScheme    = errors.New("only http and https URLs are allowed")
	ErrInvalidPort      = errors.New("only ports 80 and 443 are allowed")
	ErrMissingHost      = errors.New("URL host is required")
	ErrUserInfo         = errors.New("URL userinfo is not allowed")
	ErrBlockedHost      = errors.New("host resolves to a blocked or internal address")
	ErrTooManyRedirects = errors.New("too many redirects")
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

	if port := parsed.Port(); port != "" && port != "80" && port != "443" {
		return nil, ErrInvalidPort
	}

	host := strings.TrimRight(strings.TrimSpace(parsed.Hostname()), ".")
	if host == "" {
		return nil, ErrMissingHost
	}

	lowerHost := strings.ToLower(host)
	if isBlockedHostname(lowerHost) {
		return nil, ErrBlockedHost
	}

	if addr, err := netip.ParseAddr(host); err == nil {
		if isBlockedIP(addr) {
			return nil, ErrBlockedHost
		}
		return parsed, nil
	}

	if v.resolver == nil {
		return nil, ErrBlockedHost
	}
	lookupCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	addrs, err := v.resolver.LookupNetIP(lookupCtx, "ip", host)
	if err != nil || len(addrs) == 0 {
		return nil, ErrBlockedHost
	}
	for _, addr := range addrs {
		if isBlockedIP(addr) {
			return nil, ErrBlockedHost
		}
	}

	return parsed, nil
}

func isBlockedHostname(lowerHost string) bool {
	return lowerHost == "" ||
		lowerHost == "localhost" ||
		strings.HasSuffix(lowerHost, ".localhost") ||
		strings.HasSuffix(lowerHost, ".local") ||
		strings.HasSuffix(lowerHost, ".internal") ||
		strings.HasSuffix(lowerHost, ".arpa")
}

var extraBlockedPrefixes = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),       // RFC 1122 "this network"
	netip.MustParsePrefix("100.64.0.0/10"),   // RFC 6598 CGNAT / shared address space
	netip.MustParsePrefix("192.0.0.0/24"),    // RFC 6890 IETF protocol assignments
	netip.MustParsePrefix("192.0.2.0/24"),    // RFC 5737 TEST-NET-1
	netip.MustParsePrefix("192.88.99.0/24"),  // RFC 3068 6to4 relay anycast
	netip.MustParsePrefix("198.18.0.0/15"),   // RFC 2544 benchmarking
	netip.MustParsePrefix("198.51.100.0/24"), // RFC 5737 TEST-NET-2
	netip.MustParsePrefix("203.0.113.0/24"),  // RFC 5737 TEST-NET-3
	netip.MustParsePrefix("240.0.0.0/4"),     // RFC 1112 reserved / broadcast (includes 255.255.255.255)
	netip.MustParsePrefix("100::/64"),        // RFC 6666 discard-only
	netip.MustParsePrefix("2001::/32"),       // RFC 4380 Teredo tunneling
	netip.MustParsePrefix("2001:10::/28"),    // RFC 4843 ORCHID
	netip.MustParsePrefix("2001:20::/28"),    // RFC 7343 ORCHIDv2
	netip.MustParsePrefix("2001:db8::/32"),   // RFC 3849 documentation
	netip.MustParsePrefix("64:ff9b:1::/48"),  // RFC 8215 local-use NAT64
}

var (
	nat64WellKnownPrefix = netip.MustParsePrefix("64:ff9b::/96")
	sixToFourPrefix      = netip.MustParsePrefix("2002::/16")
)

func isBlockedIP(addr netip.Addr) bool {
	if !addr.IsValid() {
		return true
	}
	unmapped := addr.Unmap()
	if unmapped.IsLoopback() ||
		unmapped.IsPrivate() ||
		unmapped.IsLinkLocalUnicast() ||
		unmapped.IsLinkLocalMulticast() ||
		unmapped.IsMulticast() ||
		unmapped.IsUnspecified() {
		return true
	}
	for _, pfx := range extraBlockedPrefixes {
		if pfx.Contains(unmapped) {
			return true
		}
	}
	if unmapped.Is6() {
		b := unmapped.As16()
		if nat64WellKnownPrefix.Contains(unmapped) {
			embedded := netip.AddrFrom4([4]byte{b[12], b[13], b[14], b[15]})
			if isBlockedIP(embedded) {
				return true
			}
		}
		if sixToFourPrefix.Contains(unmapped) {
			embedded := netip.AddrFrom4([4]byte{b[2], b[3], b[4], b[5]})
			if isBlockedIP(embedded) {
				return true
			}
		}
	}
	return false
}

// ResolvePublicIPs validates a hostname and returns only non-internal IP addresses.
// It fails closed on lookup errors or empty results so callers can pin dial targets.
func (v *URLValidator) ResolvePublicIPs(ctx context.Context, host string) ([]netip.Addr, error) {
	trimmed := strings.TrimRight(strings.TrimSpace(host), ".")
	if trimmed == "" {
		return nil, ErrMissingHost
	}
	lowerHost := strings.ToLower(trimmed)
	if isBlockedHostname(lowerHost) {
		return nil, ErrBlockedHost
	}
	if addr, err := netip.ParseAddr(trimmed); err == nil {
		if isBlockedIP(addr) {
			return nil, ErrBlockedHost
		}
		return []netip.Addr{addr}, nil
	}
	if v.resolver == nil {
		return nil, ErrBlockedHost
	}
	lookupCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	addrs, err := v.resolver.LookupNetIP(lookupCtx, "ip", trimmed)
	if err != nil || len(addrs) == 0 {
		return nil, ErrBlockedHost
	}
	publicAddrs := make([]netip.Addr, 0, len(addrs))
	for _, addr := range addrs {
		if isBlockedIP(addr) {
			return nil, ErrBlockedHost
		}
		publicAddrs = append(publicAddrs, addr)
	}
	return publicAddrs, nil
}

// NewSafeHTTPClient builds an HTTP client that blocks SSRF across DNS rebinding
// (by dialing only validated public IPs) and across HTTP redirects.
func (v *URLValidator) NewSafeHTTPClient(timeout time.Duration) *http.Client {
	dialer := &net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}
	transport := &http.Transport{
		Proxy:                 nil,
		TLSHandshakeTimeout:   10 * time.Second,
		ForceAttemptHTTP2:     true,
		ResponseHeaderTimeout: timeout,
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			host, port, err := net.SplitHostPort(addr)
			if err != nil {
				return nil, err
			}
			if port != "80" && port != "443" {
				return nil, ErrInvalidPort
			}
			ips, err := v.ResolvePublicIPs(ctx, host)
			if err != nil {
				return nil, err
			}
			var lastErr error
			for _, ip := range ips {
				conn, dialErr := dialer.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
				if dialErr == nil {
					return conn, nil
				}
				lastErr = dialErr
			}
			return nil, lastErr
		},
	}
	return &http.Client{
		Timeout:   timeout,
		Transport: transport,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return ErrTooManyRedirects
			}
			_, err := v.Validate(req.Context(), req.URL.String())
			return err
		},
	}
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
