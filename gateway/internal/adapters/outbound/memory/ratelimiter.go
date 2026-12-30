package memory

import (
	"context"
	"sync"
	"time"
)

// bucket is the token bucket of one key
type bucket struct {
	tokens float64
	last   time.Time
}

// RateLimiter is an in-memory token bucket limiter, one bucket per key.
// It is safe for concurrent use. Each process has its own buckets, so with N
// replicas the effective limit is N times higher (use a shared store then).
type RateLimiter struct {
	mu      sync.Mutex
	rate    float64 // tokens added per second
	burst   float64 // bucket capacity
	buckets map[string]*bucket
}

// NewRateLimiter returns a limiter that allows rate requests per second per key,
// with bursts of up to burst requests.
func NewRateLimiter(rate float64, burst int) *RateLimiter {
	return &RateLimiter{
		rate:    rate,
		burst:   float64(burst),
		buckets: make(map[string]*bucket),
	}
}

// Allow reports whether key may make one more request now, and spends a token if so.
// The error is always nil here. it exists for implementations backed by a network store.
func (l *RateLimiter) Allow(ctx context.Context, key string) (bool, error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := time.Now()
	b, ok := l.buckets[key]
	if !ok {
		b = &bucket{
			tokens: l.burst,
			last:   now,
		}
		// A new key starts with a full bucket, which must be stored to be spent.
		l.buckets[key] = b
	}

	// Refill with what accumulated since the last call, up to the capacity.
	elapsed := now.Sub(b.last).Seconds()
	b.tokens = min(l.burst, b.tokens+elapsed*l.rate)
	b.last = now
	if b.tokens < 1 {
		return false, nil
	}
	b.tokens--
	return true, nil
}

// Cleanup removes, every interval, the buckets unused for longer than idle.
// It blocks until ctx is cancelled, so run it in its own goroutine
func (l *RateLimiter) Cleanup(ctx context.Context, every, idle time.Duration) {
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			l.removeIdle(idle)
		}
	}

}

// removeIdle deletes the buckets unused for longer than idle. It is a separate
// method so that defer releases the lock at the end of each pass
func (l *RateLimiter) removeIdle(idle time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := time.Now()
	for key, b := range l.buckets {
		if now.Sub(b.last) > idle {
			delete(l.buckets, key)
		}
	}
}
