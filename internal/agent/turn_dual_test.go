package agent_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/agent"
	"github.com/daniilperestoronin/ulmi/internal/llm"
	"github.com/daniilperestoronin/ulmi/internal/tool"
)

// stepLog records orchestration step names so Engine.RunLoop can be compared
// with the TUI-style DecideNext + AfterToolRound sequence.
type stepLog struct {
	steps []string
}

func (l *stepLog) add(name string) {
	l.steps = append(l.steps, name)
}

type loggingObserver struct {
	log *stepLog
}

func (o loggingObserver) OnUsage(context.Context, llm.Usage) { o.log.add("usage") }

func (o loggingObserver) OnAssistant(context.Context, string) { o.log.add("assistant") }

func (o loggingObserver) OnToolResult(context.Context, tool.Result) { o.log.add("tool_result") }

type loggingCompleter struct {
	log  *stepLog
	resp *llm.Response
}

func (c loggingCompleter) Complete(context.Context, *llm.Request) (*llm.Response, error) {
	c.log.add("complete")
	return c.resp, nil
}

func dualPathLoopInput(log *stepLog, maxLoops int) agent.LoopInput {
	call := []llm.ToolCall{{ID: "1", Name: "echo", Arguments: `{}`}}
	return agent.LoopInput{
		UserMsg: "go",
		Completer: loggingCompleter{
			log: log,
			resp: &llm.Response{
				Content:   "calling",
				ToolCalls: call,
				Usage:     llm.Usage{OutputTokens: 1},
			},
		},
		MaxLoops:      maxLoops,
		ToolsAttached: true,
		BuildRequest: func(h []llm.Message, _ bool) *llm.Request {
			return &llm.Request{Messages: h}
		},
		ExecuteTools: func(_ context.Context, calls []llm.ToolCall) []tool.Result {
			log.add("tools")
			out := make([]tool.Result, len(calls))
			for i, c := range calls {
				out[i] = tool.Result{ToolName: c.Name, CallID: c.ID, Output: "ok"}
			}
			return out
		},
		Compact: func(h []llm.Message) []llm.Message {
			log.add("compact")
			return h
		},
		Observer: loggingObserver{log: log},
	}
}

// runTUIStyleLoop mirrors the TUI tea.Cmd adapter: complete → DecideNext →
// tools → AfterToolRound. It does not call RunLoop.
func runTUIStyleLoop(ctx context.Context, in agent.LoopInput) error {
	obs := in.Observer
	if obs == nil {
		obs = agent.NopObserver{}
	}
	history := append(append([]llm.Message(nil), in.History...), llm.Message{
		Role:    llm.RoleUser,
		Content: in.UserMsg,
	})
	state := agent.LoopState{MaxLoops: in.MaxLoops}
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		resp, err := in.Completer.Complete(ctx, in.BuildRequest(history, false))
		if err != nil {
			return err
		}
		obs.OnUsage(ctx, resp.Usage)
		history = append(history, llm.Message{
			Role:      llm.RoleAssistant,
			Content:   resp.Content,
			ToolCalls: resp.ToolCalls,
		})
		if resp.Content != "" {
			obs.OnAssistant(ctx, resp.Content)
		}
		next, err := agent.DecideNext(resp.ToolCalls, in.ToolsAttached, false)
		if err != nil {
			return err
		}
		if next == agent.NextStop {
			return nil
		}
		for _, r := range in.ExecuteTools(ctx, resp.ToolCalls) {
			obs.OnToolResult(ctx, r)
			history = append(history, llm.Message{
				Role:       llm.RoleTool,
				Content:    r.Output,
				ToolCallID: r.CallID,
			})
		}
		history, err = agent.AfterToolRound(history, &state, in.Compact)
		if err != nil {
			return err
		}
	}
}

func TestRunLoop_MatchesTUIStyleDecideNextAfterToolRound(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		maxLoops int
	}{
		{name: "cap_after_2_tool_rounds", maxLoops: 2},
		{name: "cap_after_3_tool_rounds", maxLoops: 3},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			engineLog := &stepLog{}
			_, _, _, engineErr := agent.RunLoop(t.Context(), dualPathLoopInput(engineLog, tt.maxLoops))
			assertLoopCap(t, engineErr)

			tuiLog := &stepLog{}
			tuiErr := runTUIStyleLoop(t.Context(), dualPathLoopInput(tuiLog, tt.maxLoops))
			assertLoopCap(t, tuiErr)

			if !slices.Equal(engineLog.steps, tuiLog.steps) {
				t.Fatalf("step order diverged\nRunLoop: %v\nTUI-style: %v", engineLog.steps, tuiLog.steps)
			}
			wantRound := make([]string, 0, tt.maxLoops*6)
			for range tt.maxLoops {
				wantRound = append(wantRound, "complete", "usage", "assistant", "tools", "tool_result", "compact")
			}
			if !slices.Equal(engineLog.steps, wantRound) {
				t.Fatalf("steps = %v, want %v (compact before AfterTools cap)", engineLog.steps, wantRound)
			}
		})
	}
}

func assertLoopCap(t *testing.T, err error) {
	t.Helper()
	if err == nil {
		t.Fatal("expected loop cap error")
	}
	if !strings.Contains(err.Error(), "iterations") {
		t.Fatalf("err = %v, want iterations cap", err)
	}
}
