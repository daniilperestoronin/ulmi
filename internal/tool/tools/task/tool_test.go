package task_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/tool"
	"github.com/daniilperestoronin/ulmi/internal/tool/tools/task"
)

// ── helpers ───────────────────────────────────────────────────────────────────

// staticRunner always returns the same result regardless of input.
type staticRunner struct {
	result string
	err    error
}

func (r *staticRunner) Run(_ context.Context, _ string) (string, error) {
	return r.result, r.err
}

// staticFactory wraps a staticRunner in a RunnerFactory.
func staticFactory(result string, err error) task.RunnerFactory {
	return func(_ context.Context, _ int) (task.Runner, error) {
		return &staticRunner{result: result, err: err}, nil
	}
}

// capturingRunner records the prompt and depth it received.
type capturingRunner struct {
	gotPrompt string
	gotDepth  int
}

func (r *capturingRunner) Run(ctx context.Context, prompt string) (string, error) {
	r.gotDepth = task.DepthFromContext(ctx)
	r.gotPrompt = prompt
	return "captured", nil
}

// ── tests ─────────────────────────────────────────────────────────────────────

func call(t *testing.T, tool *task.Tool, prompt string) (string, error) {
	t.Helper()
	raw, _ := json.Marshal(map[string]string{"prompt": prompt})
	return tool.Run(context.Background(), raw)
}

func TestTask_BasicRun(t *testing.T) {
	tool := task.NewWithFactory(staticFactory("task done", nil))
	got, err := call(t, tool, "do something")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != "task done" {
		t.Errorf("result = %q, want %q", got, "task done")
	}
}

func TestTask_RequiresPrompt(t *testing.T) {
	tool := task.NewWithFactory(staticFactory("ok", nil))
	raw, _ := json.Marshal(map[string]string{})
	_, err := tool.Run(context.Background(), raw)
	if err == nil {
		t.Fatal("expected error for missing prompt")
	}
}

func TestTask_PropagatesRunnerError(t *testing.T) {
	boom := errors.New("sub-agent failed")
	tool := task.NewWithFactory(staticFactory("", boom))
	_, err := call(t, tool, "do something")
	if err == nil {
		t.Fatal("expected error to propagate")
	}
	if !errors.Is(err, boom) {
		t.Errorf("error %v does not wrap %v", err, boom)
	}
}

func TestTask_ChildrenDepthLimit(t *testing.T) {
	tool := task.NewWithFactory(staticFactory("ok", nil)).WithMaxDepth(2)
	raw, _ := json.Marshal(map[string]any{
		"prompt": "root",
		"children": []map[string]any{
			{
				"prompt": "mid",
				"children": []map[string]any{
					{"prompt": "too-deep"},
				},
			},
		},
	})
	// parentDepth 0 → child 1 → grandchild 2 >= maxDepth 2 → error
	_, err := tool.Run(context.Background(), raw)
	if err == nil {
		t.Fatal("expected children depth limit error")
	}
}

func TestTask_DepthLimitBlocks(t *testing.T) {
	tool := task.NewWithFactory(staticFactory("ok", nil)).WithMaxDepth(2)
	ctx := task.WithDepth(context.Background(), 2)
	raw, _ := json.Marshal(map[string]string{"prompt": "nested"})
	_, err := tool.Run(ctx, raw)
	if err == nil {
		t.Fatal("expected depth-limit error")
	}
}

func TestTask_DepthIncrementedForChild(t *testing.T) {
	cr := &capturingRunner{}
	factory := func(_ context.Context, _ int) (task.Runner, error) { return cr, nil }

	tool := task.NewWithFactory(factory)

	// Start at depth 1.
	ctx := task.WithDepth(context.Background(), 1)
	raw, _ := json.Marshal(map[string]string{"prompt": "hello"})
	if _, err := tool.Run(ctx, raw); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Child context should have depth 2.
	if cr.gotDepth != 2 {
		t.Errorf("child depth = %d, want 2", cr.gotDepth)
	}
	if cr.gotPrompt != "hello" {
		t.Errorf("child prompt = %q, want %q", cr.gotPrompt, "hello")
	}
}

func TestTask_ContextCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel() // cancel immediately

	runner := &staticRunner{result: "", err: context.Canceled}
	factory := func(_ context.Context, _ int) (task.Runner, error) { return runner, nil }

	tool := task.NewWithFactory(factory)
	raw, _ := json.Marshal(map[string]string{"prompt": "do something"})
	_, err := tool.Run(ctx, raw)
	if !errors.Is(err, context.Canceled) {
		t.Errorf("expected Canceled, got %v", err)
	}
}

func TestTask_DescriptionIsOptional(t *testing.T) {
	tool := task.NewWithFactory(staticFactory("done", nil))
	raw, _ := json.Marshal(map[string]string{"prompt": "p", "description": "My task"})
	got, err := tool.Run(context.Background(), raw)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != "done" {
		t.Errorf("result = %q, want %q", got, "done")
	}
}

func TestTask_ResumeParam(t *testing.T) {
	var captured task.Request
	exec := task.RuntimeExecutor{
		RunFunc: func(_ context.Context, _ int, req task.Request) (string, error) {
			captured = req
			return "ok", nil
		},
	}
	tool := task.New(exec)
	raw, _ := json.Marshal(map[string]any{
		"resume": "abc12345",
		"prompt": "continue the audit",
	})
	if _, err := tool.Run(context.Background(), raw); err != nil {
		t.Fatalf("run: %v", err)
	}
	if captured.Resume != "abc12345" {
		t.Fatalf("Resume = %q", captured.Resume)
	}
	if captured.Prompt != "continue the audit" {
		t.Fatalf("Prompt = %q", captured.Prompt)
	}
}

func TestTask_ResumeDefaultPrompt(t *testing.T) {
	var captured task.Request
	exec := task.RuntimeExecutor{
		RunFunc: func(_ context.Context, _ int, req task.Request) (string, error) {
			captured = req
			return "ok", nil
		},
	}
	tool := task.New(exec)
	raw, _ := json.Marshal(map[string]any{"resume": "job-1"})
	if _, err := tool.Run(context.Background(), raw); err != nil {
		t.Fatalf("run: %v", err)
	}
	if !strings.Contains(captured.Prompt, "Continue") {
		t.Fatalf("default prompt = %q", captured.Prompt)
	}
}

func TestTask_AgentAndBackgroundParams(t *testing.T) {
	var captured task.Request
	exec := task.RuntimeExecutor{
		RunFunc: func(_ context.Context, depth int, req task.Request) (string, error) {
			captured = req
			if depth != 0 {
				t.Errorf("depth = %d, want 0", depth)
			}
			return "spawned", nil
		},
	}
	tool := task.New(exec)
	raw, _ := json.Marshal(map[string]any{
		"prompt":     "audit",
		"agent":      "verifier",
		"background": true,
	})
	got, err := tool.Run(context.Background(), raw)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if got != "spawned" {
		t.Errorf("got %q", got)
	}
	if captured.Agent != "verifier" || !captured.Background {
		t.Errorf("captured = %+v", captured)
	}
}

// TestDepthFromContext_DefaultZero verifies that an undecorated context returns 0.
func TestDepthFromContext_DefaultZero(t *testing.T) {
	if d := task.DepthFromContext(context.Background()); d != 0 {
		t.Errorf("depth = %d, want 0", d)
	}
}

func TestTask_DescriptionEmbedsGuidance(t *testing.T) {
	t.Parallel()
	desc := task.NewWithFactory(staticFactory("ok", nil)).Description()
	for _, want := range []string{
		"When to use:",
		"When not to use:",
		"Usage notes:",
		"Behavior and limits:",
		"Maximum nesting depth is 3",
		"`grep`",
		"siblings",
		"children",
	} {
		if !strings.Contains(desc, want) {
			t.Errorf("description missing %q", want)
		}
	}
}

func TestTask_SchemaExposesFullParams(t *testing.T) {
	t.Parallel()
	tl := task.NewWithFactory(staticFactory("ok", nil))
	if err := tool.ValidateDefinition(tl); err != nil {
		t.Fatalf("ValidateDefinition: %v", err)
	}
	var schema map[string]any
	if err := json.Unmarshal(tl.Schema(), &schema); err != nil {
		t.Fatalf("schema json: %v", err)
	}
	props, _ := schema["properties"].(map[string]any)
	for _, key := range []string{
		"prompt", "description", "agent", "model",
		"background", "wait", "worktree", "grade", "resume", "batch", "context", "children",
	} {
		if _, ok := props[key]; !ok {
			t.Errorf("schema missing property %q", key)
		}
	}
	ctxProp, _ := props["context"].(map[string]any)
	ctxProps, _ := ctxProp["properties"].(map[string]any)
	for _, key := range []string{"files", "constraints", "parent_summary"} {
		if _, ok := ctxProps[key]; !ok {
			t.Errorf("context schema missing %q", key)
		}
	}
}

func TestTask_BatchExpandsIntoChildren(t *testing.T) {
	var captured task.Request
	exec := task.RuntimeExecutor{
		RunFunc: func(_ context.Context, _ int, req task.Request) (string, error) {
			captured = req
			return "ok", nil
		},
	}
	tl := task.New(exec)
	raw, _ := json.Marshal(map[string]any{
		"prompt": "coordinate",
		"agent":  "explore",
		"batch": map[string]any{
			"template": "check {file}",
			"items": []map[string]string{
				{"file": "a.go"},
				{"file": "b.go"},
			},
		},
	})
	if _, err := tl.Run(context.Background(), raw); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(captured.Children) != 2 {
		t.Fatalf("children = %d, want 2", len(captured.Children))
	}
	if captured.Children[0].Prompt != "check a.go" {
		t.Fatalf("child0 = %q", captured.Children[0].Prompt)
	}
	if captured.Batch != nil {
		t.Fatal("batch should be cleared after expand")
	}
}

func TestTask_PassesContextAndChildren(t *testing.T) {
	var captured task.Request
	exec := task.RuntimeExecutor{
		RunFunc: func(_ context.Context, _ int, req task.Request) (string, error) {
			captured = req
			return "ok", nil
		},
	}
	tl := task.New(exec)
	raw, _ := json.Marshal(map[string]any{
		"prompt": "root",
		"context": map[string]any{
			"files":          []string{"a.go"},
			"constraints":    []string{"no new deps"},
			"parent_summary": "fix auth",
		},
		"children": []map[string]any{
			{"prompt": "child", "agent": "verifier"},
		},
	})
	if _, err := tl.Run(context.Background(), raw); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(captured.Context.Files) != 1 || captured.Context.Files[0] != "a.go" {
		t.Errorf("context.files = %+v", captured.Context.Files)
	}
	if captured.Context.ParentSummary != "fix auth" {
		t.Errorf("parent_summary = %q", captured.Context.ParentSummary)
	}
	if len(captured.Children) != 1 || captured.Children[0].Agent != "verifier" {
		t.Errorf("children = %+v", captured.Children)
	}
}
