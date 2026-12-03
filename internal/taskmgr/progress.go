package taskmgr

import "context"

type progressKey struct{}

// ProgressFunc reports sub-agent phase updates to the TUI.
type ProgressFunc func(phase, detail string)

// WithProgress attaches a progress reporter to ctx for sub-agent runners.
func WithProgress(ctx context.Context, fn ProgressFunc) context.Context {
	if fn == nil {
		return ctx
	}
	return context.WithValue(ctx, progressKey{}, fn)
}

// ReportProgress invokes the reporter stored in ctx, if any.
func ReportProgress(ctx context.Context, phase, detail string) {
	if ctx == nil || phase == "" {
		return
	}
	fn, ok := ctx.Value(progressKey{}).(ProgressFunc)
	if !ok || fn == nil {
		return
	}
	fn(phase, detail)
}
