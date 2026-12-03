package tool

import "context"

type callIDKey struct{}

// WithCallID stores the LLM tool-call ID in ctx so mutation tools can link
// snapshot journal entries to conversation turns.
func WithCallID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, callIDKey{}, id)
}

// CallIDFromContext returns the tool-call ID stored by WithCallID.
func CallIDFromContext(ctx context.Context) string {
	id, _ := ctx.Value(callIDKey{}).(string)
	return id
}
