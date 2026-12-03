package tool_test

import (
	"context"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/tool"
)

func TestCallIDFromContext_roundTrip(t *testing.T) {
	t.Parallel()

	ctx := tool.WithCallID(context.Background(), "call_abc")
	if got := tool.CallIDFromContext(ctx); got != "call_abc" {
		t.Fatalf("CallIDFromContext() = %q; want call_abc", got)
	}
}

func TestCallIDFromContext_emptyWhenMissing(t *testing.T) {
	t.Parallel()

	if got := tool.CallIDFromContext(context.Background()); got != "" {
		t.Fatalf("CallIDFromContext() = %q; want empty", got)
	}
}
