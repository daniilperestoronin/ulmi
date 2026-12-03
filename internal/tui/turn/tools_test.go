package turn_test

import (
	"context"
	"errors"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/tui/turn"
)

func TestTurn_ToolExecContext_NilFallsBackToCanceled(t *testing.T) {
	t.Parallel()
	ctx := turn.New().ToolExecContext(turn.ToolEnv{}, nil)
	if !errors.Is(ctx.Err(), context.Canceled) {
		t.Fatalf("nil env.Ctx: %v, want canceled", ctx.Err())
	}
}

func TestTurn_ToolExecContext_KeepsLiveCtx(t *testing.T) {
	t.Parallel()
	live := t.Context()
	ctx := turn.New().ToolExecContext(turn.ToolEnv{Ctx: live}, nil)
	if ctx.Err() != nil {
		t.Fatalf("live env.Ctx should still be open: %v", ctx.Err())
	}
}
