package turn

import (
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/agent"
	"github.com/daniilperestoronin/ulmi/internal/llm"
	"github.com/daniilperestoronin/ulmi/internal/permission"
)

func TestTurn_OnStreamDone_Table(t *testing.T) {
	t.Parallel()
	ask := func(llm.ToolCall) (permission.Level, string) { return permission.Ask, "ls" }
	deny := func(llm.ToolCall) (permission.Level, string) { return permission.Deny, "x" }
	call := llm.ToolCall{ID: "1", Name: "bash"}

	tests := []struct {
		name string
		in   StreamDoneInput
		kind OutcomeKind
	}{
		{name: "stop", in: StreamDoneInput{AssistantText: "done"}, kind: OutcomeTurnStop},
		{
			name: "need tools",
			in:   StreamDoneInput{ToolCalls: []llm.ToolCall{call}, ToolsAttached: true, AssistantText: "c"},
			kind: OutcomeNeedTools,
		},
		{
			name: "confirm",
			in:   StreamDoneInput{ToolCalls: []llm.ToolCall{call}, ToolsAttached: true, Eval: ask},
			kind: OutcomeNeedConfirm,
		},
		{
			name: "deny still need tools",
			in:   StreamDoneInput{ToolCalls: []llm.ToolCall{call}, ToolsAttached: true, Eval: deny},
			kind: OutcomeNeedTools,
		},
		{
			name: "error no registry",
			in:   StreamDoneInput{ToolCalls: []llm.ToolCall{call}, ToolsAttached: false},
			kind: OutcomeError,
		},
		{
			name: "wrap-up stops",
			in:   StreamDoneInput{ToolCalls: []llm.ToolCall{call}, ToolsAttached: true, WrapUp: true},
			kind: OutcomeTurnStop,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			tr := New()
			out, _ := tr.OnStreamDone(tt.in)
			if out.Kind != tt.kind {
				t.Fatalf("Kind = %d, want %d", out.Kind, tt.kind)
			}
		})
	}
}

func TestTurn_OnToolsDone_Table(t *testing.T) {
	t.Parallel()
	hist := []llm.Message{{Role: llm.RoleUser, Content: "q"}}
	tests := []struct {
		name  string
		round int
		max   int
		kind  OutcomeKind
	}{
		{name: "continue", round: 0, max: 5, kind: OutcomeContinueStream},
		{name: "max loops", round: 2, max: 3, kind: OutcomeError},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			tr := New()
			tr.Stream.AgentLoop = agent.LoopState{Round: tt.round, MaxLoops: tt.max}
			out, cmd := tr.OnToolsDone(ToolsDoneInput{History: hist})
			if cmd != nil {
				t.Fatal("OnToolsDone must not return a cmd")
			}
			if out.Kind != tt.kind {
				t.Fatalf("Kind = %d, want %d", out.Kind, tt.kind)
			}
			if out.History == nil {
				t.Fatal("must return history by value")
			}
		})
	}
}
