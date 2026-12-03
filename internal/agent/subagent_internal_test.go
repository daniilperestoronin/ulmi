package agent

import (
	"context"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/llm"
	"github.com/daniilperestoronin/ulmi/internal/taskmgr"
	"github.com/daniilperestoronin/ulmi/internal/tool"
	"github.com/daniilperestoronin/ulmi/internal/tool/tools/task"
)

func TestRuntime_buildPrompt_IncludesContext(t *testing.T) {
	rt := NewRuntime(RuntimeConfig{})
	got := rt.buildPrompt(TaskRequest{
		Prompt: "review code",
		Context: TaskContext{
			Files:         []string{"main.go"},
			Constraints:   []string{"no new deps"},
			ParentSummary: "auth refactor in progress",
		},
	})
	for _, want := range []string{"review code", "main.go", "no new deps", "auth refactor"} {
		if !containsTest(got, want) {
			t.Errorf("prompt missing %q: %s", want, got)
		}
	}
}

func TestTaskmgrRunner_PreservesDepth(t *testing.T) {
	var gotDepth int
	tools := tool.NewRegistry()
	rt := NewRuntime(RuntimeConfig{
		Provider: &depthProbeProvider{onSend: func(ctx context.Context) {
			gotDepth = task.DepthFromContext(ctx)
		}},
		Model:    "mock",
		AllTools: tools,
		Catalog:  NewSubagentCatalog(nil),
	})
	runner := rt.TaskManagerRunner()
	if _, err := runner.Run(context.Background(), taskmgr.RunRequest{
		Agent:  "explore",
		Prompt: "hi",
		Depth:  2,
	}); err != nil {
		t.Fatalf("Run: %v", err)
	}
	// Spawn depth 2 → running agent tool context must be 3.
	if gotDepth != 3 {
		t.Errorf("DepthFromContext = %d, want 3", gotDepth)
	}
}

type depthProbeProvider struct {
	onSend func(context.Context)
}

func (p *depthProbeProvider) ID() string          { return "probe" }
func (p *depthProbeProvider) SupportsTools() bool { return true }
func (p *depthProbeProvider) Stream(context.Context, *llm.Request) (llm.StreamIterator, error) {
	return nil, nil
}
func (p *depthProbeProvider) Send(ctx context.Context, _ *llm.Request) (*llm.Response, error) {
	if p.onSend != nil {
		p.onSend(ctx)
	}
	return &llm.Response{Content: "ok"}, nil
}

func containsTest(s, sub string) bool {
	return len(sub) == 0 || (len(s) >= len(sub) && stringIndex(s, sub) >= 0)
}

func stringIndex(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}

func TestRuntime_modelLimits(t *testing.T) {
	reg := llm.NewRegistry()
	reg.RegisterModel(llm.ModelInfo{
		ID: "ollama/qwen3-coder", Provider: "ollama", Name: "qwen3-coder",
		MaxOutput: 8192, ContextWindow: 40000,
	})
	rt := NewRuntime(RuntimeConfig{LLMReg: reg})
	maxTok, ctxWin := rt.modelLimits("ollama/qwen3-coder")
	if maxTok != 8192 || ctxWin != 40000 {
		t.Fatalf("limits = %d/%d, want 8192/40000", maxTok, ctxWin)
	}
	maxTok, ctxWin = rt.modelLimits("unknown/model")
	if maxTok != 0 || ctxWin != 0 {
		t.Fatalf("unknown model limits = %d/%d, want 0/0", maxTok, ctxWin)
	}
}

func TestTaskContext_AliasesTaskToolDTO(t *testing.T) {
	t.Parallel()
	var a TaskContext
	b := task.TaskContext{Files: []string{"a.go"}, Constraints: []string{"no deps"}}
	a = b
	if len(a.Files) != 1 || a.Files[0] != "a.go" || a.Constraints[0] != "no deps" {
		t.Fatalf("alias lost fields: %+v", a)
	}
}
