package logger

import (
	"context"
	"fmt"
	"log/slog"
)

// ContextHandler wraps h so every record includes attributes previously
// attached with WithAttrs. Enabled, WithAttrs, and WithGroup are delegated
// to the inner handler.
func ContextHandler(h slog.Handler) slog.Handler {
	if h == nil {
		return nil
	}
	if _, ok := h.(*contextHandler); ok {
		return h
	}
	return &contextHandler{inner: h}
}

type contextHandler struct {
	inner slog.Handler
}

// Enabled implements slog.Handler.
func (h *contextHandler) Enabled(ctx context.Context, level slog.Level) bool {
	return h.inner.Enabled(ctx, level)
}

// Handle implements slog.Handler.
func (h *contextHandler) Handle(ctx context.Context, r slog.Record) error {
	if attrs := Attrs(ctx); len(attrs) > 0 {
		r.AddAttrs(attrs...)
	}
	if err := h.inner.Handle(ctx, r); err != nil {
		return fmt.Errorf("log handler: %w", err)
	}
	return nil
}

// WithAttrs implements slog.Handler.
func (h *contextHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return &contextHandler{inner: h.inner.WithAttrs(attrs)}
}

// WithGroup implements slog.Handler.
func (h *contextHandler) WithGroup(name string) slog.Handler {
	return &contextHandler{inner: h.inner.WithGroup(name)}
}
