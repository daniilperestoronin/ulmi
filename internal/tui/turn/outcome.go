package turn

import (
	"context"
	"slices"

	"github.com/daniilperestoronin/ulmi/internal/llm"
	"github.com/daniilperestoronin/ulmi/internal/permission"
	"github.com/daniilperestoronin/ulmi/internal/snapshot"
	"github.com/daniilperestoronin/ulmi/internal/tool"
)

// StreamDoneInput is the policy + env OnStreamDone needs. App fills it after
// flushing token buffers and recording usage; Turn must not read App.
type StreamDoneInput struct {
	Usage         llm.Usage
	ToolCalls     []llm.ToolCall
	AssistantText string // already flushed from chat or pending buffer
	ToolsAttached bool
	WrapUp        bool
	Eval          PermEval
}

// ToolsDoneInput is handed to OnToolsDone after App has applied tool chrome
// (chat cards, tool-role history). History is an App-owned snapshot; Turn
// returns the next slice on the outcome.
type ToolsDoneInput struct {
	Results []tool.Result
	Calls   []llm.ToolCall
	History []llm.Message
}

// ToolEnv is the execution environment for a tool batch. Ctx is the stream
// context, or App.Context() if the stream has already ended.
type ToolEnv struct {
	Ctx       context.Context
	Workspace string
	Tools     *tool.Registry
	Snapshot  *snapshot.Manager
}

// NewToolEnv picks the stream ctx, or fallback when the stream has ended.
func NewToolEnv(streamCtx, fallback context.Context, workspace string, tools *tool.Registry, snap *snapshot.Manager) ToolEnv {
	ctx := streamCtx
	if ctx == nil {
		ctx = fallback
	}
	return ToolEnv{Ctx: ctx, Workspace: workspace, Tools: tools, Snapshot: snap}
}

// RestoreAllowedTools reapplies a captured custom-command tool allowlist.
func RestoreAllowedTools(current, saved []string, wasNil, ok bool) ([]string, bool) {
	if !ok {
		return current, false
	}
	if wasNil {
		return nil, true
	}
	return slices.Clone(saved), true
}

// PermEval pre-screens a tool call. App supplies evaluatePermission.
type PermEval func(llm.ToolCall) (permission.Level, string)

// OutcomeKind tags Outcome. Only the fields listed per kind are valid.
type OutcomeKind int

const (
	// OutcomeNone is the zero value; App must not apply chrome for it.
	OutcomeNone OutcomeKind = iota
	// OutcomeNeedConfirm reports Allow, Ask, Denied, and Calls.
	OutcomeNeedConfirm
	// OutcomeNeedTools reports Allow, Denied, Calls, and Labels.
	OutcomeNeedTools
	// OutcomeStreamBash reports BashCall, BashOthers, BashPre, and BashOrig.
	OutcomeStreamBash
	// OutcomeTurnStop reports Assistant and History.
	OutcomeTurnStop
	// OutcomeError reports Err.
	OutcomeError
	// OutcomeContinueStream reports History and Reopen.
	OutcomeContinueStream
)

// Outcome is one tagged result from OnStreamDone / OnToolsDone plus an
// optional tea.Cmd (batch listen, open stream, spinner tick). Chrome fields
// are data; App.applyTurnOutcome is the only mutator of chat/overlay/sess.
type Outcome struct {
	Kind OutcomeKind

	// NeedConfirm / NeedTools
	Allow  []llm.ToolCall
	Ask    []AskItem
	Denied []tool.Result
	Calls  []llm.ToolCall // original order for history
	Labels []string       // invoke lines for App.chat; Turn does not AddMessage

	// StreamBash (PTY path — not a flag on NeedTools)
	BashCall   llm.ToolCall
	BashOthers []llm.ToolCall
	BashPre    []tool.Result
	BashOrig   []llm.ToolCall

	// TurnStop (stream done, or loop cap from OnToolsDone)
	Assistant llm.Message
	History   []llm.Message // App assigns sess.history; Turn does not

	// Error (DecideNext / AfterToolRound)
	Err error

	// Continue after tools (open next LLM stream)
	Reopen bool
}
