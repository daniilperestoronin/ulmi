package tool_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/tool"
)

func TestCallCache_SeenAfterRemember(t *testing.T) {
	c := tool.NewCallCache()
	args := json.RawMessage(`{"command":"ls -la"}`)
	if c.Seen("bash", args) {
		t.Fatal("expected unseen before Remember")
	}
	c.Remember("bash", args)
	if !c.Seen("bash", args) {
		t.Fatal("expected seen after Remember")
	}
	// Equivalent JSON with different key order should still match.
	if !c.Seen("bash", json.RawMessage(`{"command":"ls -la"}`)) {
		t.Fatal("expected normalized args to match")
	}
	if c.Seen("list", args) {
		t.Fatal("different tool name must not match")
	}
}

func TestCallCache_FingerprintNormalizesObjectKeys(t *testing.T) {
	a := tool.Fingerprint("bash", json.RawMessage(`{"b":1,"a":2}`))
	b := tool.Fingerprint("bash", json.RawMessage(`{"a":2,"b":1}`))
	if a != b {
		t.Fatalf("fingerprints differ: %q vs %q", a, b)
	}
}

func TestRegistry_Execute_SkipsDuplicateCalls(t *testing.T) {
	reg := tool.NewRegistry()
	var runs int
	reg.Register(&countingTool{name: "echo", runs: &runs})

	ctx := tool.EnsureCallCache(context.Background())
	args := json.RawMessage(`{"input":"hi"}`)

	r1 := reg.Execute(ctx, "c1", "echo", args)
	if r1.IsError || r1.Output != "ok:hi" {
		t.Fatalf("first call: %+v", r1)
	}
	r2 := reg.Execute(ctx, "c2", "echo", args)
	if r2.IsError {
		t.Fatalf("duplicate should not be error: %+v", r2)
	}
	if !strings.Contains(r2.Output, "Duplicate tool call skipped") {
		t.Fatalf("expected duplicate message, got %q", r2.Output)
	}
	if runs != 1 {
		t.Fatalf("tool should run once, ran %d", runs)
	}
}

func TestRegistry_Execute_AllowsRetryAfterError(t *testing.T) {
	reg := tool.NewRegistry()
	var runs int
	reg.Register(&flakyTool{runs: &runs})

	ctx := tool.EnsureCallCache(context.Background())
	args := json.RawMessage(`{}`)

	r1 := reg.Execute(ctx, "c1", "flaky", args)
	if !r1.IsError {
		t.Fatal("first call should fail")
	}
	r2 := reg.Execute(ctx, "c2", "flaky", args)
	if r2.IsError {
		t.Fatalf("retry after error should succeed: %+v", r2)
	}
	if runs != 2 {
		t.Fatalf("expected 2 runs, got %d", runs)
	}
}

type countingTool struct {
	name string
	runs *int
}

func (t *countingTool) Name() string        { return t.name }
func (t *countingTool) Description() string { return "count" }
func (t *countingTool) Schema() json.RawMessage {
	return json.RawMessage(`{"type":"object","properties":{"input":{"type":"string"}}}`)
}
func (t *countingTool) Run(_ context.Context, raw json.RawMessage) (string, error) {
	*t.runs++
	var p struct {
		Input string `json:"input"`
	}
	_ = json.Unmarshal(raw, &p)
	return "ok:" + p.Input, nil
}

type flakyTool struct{ runs *int }

func (t *flakyTool) Name() string        { return "flaky" }
func (t *flakyTool) Description() string { return "flaky" }
func (t *flakyTool) Schema() json.RawMessage {
	return json.RawMessage(`{"type":"object"}`)
}
func (t *flakyTool) Run(_ context.Context, _ json.RawMessage) (string, error) {
	*t.runs++
	if *t.runs == 1 {
		return "", context.Canceled
	}
	return "ok", nil
}
