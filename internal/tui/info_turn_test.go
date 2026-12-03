package tui

import (
	"encoding/json"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/llm"
	"github.com/daniilperestoronin/ulmi/internal/logger"
	"github.com/daniilperestoronin/ulmi/internal/logger/logtest"
	"github.com/daniilperestoronin/ulmi/internal/tool"
)

// TestINFO_TurnReconstructable pins that turn_start, llm_round, tool_done,
// and turn_end share one turn_id.
func TestINFO_TurnReconstructable(t *testing.T) {
	buf := logtest.Capture(t)
	p := llm.WithLogging(streamBufMockProvider{}, false)
	app := New(p, "ollama/qwen3", nil)
	app.sess.ID = "sess-recon"
	app, cmd := startTurn(app)
	if cmd == nil {
		t.Fatal("startTurn must return a cmd")
	}

	if _, err := p.Send(app.turn.Stream.Ctx, &llm.Request{Model: "ollama/qwen3"}); err != nil {
		t.Fatalf("Send: %v", err)
	}

	reg := tool.NewRegistry()
	reg.Register(&turnStubTool{name: "echo", out: "ok"})
	res := reg.Execute(app.turn.Stream.Ctx, "call-1", "echo", json.RawMessage(`{}`))
	if res.IsError {
		t.Fatalf("tool: %+v", res)
	}

	app, _ = finishStream(app)

	recs := logtest.Records(t, buf)
	start := logtest.Find(t, recs, logger.EventTurnStart)
	round := logtest.Find(t, recs, logger.EventLLMRound)
	done := logtest.Find(t, recs, logger.EventToolDone)
	end := logtest.Find(t, recs, logger.EventTurnEnd)

	turnID := start[logger.AttrTurnID]
	if turnID == "" || turnID != app.turn.ID {
		t.Fatalf("turn_start turn_id = %v, want %q", turnID, app.turn.ID)
	}
	for _, rec := range []map[string]any{round, done, end} {
		if rec[logger.AttrTurnID] != turnID {
			t.Errorf("msg %v turn_id = %v, want %v", rec["msg"], rec[logger.AttrTurnID], turnID)
		}
	}
	if start[logger.AttrSessionID] != "sess-recon" {
		t.Errorf("session_id = %v", start[logger.AttrSessionID])
	}
}
