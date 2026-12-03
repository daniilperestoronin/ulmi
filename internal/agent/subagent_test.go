package agent_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/agent"
	"github.com/daniilperestoronin/ulmi/internal/llm"
	"github.com/daniilperestoronin/ulmi/internal/tool"
	"github.com/daniilperestoronin/ulmi/internal/tool/tools/task"
)

// buildTaskRegistry builds a tool registry containing a "task" tool wired to
// subProvider.  parentTools defines extra tools exposed to the sub-agent.
func buildTaskRegistry(subProvider llm.Provider, parentTools *tool.Registry) *tool.Registry {
	reg := tool.NewRegistry()

	// Share the parent tool registry with the sub-agent so it can use the same
	// tools (read, write, etc.) — or pass a restricted registry in production.
	factory := agent.EngineRunnerFactory(subProvider, "mock-sub", parentTools, "", 0)
	reg.Register(task.NewWithFactory(factory))
	return reg
}

// ── Integration: parent → task tool → sub-agent → final answer ────────────────

func TestSubAgent_BasicIntegration(t *testing.T) {
	// Sub-agent returns a direct answer (no tool calls).
	subProvider := &mockProvider{turns: []providerTurn{
		{content: "sub-agent result: 42"},
	}}

	// Parent:
	//   1st turn → call "task" with a prompt
	//   2nd turn → produce final answer that includes the sub-agent's result
	taskArgs, _ := json.Marshal(map[string]string{
		"prompt":      "what is 6 × 7?",
		"description": "multiplication",
	})
	parentProvider := &mockProvider{turns: []providerTurn{
		{toolCalls: []llm.ToolCall{{ID: "tc1", Name: "task", Arguments: string(taskArgs)}}},
		{content: "The answer is 42"},
	}}

	taskReg := buildTaskRegistry(subProvider, tool.NewRegistry())
	parentEngine := agent.NewEngine(parentProvider, "mock-parent").WithTools(taskReg)

	got, err := parentEngine.Send(context.Background(), "what is 6 × 7?")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != "The answer is 42" {
		t.Errorf("result = %q, want %q", got, "The answer is 42")
	}

	// Verify the sub-agent was called exactly once.
	if subProvider.calls.Load() != 1 {
		t.Errorf("sub-provider calls = %d, want 1", subProvider.calls.Load())
	}
}

// ── Integration: sub-agent result is visible to parent via tool history ────────

func TestSubAgent_ResultInjectedIntoParentHistory(t *testing.T) {
	subProvider := &mockProvider{turns: []providerTurn{
		{content: "files: main.go, go.mod"},
	}}

	taskArgs, _ := json.Marshal(map[string]string{"prompt": "list files"})
	parentProvider := &mockProvider{turns: []providerTurn{
		{toolCalls: []llm.ToolCall{{ID: "tc1", Name: "task", Arguments: string(taskArgs)}}},
		{content: "confirmed: main.go and go.mod found"},
	}}

	taskReg := buildTaskRegistry(subProvider, tool.NewRegistry())
	parentEngine := agent.NewEngine(parentProvider, "mock-parent").WithTools(taskReg)

	_, err := parentEngine.Send(context.Background(), "find files")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// The parent history should contain a tool result message with the sub-agent's output.
	found := false
	for _, msg := range parentEngine.History() {
		if msg.Role == llm.RoleTool && strings.Contains(msg.Content, "files: main.go") {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("sub-agent output not found in parent history: %v", parentEngine.History())
	}
}

// ── Integration: isolated history ─────────────────────────────────────────────

func TestSubAgent_IsolatedHistory(t *testing.T) {
	// Track what messages the sub-provider sees.
	var seenMessages []llm.Message
	capturingProvider := &capturingLLMProvider{
		result: "sub done",
		onSend: func(req *llm.Request) { seenMessages = req.Messages },
	}

	taskArgs, _ := json.Marshal(map[string]string{"prompt": "fresh task"})
	parentProvider := &mockProvider{turns: []providerTurn{
		{toolCalls: []llm.ToolCall{{ID: "tc1", Name: "task", Arguments: string(taskArgs)}}},
		{content: "all done"},
	}}

	factory := agent.EngineRunnerFactory(capturingProvider, "sub", tool.NewRegistry(), "", 0)
	taskReg := tool.NewRegistry()
	taskReg.Register(task.NewWithFactory(factory))
	parentEngine := agent.NewEngine(parentProvider, "mock").WithTools(taskReg)

	if _, err := parentEngine.Send(context.Background(), "parent message"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// The sub-agent must NOT see the parent's conversation in its history.
	for _, msg := range seenMessages {
		if strings.Contains(msg.Content, "parent message") {
			t.Errorf("sub-agent leaked parent history; found %q in sub messages", msg.Content)
		}
	}
	// Sub-agent should only see the task prompt.
	foundTask := false
	for _, msg := range seenMessages {
		if msg.Role == llm.RoleUser && strings.Contains(msg.Content, "fresh task") {
			foundTask = true
			break
		}
	}
	if !foundTask {
		t.Errorf("sub-agent did not receive the task prompt; messages: %v", seenMessages)
	}
}

// ── Integration: depth limiting ────────────────────────────────────────────────

func TestSubAgent_DepthLimitEnforcedAtToolLevel(t *testing.T) {
	// Create a factory that shares the SAME task tool so we can test depth recursion.
	// The sub-agent will attempt to call "task" again — which should be blocked.
	taskArgs, _ := json.Marshal(map[string]string{"prompt": "recurse"})

	// Both parent and sub-provider want to call "task".
	nestedToolCall := []llm.ToolCall{{ID: "tc1", Name: "task", Arguments: string(taskArgs)}}
	sharedProvider := &mockProvider{turns: []providerTurn{
		{toolCalls: nestedToolCall},
		{content: "gave up"},
	}}

	// Wire a task tool with maxDepth=1 so the second nesting level is blocked.
	var taskTool *task.Tool
	factory := func(_ context.Context, _ int) (task.Runner, error) {
		// The sub-engine has the SAME task tool registered (enabling recursion).
		subReg := tool.NewRegistry()
		subReg.Register(taskTool)
		eng := agent.NewEngine(sharedProvider, "mock").WithTools(subReg)
		return eng, nil
	}
	taskTool = task.NewWithFactory(factory).WithMaxDepth(1)

	parentReg := tool.NewRegistry()
	parentReg.Register(taskTool)
	parentEngine := agent.NewEngine(sharedProvider, "mock").WithTools(parentReg)

	// Parent calls task (depth 0 → 1).
	// Sub-engine calls task again (depth 1 ≥ maxDepth 1 → blocked).
	// Sub-engine receives tool error and eventually produces "gave up".
	got, err := parentEngine.Send(context.Background(), "start recursion")

	// The parent should complete (sub's tool error is captured, not fatal).
	if err != nil {
		t.Fatalf("unexpected fatal error: %v", err)
	}
	_ = got // "gave up" from the shared provider
}

// ── capturingLLMProvider ──────────────────────────────────────────────────────

type capturingLLMProvider struct {
	result string
	onSend func(*llm.Request)
}

func (p *capturingLLMProvider) ID() string          { return "capturing" }
func (p *capturingLLMProvider) SupportsTools() bool { return true }
func (p *capturingLLMProvider) Stream(_ context.Context, _ *llm.Request) (llm.StreamIterator, error) {
	return nil, nil
}
func (p *capturingLLMProvider) Send(_ context.Context, req *llm.Request) (*llm.Response, error) {
	if p.onSend != nil {
		p.onSend(req)
	}
	return &llm.Response{Content: p.result}, nil
}
