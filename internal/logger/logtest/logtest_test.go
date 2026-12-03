package logtest_test

import (
	"log/slog"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/logger"
	"github.com/daniilperestoronin/ulmi/internal/logger/logtest"
)

func TestCapture_IncludesContextAttrs(t *testing.T) {
	buf := logtest.Capture(t)
	ctx := logger.WithAttrs(t.Context(), slog.String(logger.AttrTurnID, "t-1"))
	slog.InfoContext(ctx, logger.EventTurnStart)
	slog.DebugContext(ctx, "hidden")

	recs := logtest.Records(t, buf)
	if len(recs) != 1 {
		t.Fatalf("records = %d, want 1 (debug filtered): %v", len(recs), recs)
	}
	rec := logtest.Find(t, recs, logger.EventTurnStart)
	if rec[logger.AttrTurnID] != "t-1" {
		t.Errorf("turn_id = %v, want t-1", rec[logger.AttrTurnID])
	}
	if got := logtest.FindAll(recs, logger.EventTurnStart); len(got) != 1 {
		t.Errorf("FindAll = %d", len(got))
	}
}

func TestCaptureLevel_DebugKeepsDebugRecords(t *testing.T) {
	buf := logtest.CaptureLevel(t, slog.LevelDebug)
	slog.Debug("shape only")
	recs := logtest.Records(t, buf)
	if len(recs) != 1 || recs[0]["msg"] != "shape only" {
		t.Fatalf("records = %v", recs)
	}
}

func TestParse_SkipsEmptyLines(t *testing.T) {
	t.Parallel()
	recs := logtest.Parse(t, []byte("{\"msg\":\"a\"}\n\n{\"msg\":\"b\"}\n"))
	if len(recs) != 2 {
		t.Fatalf("records = %d, want 2", len(recs))
	}
}

func TestFindAll_Empty(t *testing.T) {
	t.Parallel()
	if got := logtest.FindAll(nil, logger.EventToolDone); got != nil {
		t.Errorf("FindAll(nil) = %v", got)
	}
}
