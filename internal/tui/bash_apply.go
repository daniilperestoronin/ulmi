package tui

import (
	"context"
	"fmt"
	"io"

	tea "charm.land/bubbletea/v2"

	"github.com/daniilperestoronin/ulmi/internal/llm"
	"github.com/daniilperestoronin/ulmi/internal/session"
	"github.com/daniilperestoronin/ulmi/internal/shellsessions"
	tuibash "github.com/daniilperestoronin/ulmi/internal/tui/bash"
	tuioverlay "github.com/daniilperestoronin/ulmi/internal/tui/overlay"
	"github.com/daniilperestoronin/ulmi/internal/tui/proj"
	"github.com/daniilperestoronin/ulmi/internal/tui/shell"
	tueturn "github.com/daniilperestoronin/ulmi/internal/tui/turn"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/strip"
)

var handleUserShell = func(a App, command string) (tea.Model, tea.Cmd) {
	if notice := tuibash.UserBusyNotice(a.turn.Stream.Streaming, a.bash.Running(), command); notice != "" {
		a.chat.AddMessage("tool", notice)
		return a, nil
	}
	a.sess.EnsureID()
	a.sess.EnsureTitle("!" + command)
	a.chat.AddMessage("user", "! "+command)
	callID := "user-shell-" + session.NewID()
	shellName := shellDisplayName(a)
	pr := a.bash.StartUserPTY(shellName, command, callID, a.width)
	a = a.applyBashOutcome(a.bash.InlinePaint(a.Theme()))
	registerShellSession(a, callID, shellName, command, shellsessions.SourceUser)
	a = beginToolRun(a)
	ctx, cancel := context.WithCancel(a.Context())
	a.bash.StreamCtx = ctx
	a.bash.StreamCancel = cancel
	events := make(chan tea.Msg, 64)
	a.bash.Events = events
	return a, tea.Batch(startUserShellStreamCmd(a, command, callID, pr, events), a.turn.ToolSoftTimeoutCmd(), a.spinner.Tick)
}

var handleUserShellDone = func(a App, msg strip.BashDoneMsg) (tea.Model, tea.Cmd) {
	command := a.bash.UserCommand
	prefix, output, exitCode := tuibash.UserShellChat(msg)
	a = a.applyBashOutcome(tuibash.ClearInlineConfirm())
	a.bash.Cleanup()
	a = endToolRun(a)
	a.chat.AddMessage("tool", fmt.Sprintf("%s bash: %s\n%s", prefix, command, output))
	histOutput := shell.TruncateOutput(output, a.shellMode.MaxOutputLinesOrDefault())
	a.sess.AppendUser(shell.FormatHistoryEntry(command, histOutput, exitCode, msg.IsError))
	a = refreshContextUsed(a)
	if a.shellMode.ShouldRespondToOutput() {
		a.chat.AddMessage("assistant", "")
		a = beginStream(a)
		a, openCmd := openNextStream(a)
		return a, tea.Batch(openCmd, a.spinner.Tick, saveSessionCmd(a))
	}
	return a, saveSessionCmd(a)
}

var refreshPsOverlay = func(a App) tea.Model {
	if a.bash.ShellMgr != nil {
		a.overlay.PsView.SetSessions(proj.ShellItemsFrom(a.bash.ShellMgr.List()))
	}
	return a
}

var registerShellSession = func(a App, id, shell, command string, source shellsessions.Source) {
	a.bash.Register(id, shell, command, source)
}

var syncPsOverlaySessions = func(a App) {
	if a.overlay.Showing(tuioverlay.Ps) && a.bash.ShellMgr != nil {
		a.overlay.PsView.SetSessions(proj.ShellItemsFrom(a.bash.ShellMgr.List()))
	}
}

var handlePsKill = func(a App, id string) (tea.Model, tea.Cmd) {
	live := a.bash.Kill(id)
	syncPsOverlaySessions(a)
	if live {
		return abortBash(a)
	}
	return a, nil
}

// applyBashOutcome is the named chrome-apply point for bash.Outcome.
func (a App) applyBashOutcome(out BashOutcome) App {
	if out.ClearInline {
		a.chat.ClearInlineConfirm()
	}
	if out.InlineConfirm != "" {
		a.chat.SetInlineConfirm(out.InlineConfirm)
	}
	return a
}

func bashListenCmd(events <-chan tea.Msg) tea.Cmd {
	return tuibash.ListenCmd(events)
}

var startUserShellStreamCmd = func(a App, command, callID string, stdinReader io.Reader, events chan tea.Msg) tea.Cmd {
	reg := a.deps.allTools
	if reg == nil {
		reg = a.deps.tools
	}
	return tuibash.StartUserShell(tuibash.StreamEnv{
		Ctx: a.bash.StreamContext(a.Context()), Tools: reg, Listen: events,
	}, command, callID, stdinReader, events)
}

var writeBashStdin = func(a App, id string, data []byte) {
	a.bash.WriteStdin(id, data, interruptProcessGroup)
}

var finishShellSession = func(a App, msg strip.BashDoneMsg) {
	if a.bash.ShellMgr == nil {
		return
	}
	a.bash.ShellMgr.Finish(msg.CallID, tuibash.DoneExitCode(msg), msg.IsError, msg.ErrMsg)
	syncPsOverlaySessions(a)
}

var abortBash = func(a App) (tea.Model, tea.Cmd) {
	a = a.applyBashOutcome(a.bash.AbortRunning(a.Theme()))
	syncPsOverlaySessions(a)
	if a.turn.Stream.Stop != nil {
		a.turn.Stream.Stop()
	}
	if a.bash.StreamCancel != nil {
		a.bash.StreamCancel()
	}
	return a, nil
}

var startBashStreamCmd = func(a App, bashCall llm.ToolCall, stdinReader io.Reader, events chan tea.Msg) tea.Cmd {
	return tuibash.StartAgent(tuibash.StreamEnv{
		Ctx: tuibash.AgentStreamCtx(
			a.turn.Stream.Ctx, a.bash.StreamContext(a.Context()),
			a.status.Dir, a.deps.snapshotMgr),
		Tools: a.deps.tools, Listen: events,
	}, bashCall, stdinReader, events)
}

var handleBashDone = func(a App, msg strip.BashDoneMsg) (tea.Model, tea.Cmd) {
	a = a.applyBashOutcome(a.bash.FinishLive(msg, a.Theme()))
	finishShellSession(a, msg)
	if a.bash.Mode == tuibash.ModeUser {
		return handleUserShellDone(a, msg)
	}
	a.bash.CloseStdinPipe()
	a.bash.PID = 0
	done := a.bash.TakeAgentDone(msg)
	if !done.Result.IsError {
		tueturn.RememberCall(a.turn.CallCache, done.Orig, msg.CallID)
	}
	a = a.applyBashOutcome(tuibash.ClearInlineConfirm())
	if len(done.Other) > 0 {
		for _, call := range done.Other {
			a.chat.AddMessage("tool", proj.FormatToolCallLabel(call))
		}
		batch := tueturn.ToolBatch{Orig: done.Orig, Other: done.Other, Pre: done.AllResults}
		return a, tueturn.RemainingToolsCmd(a.turn.ToolExecContext(toolEnv(a), nil), a.deps.tools, batch)
	}
	return handleToolResults(a, toolsExecutedMsg{Results: done.AllResults, Calls: done.Orig})
}
