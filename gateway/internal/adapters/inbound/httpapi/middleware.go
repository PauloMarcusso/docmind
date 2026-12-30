package httpapi

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/PauloMarcusso/docmind/gateway/internal/domain"
)

// apiKeyHeader is the request header that carries the client's API key.
const apiKeyHeader = "X-API-Key" //nolint:gosec // G101 false positive: a header name, not a credential

// Authenticator is the port the HTTP adapter needs from the core.
// It is declared here, by its consumer, and satisfied by *app.Authenticator.
type Authenticator interface {
	Authenticate(ctx context.Context, key string) (domain.Client, error)
}

// clientKey is the context key for the authenticated client.
type clientKey struct{}

type errorResponse struct {
	Error string `json:"error"`
}

// requireAPIKey lets the request reach next only when the API key is valid.
// Unknown keys get 401; any other failure gets 500 without leaking details
func requireAPIKey(auth Authenticator, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		client, err := auth.Authenticate(r.Context(), r.Header.Get(apiKeyHeader))
		if errors.Is(err, domain.ErrUnauthorized) {
			writeJSON(w, http.StatusUnauthorized, errorResponse{Error: "unauthorized"})
			return
		}
		if err != nil {
			slog.ErrorContext(r.Context(), "authenticate failed", "err", err)
			writeJSON(w, http.StatusInternalServerError, errorResponse{Error: "internal error"})
			return
		}
		ctx := context.WithValue(r.Context(), clientKey{}, client)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// clientFrom returns the authenticated client stored in ctx by requireAPIKey
func clientFrom(ctx context.Context) (domain.Client, bool) {
	client, ok := ctx.Value(clientKey{}).(domain.Client)
	if !ok {
		return client, false
	}
	return client, ok
}
