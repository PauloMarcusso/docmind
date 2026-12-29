package httpapi

import "net/http"

// limitInFlight lets at most limit requests run through next at the same time.
// Extra requests get 503 right away instead of waiting, so a burst of long
// streams cannot exhaust the gateway.
func limitInFlight(limit int, next http.Handler) http.Handler {
	// Created once, outside the handler: every request shares the same slots.
	sem := make(chan struct{}, limit)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case sem <- struct{}{}: // got a slot
			defer func() { <-sem }() // give it back when the request ends
			next.ServeHTTP(w, r)
		default: // full: refuse now instead of waiting
			w.Header().Set("Retry-After", "1")
			writeJSON(w, http.StatusServiceUnavailable, errorResponse{Error: "too many requests in flight"})
		}
	})
}
