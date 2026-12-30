// Command fakerag is a development stand-in for rag-api. It streams a canned
// answer as Server-Sent Events so the gateway can be tested before the Python
// service exists. It is never deployed.
package main

import (
	"fmt"
	"log"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"
)

// answer is the canned text streamed word by word.
const answer = "Retrieval augmented generation grounds the model answer on documents retrieved for the question."

// main serves POST /v1/ask on FAKERAG_ADDR (default ":8000").
func main() {
	addr := os.Getenv("FAKERAG_ADDR")
	if addr == "" {
		addr = ":8000"
	}

	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/ask", handleAsk)
	slog.Info("fakerag listening", "addr", addr)
	srv := http.Server{
		Addr:              addr,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}
	log.Fatal(srv.ListenAndServe())
}

// handleAsk streams answer one word per SSE event every 200ms and stops as
// soon as the client goes away.
func handleAsk(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-type", "text/event-stream")
	w.Header().Set("Cache-control", "no-cache")

	rc := http.NewResponseController(w)
	id := r.Header.Get("X-Request-ID")
	slog.Info("stream started", "request_id", id)

	ticker := time.NewTicker(200 * time.Millisecond)
	defer ticker.Stop()

	for _, word := range strings.Fields(answer) {
		select {
		case <-r.Context().Done():
			slog.Info("client gone, stopping generation", "request_id", id)
			return
		case <-ticker.C:
		}
		if err := writeEvent(w, rc, "token", word); err != nil {
			slog.Error("stream failed", "request_id", id, "err", err)
			return
		}
	}

	if err := writeEvent(w, rc, "done", "[DONE]"); err != nil {
		slog.Error("stream failed", "request_id", id, "err", err)
	}
}

// writeEvent writes one SSE event and flushes it to the client.
func writeEvent(w http.ResponseWriter, rc *http.ResponseController, event, data string) error {
	if _, err := fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, data); err != nil {
		return fmt.Errorf("write event: %w", err)
	}

	if err := rc.Flush(); err != nil {
		return fmt.Errorf("flush: %w", err)
	}

	return nil
}
