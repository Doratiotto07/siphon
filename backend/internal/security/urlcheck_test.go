package security

import (
	"context"
	"errors"
	"net/http"
	"net/netip"
	"net/url"
	"path/filepath"
	"testing"
	"time"
)

type fakeResolver struct {
	addrs []netip.Addr
	err   error
}

func (f fakeResolver) LookupNetIP(_ context.Context, _, _ string) ([]netip.Addr, error) {
	if f.err != nil {
		return nil, f.err
	}
	return f.addrs, nil
}

func TestSafeHTTPClientBlocksRedirectAndLoopback(t *testing.T) {
	v := NewURLValidatorWithResolver(fakeResolver{
		addrs: []netip.Addr{netip.MustParseAddr("127.0.0.1")},
	})
	client := v.NewSafeHTTPClient(5 * time.Second)

	target, _ := url.Parse("http://169.254.169.254/latest/meta-data")
	if err := client.CheckRedirect(&http.Request{URL: target}, []*http.Request{{}}); err == nil {
		t.Fatal("expected redirect to link-local metadata IP to be blocked")
	}

	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "http://rebind.example.com/img.png", nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.Do(req); err == nil {
		t.Fatal("expected dial to DNS resolving to loopback IP to be blocked")
	}

	portReq, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "http://example.com:6379/secret", nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.Do(portReq); err == nil {
		t.Fatal("expected dial to non-HTTP port 6379 to be blocked")
	}
}

func TestURLValidator(t *testing.T) {
	v := NewURLValidatorWithResolver(fakeResolver{
		addrs: []netip.Addr{netip.MustParseAddr("93.184.216.34")},
	})

	allowed := []string{
		"https://example.com/watch?v=123",
		"http://cdn.example.org/video.mp4",
	}
	for _, raw := range allowed {
		if _, err := v.Validate(context.Background(), raw); err != nil {
			t.Fatalf("expected %q to be allowed, got error: %v", raw, err)
		}
	}

	blocked := []string{
		"",
		"file:///etc/passwd",
		"javascript:alert(1)",
		"data:text/html,hi",
		"http://127.0.0.1:8080/secret",
		"http://169.254.169.254/latest/meta-data",
		"http://10.0.0.5/internal",
		"http://localhost/admin",
		"https://user:pass@example.com/video",
	}
	for _, raw := range blocked {
		if _, err := v.Validate(context.Background(), raw); err == nil {
			t.Fatalf("expected %q to be blocked", raw)
		}
	}

	privateDNS := NewURLValidatorWithResolver(fakeResolver{
		addrs: []netip.Addr{netip.MustParseAddr("192.168.1.10")},
	})
	if _, err := privateDNS.Validate(context.Background(), "https://rebind.example.com/video"); err == nil {
		t.Fatal("expected DNS resolving to private IP to be blocked")
	}
}

func TestSanitizeFilename(t *testing.T) {
	tests := []struct {
		title string
		ext   string
		want  string
	}{
		{"Meu: Video / Teste?*", "mp4", "Meu Video Teste.mp4"},
		{"   ...   ", "mp4", "video.mp4"},
		{"Aula 01", "mkv", "Aula 01.mkv"},
		{"Hack", "exe", "Hack.mp4"},
	}
	for _, tc := range tests {
		got := SanitizeFilename(tc.title, tc.ext)
		if got != tc.want {
			t.Fatalf("SanitizeFilename(%q, %q) = %q, want %q", tc.title, tc.ext, got, tc.want)
		}
	}
}

func TestURLValidatorBlocksPortsDNSFailClosedAndSpecialIPs(t *testing.T) {
	publicV := NewURLValidatorWithResolver(fakeResolver{
		addrs: []netip.Addr{netip.MustParseAddr("93.184.216.34")},
	})
	for _, bad := range []string{
		"http://example.com:6379/secret",
		"https://example.com:8080/video.mp4",
		"http://localhost./admin",
		"https://1.0.0.127.in-addr.arpa/",
	} {
		if _, err := publicV.Validate(context.Background(), bad); err == nil {
			t.Fatalf("expected %q to be blocked by Validate", bad)
		}
	}

	// DNS failures and empty results must fail closed.
	errDNS := NewURLValidatorWithResolver(fakeResolver{err: errors.New("dns timeout")})
	if _, err := errDNS.Validate(context.Background(), "https://example.com/video"); err == nil {
		t.Fatal("expected DNS error to fail closed")
	}
	emptyDNS := NewURLValidatorWithResolver(fakeResolver{addrs: nil})
	if _, err := emptyDNS.Validate(context.Background(), "https://example.com/video"); err == nil {
		t.Fatal("expected empty DNS result to fail closed")
	}

	// Special IP ranges (CGNAT, NAT64-loopback, 6to4-loopback, reserved).
	for _, ip := range []string{
		"100.64.0.1",
		"0.0.0.1",
		"198.18.0.1",
		"240.0.0.1",
		"64:ff9b::7f00:1",
		"2002:7f00:0001::1",
		"2001:db8::1",
	} {
		v := NewURLValidatorWithResolver(fakeResolver{addrs: []netip.Addr{netip.MustParseAddr(ip)}})
		if _, err := v.Validate(context.Background(), "https://special.example.com/a"); err == nil {
			t.Fatalf("expected IP %s to be blocked", ip)
		}
	}
}

func TestPathSecurityHelpers(t *testing.T) {
	for _, p := range []string{`\\evil\share\a`, `//evil/share`, `\??\C:\Windows`} {
		if !IsUNCOrDevicePath(p) {
			t.Fatalf("expected IsUNCOrDevicePath(%q) == true", p)
		}
	}
	root := t.TempDir()
	inside := filepath.Join(root, "sub", "file.mp4")
	if _, err := PathWithinRoot(root, inside); err != nil {
		t.Fatalf("expected %q to be inside %q: %v", inside, root, err)
	}
	outside := filepath.Join(t.TempDir(), "escape.mp4")
	if _, err := PathWithinRoot(root, outside); err == nil {
		t.Fatalf("expected %q NOT to be inside %q", outside, root)
	}
}
