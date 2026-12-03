package bash

import (
	"fmt"
	"io"

	"github.com/daniilperestoronin/ulmi/internal/llm"
	"github.com/daniilperestoronin/ulmi/internal/theme"
	"github.com/daniilperestoronin/ulmi/internal/tool"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/strip"
)

// TerminalExitCode is the PTY widget exit code (0 or 1).
func TerminalExitCode(msg strip.BashDoneMsg) int {
	if msg.IsError {
		return 1
	}
	return 0
}

// DoneExitCode maps a PTY completion onto a process exit code.
func DoneExitCode(msg strip.BashDoneMsg) int {
	if msg.ErrMsg == "aborted by user" {
		return 130
	}
	return TerminalExitCode(msg)
}

// ResultFromDone builds the bash tool result for the agent loop.
func ResultFromDone(msg strip.BashDoneMsg) tool.Result {
	r := tool.Result{
		CallID:   msg.CallID,
		ToolName: "bash",
		Output:   msg.Output,
		IsError:  msg.IsError,
	}
	if msg.IsError && msg.ErrMsg != "" {
		r.Output = fmt.Sprintf("error: %s", msg.ErrMsg)
		if msg.Output != "" {
			r.Output = msg.Output + "\n" + r.Output
		}
	}
	return r
}

// UserShellChat formats the "!" completion for the transcript.
func UserShellChat(msg strip.BashDoneMsg) (prefix, output string, exitCode int) {
	exitCode = 0
	if msg.IsError {
		exitCode = 1
	}
	output = msg.Output
	if msg.IsError && msg.ErrMsg != "" {
		if output != "" {
			output = output + "\nerror: " + msg.ErrMsg
		} else {
			output = "error: " + msg.ErrMsg
		}
	}
	prefix = "✓"
	if msg.IsError {
		prefix = "⚠"
	}
	return prefix, output, exitCode
}

// AgentDone is the bash-tool batch remaining after a PTY completion.
type AgentDone struct {
	Result     tool.Result
	Orig       []llm.ToolCall
	Other      []llm.ToolCall
	AllResults []tool.Result
}

// TakeAgentDone snapshots pending results and clears the in-flight PTY batch.
func (b *State) TakeAgentDone(msg strip.BashDoneMsg) AgentDone {
	result := ResultFromDone(msg)
	all := append(append([]tool.Result(nil), b.PendingResults...), result)
	orig, other := b.OrigCalls, b.OtherCalls
	b.ResetAfterDone()
	return AgentDone{Result: result, Orig: orig, Other: other, AllResults: all}
}

// UserBusyNotice is the chat line when "!" cannot start, or empty when it can.
func UserBusyNotice(streaming, running bool, command string) string {
	if streaming {
		return "⚠  Cannot run shell commands while the agent is generating."
	}
	if running {
		return "⚠  A command is already running — /ps to manage shells"
	}
	if command == "" {
		return "Type a command after !, e.g. ! git status"
	}
	return ""
}

// BeginUser attaches a PTY widget for a user "!" command.
func (b *State) BeginUser(tm *strip.TerminalModel, command string) {
	if b == nil {
		return
	}
	b.Terminal = tm
	b.Mode = ModeUser
	b.UserCommand = command
}

// BeginAgent attaches a PTY widget for an agent bash tool call.
func (b *State) BeginAgent(tm *strip.TerminalModel, orig, other []llm.ToolCall, pre []tool.Result) {
	if b == nil {
		return
	}
	b.Terminal = tm
	b.Mode = ModeAgent
	b.OrigCalls = orig
	b.OtherCalls = other
	b.PendingResults = pre
}

// ToolBatch is leftover tool calls and results carried across a PTY bash call.
type ToolBatch struct {
	Orig  []llm.ToolCall
	Other []llm.ToolCall
	Pre   []tool.Result
}

// StartAgentPTY opens stdin and attaches a PTY widget for an agent bash call.
func (b *State) StartAgentPTY(shellName, subject, callID string, width int, batch ToolBatch) io.Reader {
	pr := b.OpenStdinPipe()
	tm := strip.NewTerminalModel(shellName, subject, callID, width)
	b.BeginAgent(&tm, batch.Orig, batch.Other, batch.Pre)
	return pr
}

// StartUserPTY attaches a PTY widget and stdin pipe for a user "!" command.
func (b *State) StartUserPTY(shellName, command, callID string, width int) io.Reader {
	tm := strip.NewTerminalModel(shellName, command, callID, width)
	b.BeginUser(&tm, command)
	return b.OpenStdinPipe()
}

// FinishLive paints the PTY after an agent or user shell completes.
func (b *State) FinishLive(msg strip.BashDoneMsg, th theme.Theme) Outcome {
	if b == nil || b.Terminal == nil {
		return Outcome{}
	}
	b.Terminal.Finish(TerminalExitCode(msg), msg.IsError, msg.ErrMsg)
	return b.InlinePaint(th)
}

// ClearShells drops tracked /ps sessions.
func (b *State) ClearShells() {
	if b != nil && b.ShellMgr != nil {
		b.ShellMgr.Clear()
	}
}

// AbortRunning finishes the live PTY, cancels the shell session, and clears stdin.
func (b *State) AbortRunning(th theme.Theme) Outcome {
	if b == nil {
		return Outcome{}
	}
	var out Outcome
	if b.Terminal != nil {
		id := b.Terminal.CallID()
		b.Terminal.Finish(130, true, "aborted by user")
		out = b.InlinePaint(th)
		if b.ShellMgr != nil {
			b.ShellMgr.Cancel(id)
		}
	}
	b.CloseStdinPipe()
	b.PID = 0
	return out
}
