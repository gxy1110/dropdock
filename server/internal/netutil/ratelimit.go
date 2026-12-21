package netutil

import (
	"context"
	"io"
	"sync"
	"time"
)

// BandwidthLimiter implements a dynamic token-bucket limiter (bytes/sec).
// Setting limit <= 0 disables rate limiting.
type BandwidthLimiter struct {
	mu       sync.Mutex
	limit    int64
	tokens   float64
	lastTime time.Time
}

func NewBandwidthLimiter(bytesPerSec int64) *BandwidthLimiter {
	return &BandwidthLimiter{
		limit:    bytesPerSec,
		tokens:   float64(bytesPerSec),
		lastTime: time.Now(),
	}
}

func (b *BandwidthLimiter) SetLimit(bytesPerSec int64) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.limit = bytesPerSec
	if bytesPerSec > 0 && b.tokens > float64(bytesPerSec) {
		b.tokens = float64(bytesPerSec)
	}
}

func (b *BandwidthLimiter) WaitN(ctx context.Context, n int) error {
	if b == nil || n <= 0 {
		return nil
	}
	for {
		b.mu.Lock()
		limit := b.limit
		if limit <= 0 {
			b.mu.Unlock()
			return nil
		}
		now := time.Now()
		elapsed := now.Sub(b.lastTime).Seconds()
		b.lastTime = now
		b.tokens += elapsed * float64(limit)
		maxBurst := float64(limit)
		if maxBurst < 64*1024 {
			maxBurst = 64 * 1024
		}
		if b.tokens > maxBurst {
			b.tokens = maxBurst
		}
		if b.tokens >= float64(n) {
			b.tokens -= float64(n)
			b.mu.Unlock()
			return nil
		}
		deficit := float64(n) - b.tokens
		b.tokens = 0
		waitDur := time.Duration(deficit / float64(limit) * float64(time.Second))
		if waitDur < 5*time.Millisecond {
			waitDur = 5 * time.Millisecond
		}
		b.mu.Unlock()

		timer := time.NewTimer(waitDur)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
}

type RateLimitedReader struct {
	ctx      context.Context
	r        io.Reader
	limiters []*BandwidthLimiter
}

func NewRateLimitedReader(ctx context.Context, r io.Reader, limiters ...*BandwidthLimiter) *RateLimitedReader {
	return &RateLimitedReader{
		ctx:      ctx,
		r:        r,
		limiters: limiters,
	}
}

func (rl *RateLimitedReader) Read(p []byte) (int, error) {
	// Cap single read chunk to 32KB so pacing stays smooth when limited
	buf := p
	if len(buf) > 32*1024 {
		buf = p[:32*1024]
	}
	n, err := rl.r.Read(buf)
	if n > 0 {
		for _, lim := range rl.limiters {
			if lim != nil {
				if werr := lim.WaitN(rl.ctx, n); werr != nil {
					return n, werr
				}
			}
		}
	}
	return n, err
}
