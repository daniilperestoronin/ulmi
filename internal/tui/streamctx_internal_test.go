package tui

import (
	"context"
	"testing"
)

func TestApp_FinishStream_ClearsStreamCancel(t *testing.T) {
	app := New(streamBufMockProvider{}, "ollama/qwen3", nil)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	app.turn.Stream.Ctx = ctx
	app.turn.Stream.Stop = cancel
	app.turn.Stream.Streaming = true

	app, _ = finishStream(app)

	if app.turn.Stream.Ctx != nil {
		t.Fatal("finishStream must clear streamCtx")
	}
	if app.turn.Stream.Stop != nil {
		t.Fatal("finishStream must clear stopStream")
	}
	if app.turn.Stream.Streaming {
		t.Fatal("finishStream must stop streaming")
	}
}
