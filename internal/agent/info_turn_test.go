package agent_test

import (
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/agent"
	"github.com/daniilperestoronin/ulmi/internal/llm"
	"github.com/daniilperestoronin/ulmi/internal/logger"
	"github.com/daniilperestoronin/ulmi/internal/logger/logtest"
)

func TestEngine_Send_LogsTurnStartAndEnd(t *testing.T) {
	buf := logtest.Capture(t)
	prov := &mockProvider{turns: []providerTurn{{content: "hello", usage: llm.Usage{InputTokens: 5, OutputTokens: 2}}}}
	eng := agent.NewEngine(prov, "stub/m")
	got, err := eng.Send(t.Context(), "hi")
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	if got != "hello" {
		t.Fatalf("content = %q", got)
	}

	recs := logtest.Records(t, buf)
	start := logtest.Find(t, recs, logger.EventTurnStart)
	end := logtest.Find(t, recs, logger.EventTurnEnd)
	turnID := start[logger.AttrTurnID]
	if turnID == "" || turnID != end[logger.AttrTurnID] {
		t.Fatalf("turn_id start=%v end=%v", turnID, end[logger.AttrTurnID])
	}
	if start[logger.AttrModel] != "stub/m" {
		t.Errorf("model = %v", start[logger.AttrModel])
	}
	if end["input_tokens"] != float64(5) || end["output_tokens"] != float64(2) {
		t.Errorf("tokens: %v / %v", end["input_tokens"], end["output_tokens"])
	}
	if _, ok := end["duration_ms"].(float64); !ok {
		t.Errorf("duration_ms = %v", end["duration_ms"])
	}
	if end["stop"] != logger.StopOK {
		t.Errorf("stop = %v, want %s", end["stop"], logger.StopOK)
	}
}

func TestINFO_TurnReconstructable(t *testing.T) {
	buf := logtest.Capture(t)
	inner := &mockProvider{turns: []providerTurn{
		{content: "hello", usage: llm.Usage{InputTokens: 5, OutputTokens: 2}},
	}}
	eng := agent.NewEngine(llm.WithLogging(inner, false), "stub/m")
	if _, err := eng.Send(t.Context(), "hi"); err != nil {
		t.Fatalf("Send: %v", err)
	}
	recs := logtest.Records(t, buf)
	start := logtest.Find(t, recs, logger.EventTurnStart)
	round := logtest.Find(t, recs, logger.EventLLMRound)
	end := logtest.Find(t, recs, logger.EventTurnEnd)
	turnID := start[logger.AttrTurnID]
	if turnID == "" {
		t.Fatal("missing turn_id")
	}
	for _, rec := range []map[string]any{round, end} {
		if rec[logger.AttrTurnID] != turnID {
			t.Errorf("msg %v turn_id = %v, want %v", rec["msg"], rec[logger.AttrTurnID], turnID)
		}
	}
	if start[logger.AttrModel] != "stub/m" {
		t.Errorf("model = %v", start[logger.AttrModel])
	}
	if end["stop"] != logger.StopOK {
		t.Errorf("stop = %v, want %s", end["stop"], logger.StopOK)
	}
}

func TestEngine_Send_LogsTurnEndStopLoopCap(t *testing.T) {
	buf := logtest.Capture(t)
	const loops = 2
	turns := make([]providerTurn, loops+1)
	for i := range turns {
		turns[i] = providerTurn{
			toolCalls: []llm.ToolCall{toolCall("c"+string(rune('0'+i)), "loop")},
		}
	}
	eng, _ := engineWithEcho(turns)
	eng = eng.WithMaxLoops(loops)
	_, err := eng.Send(t.Context(), "go")
	if err == nil {
		t.Fatal("expected loop cap")
	}
	end := logtest.Find(t, logtest.Records(t, buf), logger.EventTurnEnd)
	if end["stop"] != logger.StopLoopCap {
		t.Errorf("stop = %v, want %s", end["stop"], logger.StopLoopCap)
	}
}
