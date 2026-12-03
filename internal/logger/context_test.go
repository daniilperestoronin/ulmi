package logger_test

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/config"
	"github.com/daniilperestoronin/ulmi/internal/logger"
)

func captureLogger(t *testing.T) (*slog.Logger, *bytes.Buffer) {
	t.Helper()
	var buf bytes.Buffer
	h := logger.ContextHandler(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelInfo}))
	return slog.New(h), &buf
}

func parseRecords(t *testing.T, buf *bytes.Buffer) []map[string]any {
	t.Helper()
	var recs []map[string]any
	for _, line := range bytes.Split(buf.Bytes(), []byte("\n")) {
		if len(line) == 0 {
			continue
		}
		var rec map[string]any
		if err := json.Unmarshal(line, &rec); err != nil {
			t.Fatalf("unmarshal log: %v\n%s", err, line)
		}
		recs = append(recs, rec)
	}
	return recs
}

func TestContextHandler_IncludesAttrsFromCtx(t *testing.T) {
	t.Parallel()
	log, buf := captureLogger(t)
	ctx := logger.WithAttrs(t.Context(),
		slog.String(logger.AttrSessionID, "sess-1"),
		slog.String(logger.AttrModel, "stub/m"),
	)
	log.InfoContext(ctx, "hello")

	recs := parseRecords(t, buf)
	if len(recs) != 1 {
		t.Fatalf("records = %d, want 1", len(recs))
	}
	if recs[0]["msg"] != "hello" {
		t.Errorf("msg = %v, want hello", recs[0]["msg"])
	}
	if recs[0][logger.AttrSessionID] != "sess-1" {
		t.Errorf("session_id = %v, want sess-1", recs[0][logger.AttrSessionID])
	}
	if recs[0][logger.AttrModel] != "stub/m" {
		t.Errorf("model = %v, want stub/m", recs[0][logger.AttrModel])
	}
}

func TestContextHandler_NoAttrsDoesNotPanic(t *testing.T) {
	t.Parallel()
	log, buf := captureLogger(t)
	log.InfoContext(t.Context(), "plain")
	log.Info("no context")

	recs := parseRecords(t, buf)
	if len(recs) != 2 {
		t.Fatalf("records = %d, want 2", len(recs))
	}
	for i, rec := range recs {
		if _, ok := rec[logger.AttrSessionID]; ok {
			t.Errorf("record %d unexpectedly has session_id: %v", i, rec)
		}
	}
}

func TestWithAttrs_LaterKeyWins(t *testing.T) {
	t.Parallel()
	log, buf := captureLogger(t)
	ctx := logger.WithAttrs(t.Context(), slog.String(logger.AttrTurnID, "t1"))
	ctx = logger.WithAttrs(ctx, slog.String(logger.AttrTurnID, "t2"), slog.String(logger.AttrJobID, "j1"))
	log.InfoContext(ctx, "turn")

	recs := parseRecords(t, buf)
	if len(recs) != 1 {
		t.Fatalf("records = %d, want 1", len(recs))
	}
	if recs[0][logger.AttrTurnID] != "t2" {
		t.Errorf("turn_id = %v, want t2", recs[0][logger.AttrTurnID])
	}
	if recs[0][logger.AttrJobID] != "j1" {
		t.Errorf("job_id = %v, want j1", recs[0][logger.AttrJobID])
	}
}

func TestWithAttrs_CallID(t *testing.T) {
	t.Parallel()
	log, buf := captureLogger(t)
	ctx := logger.WithAttrs(t.Context(), slog.String(logger.AttrCallID, "call-9"))
	log.InfoContext(ctx, "tool")

	recs := parseRecords(t, buf)
	if len(recs) != 1 {
		t.Fatalf("records = %d, want 1", len(recs))
	}
	if recs[0][logger.AttrCallID] != "call-9" {
		t.Errorf("call_id = %v, want call-9", recs[0][logger.AttrCallID])
	}
	if logger.AttrCallID != "call_id" {
		t.Errorf("AttrCallID = %q, want call_id", logger.AttrCallID)
	}
}

func TestWithAttrs_EmptyDoesNotChangeCtx(t *testing.T) {
	t.Parallel()
	parent := t.Context()
	ctx := logger.WithAttrs(parent)
	if ctx != parent {
		t.Fatal("WithAttrs with no attrs should return the same ctx")
	}
	if logger.Attrs(parent) != nil {
		t.Fatal("Attrs on a bare ctx should be nil")
	}
}

func TestSetup_InfoContextIncludesAttrs(t *testing.T) {
	restoreDefaultLogger(t)
	dir := t.TempDir()
	closer, err := logger.Setup(config.LogConfig{Dir: dir, Level: "info"})
	if err != nil {
		t.Fatalf("Setup: %v", err)
	}
	if closer == nil {
		t.Fatal("expected file closer")
	}

	ctx := logger.WithAttrs(t.Context(), slog.String(logger.AttrSessionID, "sess-setup"))
	slog.InfoContext(ctx, "turn probe")
	if err := closer.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	data := readLogFile(t, dir)
	if !strings.Contains(data, `"session_id":"sess-setup"`) {
		t.Errorf("log missing ctx attr: %s", data)
	}
	if !strings.Contains(data, `"msg":"turn probe"`) {
		t.Errorf("log missing probe message: %s", data)
	}
}

func readLogFile(t *testing.T, dir string) string {
	t.Helper()
	matches, err := filepath.Glob(filepath.Join(dir, "ulmi-*.log"))
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) != 1 {
		t.Fatalf("log files = %v, want one daily file", matches)
	}
	data, err := os.ReadFile(matches[0])
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}
