package throttle

import (
	"context"
	"io"
	"sync"
	"time"
)

// Limiter is a shared, dynamically adjustable token-bucket bandwidth limiter
// safe for concurrent downloads. A limit of 0 KB/s means unlimited throughput.
type Limiter struct {
	mu          sync.Mutex
	bytesPerSec float64
	tokens      float64
	lastRefill  time.Time
}

func NewLimiter(limitKBps int) *Limiter {
	l := &Limiter{
		lastRefill: time.Now(),
	}
	l.SetLimitKBps(limitKBps)
	return l
}

// SetLimitKBps updates the shared rate limit immediately for all active readers.
func (l *Limiter) SetLimitKBps(limitKBps int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if limitKBps <= 0 {
		l.bytesPerSec = 0
		l.tokens = 0
		l.lastRefill = time.Now()
		return
	}
	bps := float64(limitKBps) * 1024.0
	l.bytesPerSec = bps
	burst := maxBurst(bps)
	if l.tokens > burst {
		l.tokens = burst
	}
	if l.lastRefill.IsZero() {
		l.lastRefill = time.Now()
	}
}

// LimitKBps returns the current limit in KB/s (0 = unlimited).
func (l *Limiter) LimitKBps() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.bytesPerSec <= 0 {
		return 0
	}
	return int(l.bytesPerSec / 1024.0)
}

// Wait blocks until n bytes are permitted or ctx is canceled.
func (l *Limiter) Wait(ctx context.Context, n int) error {
	if l == nil || n <= 0 {
		return nil
	}
	remaining := float64(n)
	for remaining > 0 {
		if err := ctx.Err(); err != nil {
			return err
		}
		l.mu.Lock()
		bps := l.bytesPerSec
		if bps <= 0 {
			l.mu.Unlock()
			return nil
		}
		now := time.Now()
		elapsed := now.Sub(l.lastRefill).Seconds()
		if elapsed > 0 {
			l.tokens += elapsed * bps
			burst := maxBurst(bps)
			if l.tokens > burst {
				l.tokens = burst
			}
			l.lastRefill = now
		}

		if l.tokens >= 1 {
			take := remaining
			if take > l.tokens {
				take = l.tokens
			}
			l.tokens -= take
			remaining -= take
			if remaining <= 0 {
				l.mu.Unlock()
				return nil
			}
		}

		// Sleep only for the next chunk or up to 50ms so limit changes take effect quickly.
		need := remaining
		if maxChunk := maxBurst(bps); need > maxChunk {
			need = maxChunk
		}
		waitSec := need / bps
		waitDur := time.Duration(waitSec * float64(time.Second))
		if waitDur < 5*time.Millisecond {
			waitDur = 5 * time.Millisecond
		} else if waitDur > 50*time.Millisecond {
			waitDur = 50 * time.Millisecond
		}
		l.mu.Unlock()

		timer := time.NewTimer(waitDur)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
	return nil
}

// WrapReader returns an io.Reader governed by this limiter and ctx.
func (l *Limiter) WrapReader(ctx context.Context, r io.Reader) io.Reader {
	if l == nil {
		return r
	}
	return &limitedReader{
		ctx:     ctx,
		r:       r,
		limiter: l,
	}
}

func maxBurst(bps float64) float64 {
	// Quarter-second burst keeps throughput smooth without huge spikes.
	burst := bps * 0.25
	if burst < 16*1024 {
		burst = 16 * 1024
	}
	return burst
}

type limitedReader struct {
	ctx     context.Context
	r       io.Reader
	limiter *Limiter
}

func (lr *limitedReader) Read(p []byte) (int, error) {
	if err := lr.ctx.Err(); err != nil {
		return 0, err
	}
	maxRead := len(p)
	if kbps := lr.limiter.LimitKBps(); kbps > 0 {
		// Chunk reads when limited so progress updates stay smooth and cancel reacts fast.
		chunk := kbps * 1024 / 8
		if chunk < 8*1024 {
			chunk = 8 * 1024
		}
		if maxRead > chunk {
			maxRead = chunk
		}
	}
	n, err := lr.r.Read(p[:maxRead])
	if n > 0 {
		if waitErr := lr.limiter.Wait(lr.ctx, n); waitErr != nil {
			return n, waitErr
		}
	}
	return n, err
}
