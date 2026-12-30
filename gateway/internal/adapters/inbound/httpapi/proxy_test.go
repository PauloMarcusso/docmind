package httpapi_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/PauloMarcusso/docmind/gateway/internal/adapters/inbound/httpapi"
)

// newGateway returns the full router with the real proxy pointing at upstreamURL,
// so the request goes through the same middleware chain as in production.
func newGateway(t *testing.T, upstreamURL string, timeout time.Duration) http.Handler {
	t.Helper()
	target, err := url.Parse(upstreamURL)
	if err != nil {
		t.Fatalf("parse upstream url: %v", err)
	}
	return httpapi.NewRouter(fakeAuth{}, allowAll{}, httpapi.NewProxy(target, timeout), 10)
}

// TestProxyForwardsRequest checks that the request reaches the upstream with the
// API key removed and the request ID kept, and that the upstream response
// (status, headers and body) comes back unchanged.
func TestProxyForwardsRequest(t *testing.T) {
	// The upstream handler runs in another goroutine. The channel hands the
	// request over safely; reading a shared variable instead would be a data race.
	received := make(chan *http.Request, 1)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		received <- r.Clone(r.Context())
		w.Header().Set("X-Upstream", "yes")
		w.WriteHeader(http.StatusCreated)
		if _, err := fmt.Fprint(w, "from upstream"); err != nil {
			t.Errorf("write upstream response: %v", err)
		}
	}))
	defer upstream.Close()

	gateway := newGateway(t, upstream.URL, time.Second)
	req := httptest.NewRequest(http.MethodPost, "/v1/ask?q=rag", nil)
	req.Header.Set("X-API-Key", "secret-key")
	req.Header.Set("X-Request-ID", "test-id-1")
	rec := httptest.NewRecorder()

	gateway.ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status: got %d, want %d", rec.Code, http.StatusCreated)
	}
	if got := rec.Body.String(); got != "from upstream" {
		t.Errorf("body: got %q, want %q", got, "from upstream")
	}
	if got := rec.Header().Get("X-Upstream"); got != "yes" {
		t.Errorf("upstream header: got %q, want %q", got, "yes")
	}

	up := <-received
	if up.Method != http.MethodPost || up.URL.Path != "/v1/ask" || up.URL.RawQuery != "q=rag" {
		t.Errorf("upstream request: got %s %s?%s, want POST /v1/ask?q=rag", up.Method, up.URL.Path, up.URL.RawQuery)
	}
	if got := up.Header.Get("X-API-Key"); got != "" {
		t.Errorf("X-API-Key leaked to upstream: %q", got)
	}
	if got := up.Header.Get("X-Request-ID"); got != "test-id-1" {
		t.Errorf("X-Request-ID: got %q, want %q", got, "test-id-1")
	}
	if got := up.Header.Get("X-Forwarded-For"); got == "" {
		t.Error("X-Forwarded-For: got empty, want the client IP")
	}
}

// TestProxyErrors checks that upstream failures become 502 or 504 with exactly
// one JSON body (a missing return in proxyError would write two).
func TestProxyErrors(t *testing.T) {
	tests := []struct {
		name       string
		upstream   func(t *testing.T) string // starts the upstream and returns its URL
		wantStatus int
		wantBody   string
	}{
		{
			name: "upstream down is 502",
			upstream: func(t *testing.T) string {
				srv := httptest.NewServer(http.NotFoundHandler())
				srv.Close() // closed right away: the port refuses connections
				return srv.URL
			},
			wantStatus: http.StatusBadGateway,
			wantBody:   `{"error":"upstream unavailable"}`,
		},
		{
			name: "slow upstream is 504",
			upstream: func(t *testing.T) string {
				srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					<-r.Context().Done() // never answers; returns when the gateway gives up
				}))
				t.Cleanup(srv.Close)
				return srv.URL
			},
			wantStatus: http.StatusGatewayTimeout,
			wantBody:   `{"error":"upstream timeout"}`,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			gateway := newGateway(t, tc.upstream(t), 50*time.Millisecond)
			req := httptest.NewRequest(http.MethodGet, "/v1/ask", nil)
			rec := httptest.NewRecorder()

			gateway.ServeHTTP(rec, req)

			if rec.Code != tc.wantStatus {
				t.Fatalf("status: got %d, want %d", rec.Code, tc.wantStatus)
			}
			if got := strings.TrimSpace(rec.Body.String()); got != tc.wantBody {
				t.Errorf("body: got %s, want %s", got, tc.wantBody)
			}
		})
	}
}
