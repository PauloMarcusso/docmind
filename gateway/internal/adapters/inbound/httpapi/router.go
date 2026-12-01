package httpapi

import "net/http"

// NewRouter returns the handler that serves all HTTP routes of the gateway.
// Operational routes are public; /v1/* routes require a valid API key and,
// except /v1/ping (more specific, so it wins), are forwarded to rag.
func NewRouter(auth Authenticator, rag http.Handler) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("/v1/", requireAPIKey(auth, rag))
	mux.HandleFunc("GET /healthz", handleHealth)
	mux.HandleFunc("GET /version", handleVersion)
	mux.Handle("GET /v1/ping", requireAPIKey(auth, http.HandlerFunc(handlePing)))
	return withRequestID(logRequests(recoverPanics(mux)))
}
