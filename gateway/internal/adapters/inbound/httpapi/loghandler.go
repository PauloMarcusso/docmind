package httpapi

import (
	"context"
	"log/slog"
)

type contextHandler struct {
	slog.Handler
}

// NewContextHandler returns h wrapped so logs carry the request_id from ctx.
func NewContextHandler(h slog.Handler) slog.Handler {
	return contextHandler{
		Handler: h,
	}
}

// Handle adds request_id when ctx has one, then delegates to the wrapped handler.
func (h contextHandler) Handle(ctx context.Context, r slog.Record) error {
	if id := requestIDFrom(ctx); id != "" {
		r.AddAttrs(slog.String("request_id", id))
	}
	return h.Handler.Handle(ctx, r)
}

// WithAttrs keeps the wrapper when someone calls logger.With(...).
func (h contextHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return contextHandler{Handler: h.Handler.WithAttrs(attrs)}
}

// WithGroup keeps the wrapper when someone calls logger.WithGroup(...).
func (h contextHandler) WithGroup(name string) slog.Handler {
	return contextHandler{Handler: h.Handler.WithGroup(name)}
}
