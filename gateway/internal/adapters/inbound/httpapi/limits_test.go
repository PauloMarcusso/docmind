package httpapi_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/PauloMarcusso/docmind/gateway/internal/adapters/inbound/httpapi"
)

// fakeLimiter is a Limiter that always gives the same answer.
type fakeLimiter struct {
	allowed bool
	err     error
}

// Allow returns the configured decision and error.
func (f fakeLimiter) Allow(ctx context.Context, key string) (bool, error) {
	return f.allowed, f.err
}

// TestRateLimit checks the three outcomes of the limiter, including fail open:
// a broken limiter must not take the gateway down.
func TestRateLimit(t *testing.T) {
	tests := []struct {
		name           string
		limiter        fakeLimiter
		wantStatus     int
		wantRetryAfter string
	}{
		{
			name:           "over the limit is 429",
			limiter:        fakeLimiter{allowed: false},
			wantStatus:     http.StatusTooManyRequests,
			wantRetryAfter: "1",
		},
		{
			name:       "under the limit is 200",
			limiter:    fakeLimiter{allowed: true},
			wantStatus: http.StatusOK,
		},
		{
			name:       "limiter failure lets the request through",
			limiter:    fakeLimiter{err: errors.New("limiter down")},
			wantStatus: http.StatusOK,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			router := httpapi.NewRouter(fakeAuth{}, tc.limiter, fakeRAG, 1)
			req := httptest.NewRequest(http.MethodGet, "/v1/ping", nil)
			rec := httptest.NewRecorder()

			router.ServeHTTP(rec, req)

			if rec.Code != tc.wantStatus {
				t.Errorf("status: got %d, want %d", rec.Code, tc.wantStatus)
			}
			if got := rec.Header().Get("Retry-After"); got != tc.wantRetryAfter {
				t.Errorf("Retry-After: got %q, want %q", got, tc.wantRetryAfter)
			}
		})
	}
}

// TestInFlightLimit checks that a request over the limit gets 503 while another
// one is running, and that a finished request gives its slot back.
func TestInFlightLimit(t *testing.T) {
	// entered tells that a request is inside the handler; release lets it finish.
	// They replace time.Sleep, so the test does not depend on timing.
	entered := make(chan struct{}, 1)
	release := make(chan struct{})
	slowRAG := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		entered <- struct{}{}
		<-release
	})
	router := httpapi.NewRouter(fakeAuth{}, allowAll{}, slowRAG, 1)

	ask := func() *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/ask", nil))
		return rec
	}

	first := make(chan int, 1)
	go func() { first <- ask().Code }()
	<-entered // the first request now holds the only slot

	// In a goroutine too: if the limit broke, this request would block on
	// release, so the handler reports it through entered instead of hanging.
	second := make(chan *httptest.ResponseRecorder, 1)
	go func() { second <- ask() }()
	select {
	case rec := <-second:
		if rec.Code != http.StatusServiceUnavailable {
			t.Errorf("second request: got %d, want %d", rec.Code, http.StatusServiceUnavailable)
		}
		if got := rec.Header().Get("Retry-After"); got != "1" {
			t.Errorf("Retry-After: got %q, want %q", got, "1")
		}
	case <-entered:
		t.Error("second request: reached the upstream, want 503")
	}

	close(release)
	if got := <-first; got != http.StatusOK {
		t.Errorf("first request: got %d, want %d", got, http.StatusOK)
	}
	if got := ask().Code; got != http.StatusOK {
		t.Errorf("request after a slot is free: got %d, want %d", got, http.StatusOK)
	}
}
