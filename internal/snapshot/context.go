package snapshot

import "context"

type ctxKey struct{}

// WithManager stores m in ctx so it is available to tools via FromContext.
// Pass the resulting context to tool.Registry.Execute / ExecuteAll.
func WithManager(ctx context.Context, m *Manager) context.Context {
	return context.WithValue(ctx, ctxKey{}, m)
}

// FromContext retrieves the Manager stored by WithManager.
// Returns nil when no Manager is present; tools must check before use.
func FromContext(ctx context.Context) *Manager {
	m, _ := ctx.Value(ctxKey{}).(*Manager)
	return m
}
