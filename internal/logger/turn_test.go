package logger_test

import (
	"context"
	"errors"
	"log/slog"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/logger"
	"github.com/daniilperestoronin/ulmi/internal/logger/logtest"
)

func TestNewTurnID_Hex16(t *testing.T) {
	t.Parallel()
	id := logger.NewTurnID()
	if len(id) != 16 {
		t.Fatalf("NewTurnID len = %d, want 16", len(id))
	}
	if id == logger.NewTurnID() {
		t.Fatal("NewTurnID should not collide on consecutive calls")
	}
}

func TestLogTurnStart_OmitsEmptyAgent(t *testing.T) {
	buf := logtest.Capture(t)
	ctx := logger.WithAttrs(t.Context(), slog.String(logger.AttrTurnID, "t1"))
	logger.LogTurnStart(ctx, "")
	rec := logtest.Find(t, logtest.Records(t, buf), logger.EventTurnStart)
	if rec[logger.AttrTurnID] != "t1" {
		t.Errorf("turn_id = %v", rec[logger.AttrTurnID])
	}
	if _, ok := rec["agent"]; ok {
		t.Errorf("empty agent must be omitted, got %v", rec["agent"])
	}
}

func TestLogTurnStart_IncludesAgent(t *testing.T) {
	buf := logtest.Capture(t)
	logger.LogTurnStart(t.Context(), "build")
	rec := logtest.Find(t, logtest.Records(t, buf), logger.EventTurnStart)
	if rec["agent"] != "build" {
		t.Errorf("agent = %v, want build", rec["agent"])
	}
}

func TestLogTurnEnd_FieldsAndErr(t *testing.T) {
	buf := logtest.Capture(t)
	ctx := logger.WithAttrs(t.Context(), slog.String(logger.AttrTurnID, "t9"))
	logger.LogTurnEnd(ctx, logger.TurnEnd{
		DurationMS:   12,
		InputTokens:  3,
		OutputTokens: 4,
		CacheRead:    1,
		CacheWrite:   2,
		Cost:         0.5,
		NTools:       7,
		Err:          errors.New("boom"),
	})
	rec := logtest.Find(t, logtest.Records(t, buf), logger.EventTurnEnd)
	if rec[logger.AttrTurnID] != "t9" {
		t.Errorf("turn_id = %v", rec[logger.AttrTurnID])
	}
	if rec["n_tools"] != float64(7) || rec["err"] != "boom" {
		t.Errorf("turn_end = %v", rec)
	}
	if _, ok := rec["stop"]; ok {
		t.Errorf("empty stop must be omitted, got %v", rec["stop"])
	}
}

func TestLogTurnEnd_IncludesStop(t *testing.T) {
	buf := logtest.Capture(t)
	logger.LogTurnEnd(t.Context(), logger.TurnEnd{Stop: logger.StopCancel, Err: context.Canceled})
	rec := logtest.Find(t, logtest.Records(t, buf), logger.EventTurnEnd)
	if rec["stop"] != logger.StopCancel {
		t.Errorf("stop = %v, want %s", rec["stop"], logger.StopCancel)
	}
}

func TestLogCompact(t *testing.T) {
	buf := logtest.Capture(t)
	logger.LogCompact(t.Context(), logger.CompactInfo{
		Removed:        4,
		TokensBefore:   900,
		TokensAfter:    200,
		BreakerTripped: false,
	})
	rec := logtest.Find(t, logtest.Records(t, buf), logger.EventCompact)
	if rec["removed"] != float64(4) || rec["tokens_before"] != float64(900) || rec["tokens_after"] != float64(200) {
		t.Errorf("compact = %v", rec)
	}
	if rec["breaker_tripped"] != false {
		t.Errorf("breaker_tripped = %v, want false", rec["breaker_tripped"])
	}
}
