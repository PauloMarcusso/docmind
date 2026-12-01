package httpapi

import "net/http"

type pingResponse struct {
	Status string `json:"status"`
}

// handlePing is a protected route answered by the gateway itself. It checks
// API key auth (and later rate limiting) without depending on the rag-api.
func handlePing(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, pingResponse{Status: "ok"})
}
