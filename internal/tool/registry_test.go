package tool_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/daniilperestoronin/ulmi/internal/llm"
	"github.com/daniilperestoronin/ulmi/internal/tool"
)

// ── stub tool ─────────────────────────────────────────────────────────────────

type stubTool struct {
	name   string
	output string
	err    error
}

func (s *stubTool) Name() string            { return s.name }
func (s *stubTool) Description() string     { return "stub: " + s.name }
func (s *stubTool) Schema() json.RawMessage { return json.RawMessage(`{"type":"object"}`) }
func (s *stubTool) Run(_ context.Context, _ json.RawMessage) (string, error) {
	return s.output, s.err
}

// ── tests ─────────────────────────────────────────────────────────────────────

func TestRegistry_RegisterAndGet(t *testing.T) {
	reg := tool.NewRegistry()
	reg.Register(&stubTool{name: "read", output: "ok"})

	got, ok := reg.Get("read")
	if !ok {
		t.Fatal("expected 'read' to be registered")
	}
	if got.Name() != "read" {
		t.Errorf("name: want %q, got %q", "read", got.Name())
	}
}

func TestRegistry_Get_Missing(t *testing.T) {
	_, ok := tool.NewRegistry().Get("nonexistent")
	if ok {
		t.Error("expected false for missing tool")
	}
}

func TestRegistry_Register_Replaces(t *testing.T) {
	reg := tool.NewRegistry()
	reg.Register(&stubTool{name: "x", output: "v1"})
	reg.Register(&stubTool{name: "x", output: "v2"})

	tools := reg.Tools()
	if len(tools) != 1 {
		t.Fatalf("expected 1 tool after replace, got %d", len(tools))
	}
	res := reg.Execute(context.Background(), "id1", "x", nil)
	if res.Output != "v2" {
		t.Errorf("want v2, got %q", res.Output)
	}
}

func TestRegistry_Tools_PreservesOrder(t *testing.T) {
	reg := tool.NewRegistry()
	for _, name := range []string{"read", "write", "edit"} {
		reg.Register(&stubTool{name: name})
	}

	tools := reg.Tools()
	want := []string{"read", "write", "edit"}
	for i, t2 := range tools {
		if t2.Name() != want[i] {
			t.Errorf("order[%d]: want %q, got %q", i, want[i], t2.Name())
		}
	}
}

func TestRegistry_Definitions_ContainsAll(t *testing.T) {
	reg := tool.NewRegistry()
	reg.Register(&stubTool{name: "write"})
	reg.Register(&stubTool{name: "read"})

	defs := reg.Definitions()
	if len(defs) != 2 {
		t.Fatalf("want 2 definitions, got %d", len(defs))
	}
	if defs[0].Name != "read" || defs[1].Name != "write" {
		t.Errorf("definitions must be sorted by name, got %+v", defs)
	}
}

func TestRegistry_Definitions_ByteStable(t *testing.T) {
	reg := tool.NewRegistry()
	reg.Register(&stubTool{name: "zeta"})
	reg.Register(&stubTool{name: "alpha"})
	first, err := json.Marshal(reg.Definitions())
	if err != nil {
		t.Fatal(err)
	}
	second, err := json.Marshal(reg.Definitions())
	if err != nil {
		t.Fatal(err)
	}
	if string(first) != string(second) {
		t.Errorf("definitions JSON changed between calls:\n%s\n%s", first, second)
	}
	if !strings.Contains(string(first), `"alpha"`) {
		t.Errorf("missing alpha: %s", first)
	}
}

func TestRegistry_Execute_Success(t *testing.T) {
	reg := tool.NewRegistry()
	reg.Register(&stubTool{name: "echo", output: "hello"})

	res := reg.Execute(context.Background(), "call-1", "echo", nil)
	if res.IsError {
		t.Error("expected no error")
	}
	if res.Output != "hello" {
		t.Errorf("output: want %q, got %q", "hello", res.Output)
	}
	if res.CallID != "call-1" {
		t.Errorf("call ID: want %q, got %q", "call-1", res.CallID)
	}
}

func TestRegistry_Execute_ToolError(t *testing.T) {
	reg := tool.NewRegistry()
	reg.Register(&stubTool{name: "fail", err: errors.New("something broke")})

	res := reg.Execute(context.Background(), "c1", "fail", nil)
	if !res.IsError {
		t.Error("expected IsError=true")
	}
	if res.Output == "" {
		t.Error("expected non-empty error output")
	}
}

func TestRegistry_Execute_UnknownTool(t *testing.T) {
	res := tool.NewRegistry().Execute(context.Background(), "c1", "ghost", nil)
	if !res.IsError {
		t.Error("expected IsError=true for unknown tool")
	}
	if res.Denied {
		t.Error("unknown tool is not a permission deny")
	}
}

func TestRegistry_Execute_PermissionDenied(t *testing.T) {
	reg := tool.NewRegistry()
	reg.Register(&stubTool{name: "echo", output: "should-not-run"})
	reg.SetPermissionChecker(func(context.Context, string, json.RawMessage) bool {
		return false
	})
	res := reg.Execute(t.Context(), "c1", "echo", nil)
	if !res.IsError || !res.Denied {
		t.Fatalf("result: %+v, want IsError and Denied", res)
	}
	if !strings.Contains(res.Output, "permission denied") {
		t.Errorf("output = %q", res.Output)
	}
}

func TestRegistry_Unregister(t *testing.T) {
	reg := tool.NewRegistry()
	reg.Register(&stubTool{name: "read"})
	reg.Register(&stubTool{name: "write"})
	reg.Register(&stubTool{name: "edit"})

	reg.Unregister("write")

	if _, ok := reg.Get("write"); ok {
		t.Error("expected 'write' to be removed")
	}

	tools := reg.Tools()
	if len(tools) != 2 {
		t.Fatalf("want 2 tools after unregister, got %d", len(tools))
	}
	if tools[0].Name() != "read" || tools[1].Name() != "edit" {
		t.Errorf("order after unregister: got %q, %q", tools[0].Name(), tools[1].Name())
	}
}

func TestRegistry_Unregister_Missing(t *testing.T) {
	reg := tool.NewRegistry()
	reg.Register(&stubTool{name: "read"})
	reg.Unregister("nonexistent") // should be no-op
	if len(reg.Tools()) != 1 {
		t.Error("unregister of missing tool should be no-op")
	}
}

func TestRegistry_Unregister_Definitions(t *testing.T) {
	reg := tool.NewRegistry()
	reg.Register(&stubTool{name: "a"})
	reg.Register(&stubTool{name: "b"})
	reg.Unregister("a")

	defs := reg.Definitions()
	if len(defs) != 1 || defs[0].Name != "b" {
		t.Errorf("definitions after unregister: %+v", defs)
	}
}

func TestRegistry_ExecuteAll_Concurrent(t *testing.T) {
	reg := tool.NewRegistry()
	reg.Register(&stubTool{name: "a", output: "A"})
	reg.Register(&stubTool{name: "b", output: "B"})

	calls := []llm.ToolCall{
		{ID: "1", Name: "a", Arguments: "{}"},
		{ID: "2", Name: "b", Arguments: "{}"},
	}
	results := reg.ExecuteAll(context.Background(), calls)
	if len(results) != 2 {
		t.Fatalf("want 2 results, got %d", len(results))
	}
	if results[0].Output != "A" || results[1].Output != "B" {
		t.Errorf("unexpected results: %+v", results)
	}
}

func TestRegistry_ExecuteAll_InvokeHook(t *testing.T) {
	reg := tool.NewRegistry()
	reg.Register(&stubTool{name: "a", output: "A"})
	reg.Register(&stubTool{name: "b", output: "B"})

	var mu sync.Mutex
	var got []string
	calls := []llm.ToolCall{
		{ID: "1", Name: "a", Arguments: "{}"},
		{ID: "2", Name: "b", Arguments: "{}"},
	}
	results := reg.ExecuteAll(context.Background(), calls, tool.WithInvokeHook(func(_ context.Context, c llm.ToolCall) {
		mu.Lock()
		got = append(got, c.ID)
		mu.Unlock()
	}))
	if len(results) != 2 || results[0].Output != "A" || results[1].Output != "B" {
		t.Fatalf("results = %+v", results)
	}
	if len(got) != 2 {
		t.Fatalf("hook fired %d times, want 2", len(got))
	}
}

func TestRegistry_ExecuteAll_CancelStopsDispatch(t *testing.T) {
	started := &atomic.Int32{}
	block := make(chan struct{})
	reg := tool.NewRegistry()
	reg.Register(&blockTool{started: started, block: block})

	const n = 6
	calls := make([]llm.ToolCall, n)
	for i := range calls {
		calls[i] = llm.ToolCall{ID: string(rune('a' + i)), Name: "block", Arguments: "{}"}
	}

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan []tool.Result, 1)
	go func() {
		done <- reg.ExecuteAll(ctx, calls, tool.WithParallelism(2))
	}()

	waitStarted(t, started, 2)
	cancel()
	close(block)

	select {
	case results := <-done:
		if len(results) != n {
			t.Fatalf("result slots: want %d, got %d", n, len(results))
		}
		gotStarted := started.Load()
		if gotStarted != 2 {
			t.Errorf("started %d calls; want 2 in-flight when cancelled", gotStarted)
		}
		skipped := 0
		for i, res := range results {
			if res.CallID != calls[i].ID {
				t.Errorf("slot %d CallID=%q, want %q", i, res.CallID, calls[i].ID)
			}
			if res.ToolName != calls[i].Name {
				t.Errorf("slot %d ToolName=%q, want %q", i, res.ToolName, calls[i].Name)
			}
			if !res.IsError {
				continue
			}
			if res.Output != context.Canceled.Error() && !strings.Contains(res.Output, context.Canceled.Error()) {
				t.Errorf("slot %d Output=%q, want canceled cause", i, res.Output)
			}
			if res.Output == context.Canceled.Error() {
				skipped++
			}
		}
		wantSkipped := n - int(gotStarted)
		if skipped != wantSkipped {
			t.Errorf("skipped canceled slots: got %d, want %d", skipped, wantSkipped)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("ExecuteAll did not return after cancel")
	}
}

func TestRegistry_ExecuteAll_CanceledContextFillsSlots(t *testing.T) {
	t.Parallel()
	started := &atomic.Int32{}
	block := make(chan struct{})
	t.Cleanup(func() { close(block) })
	reg := tool.NewRegistry()
	reg.Register(&blockTool{started: started, block: block})

	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	calls := []llm.ToolCall{
		{ID: "a", Name: "block", Arguments: "{}"},
		{ID: "b", Name: "block", Arguments: "{}"},
	}
	results := reg.ExecuteAll(ctx, calls)
	if started.Load() != 0 {
		t.Fatalf("started %d calls; want 0 when ctx is already canceled", started.Load())
	}
	for i, res := range results {
		if res.CallID != calls[i].ID || res.ToolName != calls[i].Name || !res.IsError {
			t.Errorf("slot %d = %+v, want CallID=%q ToolName=%q IsError", i, res, calls[i].ID, calls[i].Name)
		}
		if res.Output != context.Canceled.Error() {
			t.Errorf("slot %d Output=%q, want %q", i, res.Output, context.Canceled.Error())
		}
	}
}

func TestRegistry_ExecuteAll_InvokeHookSeesGroupContext(t *testing.T) {
	t.Parallel()
	reg := tool.NewRegistry()
	reg.Register(&stubTool{name: "a", output: "A"})
	parent := t.Context()
	var hookCtx context.Context
	_ = reg.ExecuteAll(parent, []llm.ToolCall{{ID: "1", Name: "a", Arguments: "{}"}},
		tool.WithInvokeHook(func(ctx context.Context, _ llm.ToolCall) {
			hookCtx = ctx
		}))
	if hookCtx == nil {
		t.Fatal("onInvoke was not called")
	}
	if hookCtx.Err() == nil {
		t.Fatal("onInvoke must receive gCtx (canceled after Wait), not the parent ctx")
	}
	if parent.Err() != nil {
		t.Fatal("parent ctx should still be live after ExecuteAll")
	}
}

type blockTool struct {
	started *atomic.Int32
	block   chan struct{}
}

func (*blockTool) Name() string            { return "block" }
func (*blockTool) Description() string     { return "block" }
func (*blockTool) Schema() json.RawMessage { return json.RawMessage(`{"type":"object"}`) }

func (b *blockTool) Run(ctx context.Context, _ json.RawMessage) (string, error) {
	b.started.Add(1)
	select {
	case <-b.block:
		return "ok", nil
	case <-ctx.Done():
		return "", ctx.Err()
	}
}

func waitStarted(t *testing.T, started *atomic.Int32, want int32) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if started.Load() >= want {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("started %d, want %d", started.Load(), want)
}
