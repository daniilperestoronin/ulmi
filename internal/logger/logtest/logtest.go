// Package logtest captures slog JSON for tests that assert INFO event shape.
package logtest

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/logger"
)

// Capture installs a JSON slog default at Info that copies context attrs
// and restores the previous default on cleanup.
func Capture(t *testing.T) *bytes.Buffer {
	t.Helper()
	return CaptureLevel(t, slog.LevelInfo)
}

// CaptureLevel is Capture with an explicit minimum level (tests that need
// DEBUG prompt-shape records pass slog.LevelDebug).
func CaptureLevel(t *testing.T, level slog.Level) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	prev := slog.Default()
	h := logger.ContextHandler(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: level}))
	slog.SetDefault(slog.New(h))
	t.Cleanup(func() { slog.SetDefault(prev) })
	return &buf
}

// Records parses newline-delimited JSON slog lines from buf.
func Records(t *testing.T, buf *bytes.Buffer) []map[string]any {
	t.Helper()
	return Parse(t, buf.Bytes())
}

// Parse parses newline-delimited JSON slog lines from raw bytes.
func Parse(t *testing.T, raw []byte) []map[string]any {
	t.Helper()
	var recs []map[string]any
	for _, line := range bytes.Split(raw, []byte("\n")) {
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

// Find returns the first record whose msg matches. It fails the test when
// none match.
func Find(t *testing.T, recs []map[string]any, msg string) map[string]any {
	t.Helper()
	for _, rec := range recs {
		if rec["msg"] == msg {
			return rec
		}
	}
	t.Fatalf("missing %q log in %v", msg, recs)
	return nil
}

// FindAll returns every record whose msg matches.
func FindAll(recs []map[string]any, msg string) []map[string]any {
	var out []map[string]any
	for _, rec := range recs {
		if rec["msg"] == msg {
			out = append(out, rec)
		}
	}
	return out
}
