package httpapi

import (
	"context"
	"crypto/rand"
	"net/http"
)

// requestIDHeader is the header that carries the request ID in and out.
const requestIDHeader = "X-Request-ID"

// requestIDKey is the context key for the request ID. An unexported struct type
// cannot collide with keys from other packages.
type requestIDKey struct{}

// withRequestID gives every request an ID: it reuses a valid incoming
// X-Request-ID or generates one, returns it in the response header and stores
// it in the request context
func withRequestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.Header.Get(requestIDHeader)
		if !validRequestID(id) {
			id = rand.Text()
		}
		w.Header().Set(requestIDHeader, id)
		ctx := context.WithValue(r.Context(), requestIDKey{}, id)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// requestIDFrom returns the request ID stored in ctx, or "" if there is none.
func requestIDFrom(ctx context.Context) string {
	id, _ := ctx.Value(requestIDKey{}).(string)
	return id
}

// validRequestID reports whether id is safe to reuse: 1 to 64 characters,
// only letters, digits, '-' and '_'
func validRequestID(id string) bool {
	if len(id) < 1 || len(id) > 64 {
		return false
	}

	for i := 0; i < len(id); i++ {
		c := id[i]
		isLetter := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
		isDigit := c >= '0' && c <= '9'
		isAllowedSymbol := c == '-' || c == '_'

		if !isLetter && !isDigit && !isAllowedSymbol {
			return false
		}
	}
	return true
}
