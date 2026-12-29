package httpapi

import "net/http"

// NewRouter returns the handler that serves all HTTP routes of the gateway.
// Operational routes are public; /v1/* routes require a valid API key, are
// rate limited per client and, except /v1/ping (more specific, so it wins),
// are forwarded to rag, at most maxInFlight at the same time.
func NewRouter(auth Authenticator, limiter Limiter, rag http.Handler, maxInFlight int) http.Handler {
	mux := http.NewServeMux()
	protected := func(h http.Handler) http.Handler {
		return requireAPIKey(auth, rateLimit(limiter, h))
	}

	mux.HandleFunc("GET /healthz", handleHealth)
	mux.HandleFunc("GET /version", handleVersion)
	mux.Handle("GET /v1/ping", protected(http.HandlerFunc(handlePing)))
	mux.Handle("/v1/", protected(limitInFlight(maxInFlight, rag)))
	return withRequestID(logRequests(recoverPanics(mux)))
}
