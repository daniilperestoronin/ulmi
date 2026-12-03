package agent_test

import (
	"context"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/agent"
	"github.com/daniilperestoronin/ulmi/internal/llm"
)

func TestDecideNext(t *testing.T) {
	t.Parallel()

	calls := []llm.ToolCall{{ID: "1", Name: "bash"}}
	tests := []struct {
		name     string
		calls    []llm.ToolCall
		attached bool
		wrapUp   bool
		want     agent.NextAction
		wantErr  bool
	}{
		{name: "no_calls", want: agent.NextStop},
		{name: "wrap_up", calls: calls, attached: true, wrapUp: true, want: agent.NextStop},
		{name: "tools", calls: calls, attached: true, want: agent.NextTools},
		{name: "missing_registry", calls: calls, want: agent.NextStop, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := agent.DecideNext(tt.calls, tt.attached, tt.wrapUp)
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
			if got != tt.want {
				t.Fatalf("action = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestAfterToolRound_CapsLoops(t *testing.T) {
	t.Parallel()

	state := agent.LoopState{Round: 2, MaxLoops: 3}
	if _, err := agent.AfterToolRound(nil, &state, nil); err == nil {
		t.Fatal("expected cap error")
	}
	if state.Round != 3 {
		t.Fatalf("Round = %d, want 3", state.Round)
	}
}

func TestAfterToolRound_RunsCompactHook(t *testing.T) {
	t.Parallel()

	called := false
	hist := []llm.Message{{Role: llm.RoleUser, Content: "hi"}}
	out, err := agent.AfterToolRound(hist, &agent.LoopState{MaxLoops: 5}, func(h []llm.Message) []llm.Message {
		called = true
		return h
	})
	if err != nil {
		t.Fatal(err)
	}
	if !called {
		t.Fatal("compact hook must run")
	}
	if len(out) != 1 {
		t.Fatalf("len = %d, want 1", len(out))
	}
}

type scriptedCompleter struct {
	resp *llm.Response
	err  error
}

func (c scriptedCompleter) Complete(context.Context, *llm.Request) (*llm.Response, error) {
	return c.resp, c.err
}

func TestRunLoop_StopsWithoutTools(t *testing.T) {
	t.Parallel()

	content, hist, usage, err := agent.RunLoop(t.Context(), agent.LoopInput{
		UserMsg:   "hi",
		Completer: scriptedCompleter{resp: &llm.Response{Content: "hello", Usage: llm.Usage{OutputTokens: 3}}},
		BuildRequest: func(h []llm.Message, _ bool) *llm.Request {
			return &llm.Request{Messages: h}
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if content != "hello" {
		t.Fatalf("content = %q, want hello", content)
	}
	if usage.OutputTokens != 3 {
		t.Fatalf("usage.OutputTokens = %d, want 3", usage.OutputTokens)
	}
	if len(hist) != 2 {
		t.Fatalf("history len = %d, want 2", len(hist))
	}
	if hist[0].Role != llm.RoleUser || hist[1].Role != llm.RoleAssistant {
		t.Fatalf("roles = %s %s", hist[0].Role, hist[1].Role)
	}
}
