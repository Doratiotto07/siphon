package throttle

import (
	"bytes"
	"context"
	"io"
	"testing"
	"time"
)

func TestLimiterRateAndDynamicUpdate(t *testing.T) {
	lim := NewLimiter(256) // 256 KB/s
	data := make([]byte, 128*1024)
	start := time.Now()
	n, err := io.Copy(io.Discard, lim.WrapReader(context.Background(), bytes.NewReader(data)))
	if err != nil {
		t.Fatalf("copy failed: %v", err)
	}
	if n != int64(len(data)) {
		t.Fatalf("expected %d bytes, got %d", len(data), n)
	}
	elapsed := time.Since(start)
	// First burst allows up to 64 KB immediately, remaining 64 KB takes ~250ms.
	if elapsed < 150*time.Millisecond {
		t.Fatalf("expected rate limiting delay, finished in %v", elapsed)
	}

	// Switch to unlimited and ensure reads complete almost instantaneously.
	lim.SetLimitKBps(0)
	if lim.LimitKBps() != 0 {
		t.Fatalf("expected 0 KB/s, got %d", lim.LimitKBps())
	}
	start2 := time.Now()
	if _, err := io.Copy(io.Discard, lim.WrapReader(context.Background(), bytes.NewReader(data))); err != nil {
		t.Fatalf("unlimited copy failed: %v", err)
	}
	if time.Since(start2) > 100*time.Millisecond {
		t.Fatalf("expected unlimited copy to be fast, took %v", time.Since(start2))
	}
}

func TestLimiterRespectsContextCancel(t *testing.T) {
	lim := NewLimiter(16)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	if err := lim.Wait(ctx, 1024*1024); err == nil {
		t.Fatal("expected context deadline error")
	}
}
