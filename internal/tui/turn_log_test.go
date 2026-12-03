package tui

import (
	"bytes"
	"errors"
	"testing"
	"time"

	"github.com/daniilperestoronin/ulmi/internal/llm"
	"github.com/daniilperestoronin/ulmi/internal/logger"
	"github.com/daniilperestoronin/ulmi/internal/logger/logtest"
)

func captureSlogJSON(t *testing.T) *bytes.Buffer {
	t.Helper()
	return logtest.Capture(t)
}

func slogRecords(t *testing.T, buf *bytes.Buffer) []map[string]any {
	t.Helper()
	return logtest.Records(t, buf)
}

func findLog(t *testing.T, recs []map[string]any, msg string) map[string]any {
	t.Helper()
	return logtest.Find(t, recs, msg)
}

func TestTurn_Start_LogsTurnStart(t *testing.T) {
	buf := captureSlogJSON(t)
	app := New(streamBufMockProvider{}, "ollama/qwen3", nil)
	app.sess.ID = "sess-turn"
	app, cmd := startTurn(app)
	if cmd == nil {
		t.Fatal("startTurn must return a cmd")
	}

	rec := findLog(t, slogRecords(t, buf), "turn_start")
	if rec[logger.AttrSessionID] != "sess-turn" {
		t.Errorf("session_id = %v", rec[logger.AttrSessionID])
	}
	if rec[logger.AttrModel] != "ollama/qwen3" {
		t.Errorf("model = %v", rec[logger.AttrModel])
	}
	if rec[logger.AttrTurnID] != app.turn.ID || rec[logger.AttrTurnID] == "" {
		t.Errorf("turn_id = %v, want %q", rec[logger.AttrTurnID], app.turn.ID)
	}
}

func TestTurn_FinishStream_LogsTurnEndOnce(t *testing.T) {
	buf := captureSlogJSON(t)
	app := New(streamBufMockProvider{}, "ollama/qwen3", nil)
	app.sess.ID = "sess-turn"
	app, _ = startTurn(app)
	app = recordStreamUsage(app, llm.Usage{
		InputTokens: 100, OutputTokens: 20, CacheReadTokens: 10, CacheWriteTokens: 5,
	})
	app.sess.Stats.TurnAcc.NTools = 2
	app = finishTurnUsage(app)
	app, _ = finishStream(app)
	app, _ = finishStream(app) // must not emit a second turn_end

	recs := slogRecords(t, buf)
	var ends int
	var end map[string]any
	for _, rec := range recs {
		if rec["msg"] == "turn_end" {
			ends++
			end = rec
		}
	}
	if ends != 1 {
		t.Fatalf("turn_end count = %d, want 1 in %v", ends, recs)
	}
	if end["input_tokens"] != float64(100) || end["output_tokens"] != float64(20) {
		t.Errorf("tokens: in=%v out=%v", end["input_tokens"], end["output_tokens"])
	}
	if end["cache_read"] != float64(10) || end["cache_write"] != float64(5) {
		t.Errorf("cache: read=%v write=%v", end["cache_read"], end["cache_write"])
	}
	if end["n_tools"] != float64(2) {
		t.Errorf("n_tools = %v, want 2", end["n_tools"])
	}
	if _, ok := end["duration_ms"].(float64); !ok {
		t.Errorf("duration_ms = %v", end["duration_ms"])
	}
	if _, ok := end["err"]; ok {
		t.Errorf("successful turn_end must omit err, got %v", end["err"])
	}
	if end["stop"] != logger.StopOK {
		t.Errorf("stop = %v, want %s", end["stop"], logger.StopOK)
	}
	if end[logger.AttrTurnID] != app.turn.ID {
		t.Errorf("turn_id = %v, want %q", end[logger.AttrTurnID], app.turn.ID)
	}
}

func TestTurn_FinishStream_LogsError(t *testing.T) {
	buf := captureSlogJSON(t)
	app := New(streamBufMockProvider{}, "ollama/qwen3", nil)
	app.sess.ID = "sess-turn"
	app, _ = startTurn(app)
	app.turn.NoteEndErr(errors.New("provider down"))
	app, _ = finishStream(app)

	end := findLog(t, slogRecords(t, buf), "turn_end")
	if end["err"] != "provider down" {
		t.Errorf("err = %v, want provider down", end["err"])
	}
	if end["stop"] != logger.StopError {
		t.Errorf("stop = %v, want %s", end["stop"], logger.StopError)
	}
}

func TestTurn_LogTurnEnd_WithoutApp(t *testing.T) {
	buf := captureSlogJSON(t)
	tr := newTurn()
	tr.ID = "deadbeef"
	tr.StartedAt = time.Now()
	tr.LogTurnEnd(t.Context(), llm.Usage{InputTokens: 7, OutputTokens: 3}, 1.25, 4)
	end := findLog(t, slogRecords(t, buf), "turn_end")
	if end["input_tokens"] != float64(7) || end["output_tokens"] != float64(3) {
		t.Errorf("tokens: in=%v out=%v", end["input_tokens"], end["output_tokens"])
	}
	if end["n_tools"] != float64(4) {
		t.Errorf("n_tools = %v", end["n_tools"])
	}
	if end[logger.AttrTurnID] != "deadbeef" {
		t.Errorf("turn_id = %v", end[logger.AttrTurnID])
	}
	tr.LogTurnEnd(t.Context(), llm.Usage{}, 0, 0)
	var ends int
	for _, rec := range slogRecords(t, buf) {
		if rec["msg"] == "turn_end" {
			ends++
		}
	}
	if ends != 1 {
		t.Fatalf("second logTurnEnd must be a no-op, got %d", ends)
	}
}

func TestTurn_OpenNextStream_DoesNotLogTurnStart(t *testing.T) {
	buf := captureSlogJSON(t)
	app := New(streamBufMockProvider{}, "ollama/qwen3", nil)
	app, _ = startTurn(app)
	buf.Reset()
	id := app.turn.ID
	app, _ = openNextStream(app)
	if app.turn.ID != id {
		t.Fatalf("turn id changed on tool round: %q -> %q", id, app.turn.ID)
	}
	for _, rec := range slogRecords(t, buf) {
		if rec["msg"] == "turn_start" {
			t.Fatalf("tool-round openNextStream must not log turn_start: %v", rec)
		}
	}
}
