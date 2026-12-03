package tool_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/daniilperestoronin/ulmi/internal/llm"
	"github.com/daniilperestoronin/ulmi/internal/logger"
	"github.com/daniilperestoronin/ulmi/internal/tool"
)

type delayTool struct {
	output string
	err    error
	delay  time.Duration
}

func (d delayTool) Name() string            { return "delay" }
func (d delayTool) Description() string     { return "delay" }
func (d delayTool) Schema() json.RawMessage { return json.RawMessage(`{"type":"object"}`) }
func (d delayTool) Run(_ context.Context, _ json.RawMessage) (string, error) {
	time.Sleep(d.delay)
	return d.output, d.err
}

func captureToolLogs(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&buf, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })
	return &buf
}

func TestRegistry_Execute_LogsToolDoneDurationAndError(t *testing.T) {
	buf := captureToolLogs(t)
	reg := tool.NewRegistry()
	reg.Register(delayTool{output: "SECRET_OUTPUT", delay: 15 * time.Millisecond})

	params := json.RawMessage(`{"path":"/tmp/secret-file"}`)
	res := reg.Execute(t.Context(), "c1", "delay", params)
	if res.IsError || res.Output != "SECRET_OUTPUT" {
		t.Fatalf("result: %+v", res)
	}

	raw := buf.String()
	if strings.Contains(raw, "SECRET_OUTPUT") {
		t.Fatalf("info log must not contain tool output: %s", raw)
	}
	if strings.Contains(raw, "secret-file") {
		t.Fatalf("info log must not contain tool params: %s", raw)
	}

	rec := mustFindLog(t, buf, "tool_done")
	if rec["name"] != "delay" {
		t.Errorf("name = %v", rec["name"])
	}
	if rec["call_id"] != "c1" {
		t.Errorf("call_id = %v, want c1", rec["call_id"])
	}
	if rec["is_error"] != false {
		t.Errorf("is_error = %v, want false", rec["is_error"])
	}
	ms, ok := rec["duration_ms"].(float64)
	if !ok || ms < 10 {
		t.Errorf("duration_ms = %v, want >= 10", rec["duration_ms"])
	}
}

func TestRegistry_Execute_LogsIsErrorWithoutOutput(t *testing.T) {
	buf := captureToolLogs(t)
	reg := tool.NewRegistry()
	reg.Register(&stubTool{name: "fail", err: errors.New("SECRET_ERR")})

	res := reg.Execute(t.Context(), "c1", "fail", nil)
	if !res.IsError {
		t.Fatal("expected error result")
	}

	raw := buf.String()
	if strings.Contains(raw, "SECRET_ERR") {
		t.Fatalf("info log must not contain error output: %s", raw)
	}
	rec := mustFindLog(t, buf, "tool_done")
	if rec["is_error"] != true {
		t.Errorf("is_error = %v, want true", rec["is_error"])
	}
	if rec["name"] != "fail" {
		t.Errorf("name = %v", rec["name"])
	}
}

func TestRegistry_Execute_LogsDeniedOnPermissionDeny(t *testing.T) {
	buf := captureToolLogs(t)
	reg := tool.NewRegistry()
	reg.Register(&stubTool{name: "echo", output: "nope"})
	reg.SetPermissionChecker(func(context.Context, string, json.RawMessage) bool {
		return false
	})
	res := reg.Execute(t.Context(), "c-deny", "echo", json.RawMessage(`{"secret":"no"}`))
	if !res.Denied || !res.IsError {
		t.Fatalf("result: %+v", res)
	}
	rec := mustFindLog(t, buf, logger.EventToolDone)
	if rec["denied"] != true {
		t.Errorf("denied = %v, want true", rec["denied"])
	}
	if rec["is_error"] != true {
		t.Errorf("is_error = %v, want true", rec["is_error"])
	}
	if rec["call_id"] != "c-deny" {
		t.Errorf("call_id = %v", rec["call_id"])
	}
	if rec["name"] != "echo" {
		t.Errorf("name = %v", rec["name"])
	}
}

func TestRegistry_ExecuteAll_LogsEachTool(t *testing.T) {
	buf := captureToolLogs(t)
	reg := tool.NewRegistry()
	reg.Register(&stubTool{name: "a", output: "one"})
	reg.Register(&stubTool{name: "b", output: "two"})

	results := reg.ExecuteAll(t.Context(), []llm.ToolCall{
		{ID: "1", Name: "a"},
		{ID: "2", Name: "b"},
	})
	if len(results) != 2 {
		t.Fatalf("results = %d", len(results))
	}

	var names []string
	for _, rec := range parseSlog(t, buf) {
		if rec["msg"] == "tool_done" {
			names = append(names, rec["name"].(string))
		}
	}
	if len(names) != 2 {
		t.Fatalf("tool_done count = %d, want 2: %v", len(names), names)
	}
}

type callIDProbeTool struct {
	got string
}

func (p *callIDProbeTool) Name() string            { return "probe" }
func (p *callIDProbeTool) Description() string     { return "probe" }
func (p *callIDProbeTool) Schema() json.RawMessage { return json.RawMessage(`{"type":"object"}`) }
func (p *callIDProbeTool) Run(ctx context.Context, _ json.RawMessage) (string, error) {
	for _, a := range logger.Attrs(ctx) {
		if a.Key == logger.AttrCallID {
			p.got = a.Value.String()
		}
	}
	return "ok", nil
}

func TestRegistry_Execute_MixesCallIDIntoCtx(t *testing.T) {
	probe := &callIDProbeTool{}
	reg := tool.NewRegistry()
	reg.Register(probe)
	res := reg.Execute(t.Context(), "call-42", "probe", nil)
	if res.IsError {
		t.Fatalf("result: %+v", res)
	}
	if probe.got != "call-42" {
		t.Errorf("ctx call_id = %q, want call-42", probe.got)
	}
}

func mustFindLog(t *testing.T, buf *bytes.Buffer, msg string) map[string]any {
	t.Helper()
	for _, rec := range parseSlog(t, buf) {
		if rec["msg"] == msg {
			return rec
		}
	}
	t.Fatalf("missing %q in %s", msg, buf.String())
	return nil
}

func parseSlog(t *testing.T, buf *bytes.Buffer) []map[string]any {
	t.Helper()
	var recs []map[string]any
	for _, line := range bytes.Split(buf.Bytes(), []byte("\n")) {
		if len(line) == 0 {
			continue
		}
		var rec map[string]any
		if err := json.Unmarshal(line, &rec); err != nil {
			t.Fatalf("unmarshal: %v\n%s", err, line)
		}
		recs = append(recs, rec)
	}
	return recs
}
