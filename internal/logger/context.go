package logger

import (
	"context"
	"log/slog"
)

// Well-known attribute keys mixed into every slog record from context.
const (
	AttrSessionID = "session_id"
	AttrModel     = "model"
	AttrTurnID    = "turn_id"
	AttrJobID     = "job_id"
	AttrCallID    = "call_id"
)

type attrsKey struct{}

// WithAttrs returns a child of ctx that carries slog attributes. The logger
// handler installed by Setup copies them onto every record. A later call
// with the same key replaces the earlier value. Passing a nil ctx is treated
// as context.Background().
func WithAttrs(ctx context.Context, attrs ...slog.Attr) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	if len(attrs) == 0 {
		return ctx
	}
	return context.WithValue(ctx, attrsKey{}, mergeAttrs(Attrs(ctx), attrs))
}

// Attrs returns the slog attributes previously attached with WithAttrs.
// It returns nil when ctx is nil or carries no attributes.
func Attrs(ctx context.Context) []slog.Attr {
	if ctx == nil {
		return nil
	}
	v, _ := ctx.Value(attrsKey{}).([]slog.Attr)
	return v
}

// mergeAttrs copies prev then applies next, so a repeated key keeps the
// later value. The returned slice is never aliased with prev or next.
func mergeAttrs(prev, next []slog.Attr) []slog.Attr {
	out := make([]slog.Attr, 0, len(prev)+len(next))
	out = append(out, prev...)
	for _, a := range next {
		replaced := false
		for i, e := range out {
			if e.Key == a.Key {
				out[i] = a
				replaced = true
				break
			}
		}
		if !replaced {
			out = append(out, a)
		}
	}
	return out
}
