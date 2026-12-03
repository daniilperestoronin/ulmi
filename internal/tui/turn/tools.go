package turn

import (
	"context"
	"encoding/json"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/daniilperestoronin/ulmi/internal/llm"
	"github.com/daniilperestoronin/ulmi/internal/permission"
	"github.com/daniilperestoronin/ulmi/internal/snapshot"
	"github.com/daniilperestoronin/ulmi/internal/taskmgr"
	"github.com/daniilperestoronin/ulmi/internal/tool"
)

// Tool-batch inventory (stream.go / toolrun.go / toolresults.go):
//
//	Turn mutates: ToolExecEvents, Stream.ToolRunning (BeginTools/EndTools),
//	CallCache (duplicate bash), Stream.Ctx values via ToolExecContext.
//	SessionRuntime mutates: stats.toolCallCount / turnAcc.nTools.
//	App chrome only: chat invoke/deny labels, spinner, confirm overlay,
//	bash TerminalModel / PTY. Permission Evaluate stays on App (perm bucket).
//	processToolResults / addToolChatMessage stay on App (chat cards).

// HandleToolCalls pre-screens permissions and returns NeedConfirm or NeedTools.
// Chat labels, deny lines, stats, and the confirm overlay stay on App.
func (t *Turn) HandleToolCalls(calls []llm.ToolCall, eval PermEval) Outcome {
	if eval == nil {
		eval = allowAllPerm
	}
	toAllow, toAsk, denied := ScreenToolCalls(calls, eval)
	if len(toAsk) > 0 {
		return Outcome{
			Kind:   OutcomeNeedConfirm,
			Allow:  toAllow,
			Ask:    toAsk,
			Denied: denied,
			Calls:  calls,
		}
	}
	return Outcome{
		Kind:   OutcomeNeedTools,
		Allow:  toAllow,
		Denied: denied,
		Calls:  calls,
	}
}

func allowAllPerm(llm.ToolCall) (permission.Level, string) {
	return permission.Allow, ""
}

// ScreenToolCalls splits calls into allow / ask / deny using eval.
// Deny results carry no chat text; the caller renders chrome.
func ScreenToolCalls(
	calls []llm.ToolCall,
	eval PermEval,
) (toAllow []llm.ToolCall, toAsk []AskItem, denied []tool.Result) {
	for _, call := range calls {
		lvl, subject := eval(call)
		switch lvl {
		case permission.Allow:
			toAllow = append(toAllow, call)
		case permission.Ask:
			toAsk = append(toAsk, AskItem{Call: call, Subject: subject})
		case permission.Deny:
			denied = append(denied, tool.Result{
				CallID:   call.ID,
				ToolName: call.Name,
				Output:   "permission denied",
				IsError:  true,
			})
		}
	}
	return toAllow, toAsk, denied
}

// ExecuteToolsCmdWithResults runs calls after any precomputed results (denies, duplicates).
func (t *Turn) ExecuteToolsCmdWithResults(env ToolEnv, calls []llm.ToolCall, pre []tool.Result) (Outcome, tea.Cmd) {
	if len(calls) == 0 {
		return Outcome{}, func() tea.Msg { return ToolsExecutedMsg{Results: pre} }
	}
	return t.ExecuteToolsCmd(env, calls, pre)
}

// ExecuteToolsCmd splits a streaming bash call from a silent batch and starts execution.
func (t *Turn) ExecuteToolsCmd(env ToolEnv, calls []llm.ToolCall, pre []tool.Result) (Outcome, tea.Cmd) {
	bashCall, otherCalls := splitStreamingToolCall(env.Tools, calls)
	origCalls := append([]llm.ToolCall(nil), calls...)

	if bashCall != nil {
		if t.CallCache != nil && t.CallCache.Seen(bashCall.Name, json.RawMessage(bashCall.Arguments)) {
			return t.executeDuplicateBash(*bashCall, otherCalls, origCalls, pre, env)
		}
		return Outcome{
			Kind:       OutcomeStreamBash,
			BashCall:   *bashCall,
			BashOthers: otherCalls,
			BashPre:    pre,
			BashOrig:   origCalls,
		}, nil
	}

	return Outcome{}, t.startToolBatch(env, calls, origCalls, pre, true)
}

// ToolExecContext attaches workspace, trackers, snapshot, and optional
// progress events onto env.Ctx (stream ctx, or App.Context() if the stream ended).
// A missing context is replaced with an already-canceled ctx so quit cannot
// leave tool work running on context.Background().
func (t *Turn) ToolExecContext(env ToolEnv, events chan<- tea.Msg) context.Context {
	ctx := env.Ctx
	if ctx == nil && t != nil && t.Stream != nil {
		ctx = t.Stream.Ctx
	}
	if ctx == nil {
		ctx = canceledContext()
	}
	if env.Workspace != "" {
		ctx = tool.WithWorkspace(ctx, env.Workspace)
	}
	if t.ReadTracker != nil {
		ctx = tool.WithReadTracker(ctx, t.ReadTracker)
	} else {
		ctx = tool.EnsureReadTracker(ctx)
	}
	if t.CallCache != nil {
		ctx = tool.WithCallCache(ctx, t.CallCache)
	} else {
		ctx = tool.EnsureCallCache(ctx)
	}
	if env.Snapshot != nil {
		ctx = snapshot.WithManager(ctx, env.Snapshot)
	}
	if events != nil {
		ctx = taskmgr.WithProgress(ctx, func(phase, detail string) {
			select {
			case events <- ToolProgressMsg{Phase: phase, Detail: detail}:
			default:
			}
		})
	}
	return ctx
}

func (t *Turn) executeDuplicateBash(
	bashCall llm.ToolCall,
	otherCalls, origCalls []llm.ToolCall,
	pre []tool.Result,
	env ToolEnv,
) (Outcome, tea.Cmd) {
	dup := tool.DuplicateResult(bashCall.ID, bashCall.Name)
	preWithDup := append(append([]tool.Result(nil), pre...), dup)
	if len(otherCalls) == 0 {
		return Outcome{}, func() tea.Msg {
			return ToolsExecutedMsg{Results: preWithDup, Calls: origCalls}
		}
	}
	return Outcome{}, t.startToolBatch(env, otherCalls, origCalls, preWithDup, false)
}

// startToolBatch runs ExecuteAll on a goroutine and listens on toolExecEvents.
// progressEvents attaches a taskmgr progress sink when true (non-bash batch).
// App is responsible for beginToolRun and spinner.Tick.
func (t *Turn) startToolBatch(
	env ToolEnv,
	calls, origCalls []llm.ToolCall,
	pre []tool.Result,
	progressEvents bool,
) tea.Cmd {
	events := make(chan tea.Msg, ToolExecEventBuf)
	reg := env.Tools
	var progress chan tea.Msg
	if progressEvents {
		progress = events
	}
	ctx := t.ToolExecContext(env, progress)
	go func() {
		defer close(events)
		results := reg.ExecuteAll(ctx, calls)
		events <- ToolsExecutedMsg{Results: append(pre, results...), Calls: origCalls}
	}()
	t.ToolExecEvents = events
	return tea.Batch(t.ToolListenCmd(), t.ToolSoftTimeoutCmd())
}

// ToolListenCmd reads the next event from the in-flight tool-batch channel.
func (t *Turn) ToolListenCmd() tea.Cmd {
	events := t.ToolExecEvents
	if events == nil {
		return nil
	}
	return func() tea.Msg {
		msg, ok := <-events
		if !ok {
			return nil
		}
		return msg
	}
}

// ToolSoftTimeoutCmd enables follow-up queuing after a long foreground run.
func (t *Turn) ToolSoftTimeoutCmd() tea.Cmd {
	return tea.Tick(AutoBackgroundAfter, func(time.Time) tea.Msg {
		return ToolSoftTimeoutMsg{}
	})
}

func canceledContext() context.Context {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	return ctx
}

// RememberCall records a completed tool invocation in the call cache.
func RememberCall(cache *tool.CallCache, orig []llm.ToolCall, callID string) {
	if cache == nil {
		return
	}
	for _, c := range orig {
		if c.ID == callID {
			cache.Remember(c.Name, json.RawMessage(c.Arguments))
			return
		}
	}
}

// ToolBatch is leftover tool calls and results after a PTY bash call finishes.
type ToolBatch struct {
	Orig  []llm.ToolCall
	Other []llm.ToolCall
	Pre   []tool.Result
}

// RemainingToolsCmd runs leftover tool calls after a PTY bash call finishes.
func RemainingToolsCmd(ctx context.Context, reg *tool.Registry, batch ToolBatch) tea.Cmd {
	if reg == nil {
		return func() tea.Msg {
			return ToolsExecutedMsg{Results: batch.Pre, Calls: batch.Orig}
		}
	}
	return func() tea.Msg {
		return ToolsExecutedMsg{Results: append(batch.Pre, reg.ExecuteAll(ctx, batch.Other)...), Calls: batch.Orig}
	}
}
