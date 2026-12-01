package httpapi

import (
	"errors"
	"log/slog"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"time"
)

// NewProxy returns a handler that forwards requests to target.
// timeout limits only the wait for the upstream response headers, so long
// streams (SSE) are not cut in the middle.
func NewProxy(target *url.URL, timeout time.Duration) http.Handler {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.ResponseHeaderTimeout = timeout
	return &httputil.ReverseProxy{
		Rewrite:      rewrite(target),
		Transport:    t,
		ErrorHandler: proxyError,
	}
}

// rewrite points the outgoing request to target and cleans its headers.
func rewrite(target *url.URL) func(*httputil.ProxyRequest) {
	return func(pr *httputil.ProxyRequest) {
		pr.SetURL(target)
		pr.SetXForwarded()
		pr.Out.Header.Del(apiKeyHeader)
		pr.Out.Header.Set(requestIDHeader, requestIDFrom(pr.In.Context()))
	}
}

// proxyError answers 504 when the upstream timed out and 502 for any other failure.
func proxyError(w http.ResponseWriter, r *http.Request, err error) {
	slog.ErrorContext(r.Context(), "upstream failed", "err", err)
	var ne net.Error
	if errors.As(err, &ne) && ne.Timeout() {
		writeJSON(w, http.StatusGatewayTimeout, errorResponse{
			Error: "upstream timeout",
		})
		return
	}
	writeJSON(w, http.StatusBadGateway, errorResponse{
		Error: "upstream unavailable",
	})
}
