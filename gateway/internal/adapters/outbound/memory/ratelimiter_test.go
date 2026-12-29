package memory_test

import (
	"testing"
	"time"

	"github.com/PauloMarcusso/docmind/gateway/internal/adapters/outbound/memory"
)

// allow calls Allow and fails the test on error, returning only the decision.
func allow(t *testing.T, l *memory.RateLimiter, key string) bool {
	t.Helper()
	ok, err := l.Allow(t.Context(), key)
	if err != nil {
		t.Fatalf("allow: %v", err)
	}
	return ok
}

// TestRateLimiterBurstPerKey checks that a key can spend its burst and no more,
// and that one key running out does not affect another.
func TestRateLimiterBurstPerKey(t *testing.T) {
	// A tiny rate, so nothing is refilled while the test runs.
	l := memory.NewRateLimiter(0.001, 3)

	for i := range 3 {
		if !allow(t, l, "a") {
			t.Fatalf("call %d: got denied, want allowed", i+1)
		}
	}
	if allow(t, l, "a") {
		t.Error("call over the burst: got allowed, want denied")
	}
	if !allow(t, l, "b") {
		t.Error("another key: got denied, want allowed")
	}
}

// TestRateLimiterRefill checks that tokens come back with time.
func TestRateLimiterRefill(t *testing.T) {
	l := memory.NewRateLimiter(20, 1) // one token every 50ms

	if !allow(t, l, "a") {
		t.Fatal("first call: got denied, want allowed")
	}
	if allow(t, l, "a") {
		t.Fatal("empty bucket: got allowed, want denied")
	}

	time.Sleep(100 * time.Millisecond)

	if !allow(t, l, "a") {
		t.Error("after refill: got denied, want allowed")
	}
}
