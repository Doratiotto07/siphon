package security

import (
	"context"
	"net/http"
	"net/netip"
	"net/url"
	"testing"
	"time"
)

type fakeResolver struct {
	addrs []netip.Addr
}

func (f fakeResolver) LookupNetIP(_ context.Context, _, _ string) ([]netip.Addr, error) {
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
