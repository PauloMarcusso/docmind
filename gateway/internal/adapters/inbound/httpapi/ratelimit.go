package httpapi

import (
	"context"
	"log/slog"
	"net/http"
)

// Limiter is the port the HTTP adapter needs to apply a per-client quota.
// It is declared here, by its consumer, and satisfied by *memory.RateLimiter
type Limiter interface {
	Allow(ctx context.Context, key string) (bool, error)
}

// rateLimit answers 429 whe the authenticated client server is over its quota.
// It must run after requireAPIKey, which stores the client in the context.
// When the limiter itself fails, the request goes through (fail open).
func rateLimit(l Limiter, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		client, ok := clientFrom(r.Context())
		if !ok {
			slog.ErrorContext(r.Context(), "rate limit without client")
			writeJSON(w, http.StatusInternalServerError, errorResponse{Error: "internal error"})
			return
		}
		allowed, err := l.Allow(r.Context(), client.ID)
		if err != nil {
			slog.ErrorContext(r.Context(), "rate limiter failed", "err", err)
			next.ServeHTTP(w, r)
			return
		}
		if !allowed {
			w.Header().Set("Retry-After", "1")
			writeJSON(w, http.StatusTooManyRequests, errorResponse{
				Error: "rate limit exceeded",
			})
			return
		}
		next.ServeHTTP(w, r)
	})
}
