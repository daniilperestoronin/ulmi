package taskmgr

import (
	"context"

	"github.com/daniilperestoronin/ulmi/internal/llm"
)

type usageKey struct{}

// UsageFunc reports incremental LLM token usage for the active job.
type UsageFunc func(usage llm.Usage)

// WithUsage attaches a usage reporter to ctx.
func WithUsage(ctx context.Context, fn UsageFunc) context.Context {
	if fn == nil {
		return ctx
	}
	return context.WithValue(ctx, usageKey{}, fn)
}

// ReportUsage invokes the reporter stored in ctx, if any.
// No-op when usage is zero or no reporter is attached.
func ReportUsage(ctx context.Context, usage llm.Usage) {
	if usage.IsZero() {
		return
	}
	fn, _ := ctx.Value(usageKey{}).(UsageFunc)
	if fn == nil {
		return
	}
	fn(usage)
}
