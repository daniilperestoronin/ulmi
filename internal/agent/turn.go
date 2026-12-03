package agent

import (
	"context"
	"fmt"

	"github.com/daniilperestoronin/ulmi/internal/llm"
	"github.com/daniilperestoronin/ulmi/internal/tool"
)

// NextAction is what the shared loop should do after an assistant response.
type NextAction int

const (
	// NextStop ends the user turn (final text, wrap-up, or no tool calls).
	NextStop NextAction = iota
	// NextTools runs the tool batch and continues the loop.
	NextTools
)

// Observer receives loop progress. Headless Engine maps these to taskmgr;
// a no-op is correct when the caller does not need live events.
type Observer interface {
	OnUsage(ctx context.Context, u llm.Usage)
	OnAssistant(ctx context.Context, content string)
	OnToolResult(ctx context.Context, r tool.Result)
}

// NopObserver discards loop events.
type NopObserver struct{}

// OnUsage implements Observer.
func (NopObserver) OnUsage(context.Context, llm.Usage) {}

// OnAssistant implements Observer.
func (NopObserver) OnAssistant(context.Context, string) {}

// OnToolResult implements Observer.
func (NopObserver) OnToolResult(context.Context, tool.Result) {}

// LoopInput is the I/O adapter for RunLoop. Completer and ExecuteTools are
// the ports; Compact / BetweenRounds / Observer are optional.
type LoopInput struct {
	History       []llm.Message
	UserMsg       string
	Completer     Completer
	MaxLoops      int
	ToolsAttached bool
	WrapUp        bool
	BuildRequest  func(history []llm.Message, wrapUp bool) *llm.Request
	ExecuteTools  func(ctx context.Context, calls []llm.ToolCall) []tool.Result
	Compact       func([]llm.Message) []llm.Message
	BetweenRounds func(ctx context.Context, history []llm.Message, round int) ([]llm.Message, bool)
	Observer      Observer
}

// DecideNext reports whether the assistant turn should run tools or stop.
// wrapUp hides tools (cancel summary). Tool calls with no registry is an error.
func DecideNext(toolCalls []llm.ToolCall, toolsAttached, wrapUp bool) (NextAction, error) {
	if wrapUp || len(toolCalls) == 0 {
		return NextStop, nil
	}
	if !toolsAttached {
		return NextStop, fmt.Errorf("model requested tool calls but no tool registry is attached")
	}
	return NextTools, nil
}

// AfterToolRound applies MicroCompact, an optional compact hook, and the
// shared loop cap. Both Engine.RunLoop and the TUI tea.Cmd adapter call this
// after a tool batch so the step order is not copied.
func AfterToolRound(history []llm.Message, state *LoopState, compact func([]llm.Message) []llm.Message) ([]llm.Message, error) {
	history = tool.MicroCompact(history, tool.DefaultMicroCompactOptions())
	if compact != nil {
		history = compact(history)
	}
	if err := state.AfterTools(); err != nil {
		return history, err
	}
	return history, nil
}

type roundOut struct {
	content string
	history []llm.Message
	usage   llm.Usage
	done    bool
}

// RunLoop is the shared agent-turn orchestration: user msg → complete →
// usage → tools? → compact → AfterTools → repeat. Engine is a thin caller;
// the TUI keeps its tea.Cmd stream adapter and calls DecideNext / AfterToolRound
// for the same steps.
func RunLoop(ctx context.Context, in LoopInput) (string, []llm.Message, llm.Usage, error) {
	obs := in.Observer
	if obs == nil {
		obs = NopObserver{}
	}
	history := append(append([]llm.Message(nil), in.History...), llm.Message{
		Role:    llm.RoleUser,
		Content: in.UserMsg,
	})
	state := LoopState{MaxLoops: in.MaxLoops}
	wrapUp := in.WrapUp
	var usage llm.Usage

	for {
		if err := ctx.Err(); err != nil {
			return "", history, usage, err
		}
		history, wrapUp = applyBetweenRounds(ctx, in, history, state.Round, wrapUp)
		out, err := stepRound(ctx, in, obs, history, &state, wrapUp)
		usage = usage.Add(out.usage)
		history = out.history
		if err != nil {
			return out.content, history, usage, err
		}
		if out.done {
			return out.content, history, usage, nil
		}
	}
}

func applyBetweenRounds(ctx context.Context, in LoopInput, history []llm.Message, round int, wrapUp bool) ([]llm.Message, bool) {
	if in.BetweenRounds == nil || round == 0 {
		return history, wrapUp
	}
	next, extra := in.BetweenRounds(ctx, history, round)
	return next, wrapUp || extra
}

func stepRound(ctx context.Context, in LoopInput, obs Observer, history []llm.Message, state *LoopState, wrapUp bool) (roundOut, error) {
	req := in.BuildRequest(history, wrapUp)
	resp, err := in.Completer.Complete(ctx, req)
	if err != nil {
		return roundOut{history: history}, fmt.Errorf("provider send (loop %d): %w", state.Round+1, err)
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

	next, err := DecideNext(resp.ToolCalls, in.ToolsAttached, wrapUp)
	if err != nil {
		return roundOut{content: resp.Content, history: history, usage: resp.Usage, done: true}, err
	}
	if next == NextStop {
		return roundOut{content: resp.Content, history: history, usage: resp.Usage, done: true}, nil
	}

	results := in.ExecuteTools(ctx, resp.ToolCalls)
	for _, r := range results {
		obs.OnToolResult(ctx, r)
		history = append(history, llm.Message{
			Role:       llm.RoleTool,
			Content:    tool.LimitResultForModel(r.ToolName, r.Output, r.IsError),
			ToolCallID: r.CallID,
		})
	}
	history, err = AfterToolRound(history, state, in.Compact)
	if err != nil {
		return roundOut{history: history, usage: resp.Usage}, err
	}
	return roundOut{history: history, usage: resp.Usage}, nil
}
