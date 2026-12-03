package tui

import (
	"encoding/json"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/daniilperestoronin/ulmi/internal/llm"
	"github.com/daniilperestoronin/ulmi/internal/shellsessions"
	"github.com/daniilperestoronin/ulmi/internal/tool"
	tuibash "github.com/daniilperestoronin/ulmi/internal/tui/bash"
	tuichrome "github.com/daniilperestoronin/ulmi/internal/tui/chrome"
	"github.com/daniilperestoronin/ulmi/internal/tui/proj"
	tuisess "github.com/daniilperestoronin/ulmi/internal/tui/sess"
	tueturn "github.com/daniilperestoronin/ulmi/internal/tui/turn"
	tuichat "github.com/daniilperestoronin/ulmi/internal/tui/ui/chat"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/composer"
)

// applyTurnOutcome is the only mutator for a TurnOutcome (with applyPermOutcome
// and applyOverlayOutcome). Kind switch over helpers keeps funlen off this function.
func (a App) applyTurnOutcome(out TurnOutcome) (App, tea.Cmd) {
	switch out.Kind {
	case tueturn.OutcomeNone:
		return a, nil
	case tueturn.OutcomeError:
		return applyOutcomeError(a, out)
	case tueturn.OutcomeNeedConfirm:
		return applyOutcomeNeedConfirm(a, out)
	case tueturn.OutcomeNeedTools:
		return applyOutcomeNeedTools(a, out)
	case tueturn.OutcomeStreamBash:
		return applyOutcomeStreamBash(a, out)
	case tueturn.OutcomeTurnStop:
		return applyOutcomeTurnStop(a, out)
	case tueturn.OutcomeContinueStream:
		return applyOutcomeContinueStream(a, out)
	default:
		return a, nil
	}
}

var applyOutcomeError = func(a App, out TurnOutcome) (App, tea.Cmd) {
	if out.History != nil {
		a.sess.History = out.History
	}
	if out.Err != nil {
		a.chat.AddMessage("tool", "⚠ "+out.Err.Error())
	}
	a = finishTurnUsage(a)
	return finishStream(a)
}

var applyOutcomeNeedConfirm = func(a App, out TurnOutcome) (App, tea.Cmd) {
	a = applyDeniedChrome(a, out)
	return showToolConfirm(a, &pendingConfirmState{
		ToAsk:    out.Ask,
		Approved: out.Allow,
		Results:  out.Denied,
	}), nil
}

var applyOutcomeNeedTools = func(a App, out TurnOutcome) (App, tea.Cmd) {
	a = applyDeniedChrome(a, out)
	labels := out.Labels
	if len(labels) == 0 {
		labels = proj.BuildToolInvokeLabels(out.Allow)
	}
	for _, label := range labels {
		a.chat.AddMessage("tool", label)
	}
	return startToolExecute(a, out.Allow, out.Denied)
}

var startToolExecute = func(a App, allow []llm.ToolCall, pre []tool.Result) (App, tea.Cmd) {
	a = ensureSnapshotManager(a)
	next, cmd := a.turn.ExecuteToolsCmdWithResults(toolEnv(a), allow, pre)
	if next.Kind == tueturn.OutcomeStreamBash {
		return applyOutcomeStreamBash(a, next)
	}
	for _, label := range next.Labels {
		a.chat.AddMessage("tool", label)
	}
	if a.turn.ToolExecEvents != nil {
		a = beginToolRun(a)
		return a, tea.Batch(cmd, a.spinner.Tick)
	}
	return a, cmd
}

var applyOutcomeStreamBash = func(a App, out TurnOutcome) (App, tea.Cmd) {
	shellName := shellDisplayName(a)
	subject := proj.ExtractSubject(out.BashCall.Name, json.RawMessage(out.BashCall.Arguments))
	pr := a.bash.StartAgentPTY(shellName, subject, out.BashCall.ID, a.width, tuibash.ToolBatch{
		Orig: out.BashOrig, Other: out.BashOthers, Pre: out.BashPre,
	})
	a = a.applyBashOutcome(a.bash.InlinePaint(a.Theme()))
	registerShellSession(a, out.BashCall.ID, shellName, subject, shellsessions.SourceAgent)
	a = beginToolRun(a)
	events := make(chan tea.Msg, tueturn.ToolExecEventBuf)
	a.bash.Events = events
	cmd := startBashStreamCmd(a, out.BashCall, pr, events)
	return a, tea.Batch(cmd, a.turn.ToolSoftTimeoutCmd(), a.spinner.Tick)
}

var toolEnv = func(a App) ToolEnv {
	return tueturn.NewToolEnv(a.turn.Stream.Ctx, a.Context(), a.status.Dir, a.deps.tools, a.deps.snapshotMgr)
}

var applyOutcomeTurnStop = func(a App, out TurnOutcome) (App, tea.Cmd) {
	a = finishTurnUsage(a)
	if out.History != nil {
		a.sess.History = out.History
	} else {
		a.sess.Append(out.Assistant)
	}
	a = refreshContextUsed(a)
	a, saveCmd := finishStream(a)
	a, queued := dequeueNextSend(a)
	if queued != nil {
		return a, tea.Batch(saveCmd, queued)
	}
	if resumed, cmd, ok := tryDeliverSubagentResume(a); ok {
		return resumed, tea.Batch(saveCmd, cmd)
	}
	a, compactCmd := maybeAutoCompact(a)
	return a, tea.Batch(saveCmd, compactCmd)
}

var applyOutcomeContinueStream = func(a App, out TurnOutcome) (App, tea.Cmd) {
	if out.History != nil {
		a.sess.History = out.History
	}
	a.chat.AddMessage("assistant", "")
	a = beginStream(a)
	a, openCmd := openNextStream(a)
	return a, tea.Batch(openCmd, a.spinner.Tick)
}

var applyDeniedChrome = func(a App, out TurnOutcome) App {
	a.sess.CountTools(len(out.Calls))
	for _, r := range out.Denied {
		a.chat.AddMessage("tool", proj.DeniedLine(r))
	}
	return a
}

var stripToolCallMarkup = func(a App, assistantText string) App {
	if text, ok := proj.StripAssistantMarkup(a.chat.LastAssistantText(), assistantText); ok {
		a.chat.SetLastAssistantText(text)
	}
	return a
}

var beginToolRun = func(a App) App {
	a.turn.BeginTools()
	tuichrome.BeginToolSpin(&a.status, &a.chat)
	return updateSubagentStatusBar(a)
}

var endToolRun = func(a App) App {
	a.turn.EndTools()
	tuichrome.EndToolSpin(&a.chat)
	return updateSubagentStatusBar(a)
}

var updateSubagentStatusBar = func(a App) App {
	r, p := proj.ActiveCounts(a.deps.taskMgr)
	tuichrome.SetSubagentCounts(&a.status, r, p)
	return a
}

var dequeueNextSend = func(a App) (App, tea.Cmd) {
	text, ok := a.turn.Queue.Dequeue()
	if !ok {
		return a, nil
	}
	a, _ = setChromeFocus(a, tuichrome.FocusComposer)
	refreshQueuePanel(a)
	a = a.relayout()
	return a, func() tea.Msg {
		return composer.SendMsg{Text: text}
	}
}

var handleToolResults = func(a App, msg toolsExecutedMsg) (tea.Model, tea.Cmd) {
	a = endToolRun(a)
	a = onToolFileAccess(a, msg.Calls)
	appendAssistantHistory(a, msg.Calls)
	skillUpdated := proj.FoldToolResults(&a.chat, a.sess, msg.Results, proj.BuildCallArgs(msg.Calls))
	a = refreshContextUsed(a)
	if skillUpdated {
		a = applySystemPrompt(a)
	}
	out, _ := a.turn.OnToolsDone(ToolsDoneInput{
		Results: msg.Results,
		Calls:   msg.Calls,
		History: append([]llm.Message(nil), a.sess.History...),
	})
	if out.History != nil {
		a.sess.History = out.History
	}
	return a.applyTurnOutcome(out)
}

var appendAssistantHistory = func(a App, calls []llm.ToolCall) {
	a.sess.AppendAssistant(a.turn.Stream.PendingAssistantText, calls)
	a.turn.Stream.PendingAssistantText = ""
}

var refreshModelInfo = func(a App) App {
	if a.deps.registry == nil {
		return a
	}
	if info, ok := a.deps.registry.ModelInfo(a.deps.model); ok {
		a.sess.ModelInfo = info
		a.status.ContextWindow = info.ContextWindow
		a = refreshContextUsed(a)
	}
	return a
}

var beginStream = func(a App) App {
	a.turn.Begin()
	tuichrome.SetStreamSpin(&a.status, &a.chat, true)
	return a
}

var buildStreamRequest = func(a App) *llm.Request {
	return tueturn.NewStreamRequest(a.deps.model, a.sess.History, a.sess.ModelInfo, tueturn.ToolDefs(a.deps.tools), a.deps.promptCache)
}

var openNextStream = func(a App) (App, tea.Cmd) {
	return a, a.turn.OpenStream(withLogIdentity(a.Context(), a), a.deps.provider, buildStreamRequest(a))
}

var startTurn = func(a App) (App, tea.Cmd) {
	cmd := a.turn.Start(withLogIdentity(a.Context(), a), a.deps.provider, buildStreamRequest(a))
	tuichrome.SetStreamSpin(&a.status, &a.chat, true)
	return a, cmd
}

var appendStreamToken = func(a App, msg streamTokenMsg) {
	a.turn.Stream.AppendToken(msg.Token, msg.IsThinking, a.showThinking, a.sess.ModelInfo.ThinkingBudget)
}

var flushStreamBuffers = func(a App) App {
	thinking, text := a.turn.Stream.TakePending()
	tuichrome.FlushChat(&a.chat, thinking, text)
	return a
}

var finishStream = func(a App) (App, tea.Cmd) {
	logTurnEndFromSession(a)
	a.turn.Stream.Close()
	tuichrome.SetStreamSpin(&a.status, &a.chat, false)
	a = restoreCustomAllowedTools(a)
	return a, tea.Batch(saveSessionCmd(a), refreshFileIndexCmd(a))
}

var logTurnEndFromSession = func(a App) {
	acc := a.sess.TurnAccForLog(a.turn.UsageFinished)
	a.turn.LogTurnEnd(tuisess.Or(a.turn.Stream.Ctx, withLogIdentity(a.Context(), a)), acc.Usage, acc.Cost, acc.NTools)
}

var restoreCustomAllowedTools = func(a App) App {
	tools, wasNil, ok := a.turn.TakeCustomToolsRestore()
	next, changed := tueturn.RestoreAllowedTools(a.deps.agentDef.AllowedTools, tools, wasNil, ok)
	if !changed {
		return a
	}
	a.deps.agentDef.AllowedTools = next
	refreshToolsForMode(a)
	return a
}

var refreshFileIndexCmd = func(a App) tea.Cmd {
	if a.deps.fileIndex == nil {
		return nil
	}
	return tueturn.FileIndexRefreshCmd(a.Context(), a.deps.fileIndex.Refresh)
}

var handleModelSlash = func(a App, args string) (tea.Model, tea.Cmd) {
	modelID := strings.TrimSpace(args)
	if modelID == "" {
		return overlayCmds.Models(a)
	}
	return handleModelSelected(a, modelID)
}

var handleModelSelected = func(a App, modelID string) (tea.Model, tea.Cmd) {
	a.overlay.CloseModels()
	sw := proj.SelectModel(a.deps.registry, a.deps.model, modelID)
	if !sw.OK {
		if sw.Notice != "" {
			a.chat.AddMessage("tool", sw.Notice)
		}
		return a, nil
	}
	a.deps.model = sw.Model
	a.deps.provider = sw.Provider
	a.deps.activeGroup = sw.Group
	a.status.Model = sw.Status
	a = refreshModelInfo(a)
	a.chat.AddMessage("tool", sw.Notice)
	return a, nil
}

var tryGroupFallback = func(a App, origErr error) (App, bool) {
	sw := proj.GroupFallback(a.deps.registry, a.deps.activeGroup, a.deps.model, origErr)
	if !sw.OK {
		return a, false
	}
	a.deps.model = sw.Model
	a.deps.provider = sw.Provider
	a.status.Model = sw.Status
	a = refreshModelInfo(a)
	a.chat.AddMessage("tool", sw.Notice)
	return a, true
}

var handleRetry = func(a App) (tea.Model, tea.Cmd) {
	if a.turn.Stream.Streaming {
		return a, nil
	}
	a.overlay.CloseRetry()
	a = a.relayout()
	tuichrome.RestartAssistant(&a.chat)
	a = beginStream(a)
	a, openCmd := openNextStream(a)
	return a, tea.Batch(openCmd, a.spinner.Tick)
}

var queueSubagentResume = func(a App, notify string) App {
	a.turn.QueueResume(notify)
	return a
}

var clearSubagentResume = func(a App) App {
	a.turn.ClearResume()
	return a
}

var tryDeliverSubagentResume = func(a App) (App, tea.Cmd, bool) {
	notify, ok := a.turn.TakeResume()
	if !ok {
		return a, nil, false
	}
	m, cmd := deliverSubagentCompletion(a, notify)
	app, _ := m.(App)
	return app, cmd, true
}

var deliverSubagentCompletion = func(a App, notify string) (tea.Model, tea.Cmd) {
	notify = strings.TrimSpace(notify)
	if notify == "" {
		return a, nil
	}
	a.chat.AddMessage("tool", proj.SubagentResultsReady)
	a.sess.AppendUser(notify)
	a = refreshContextUsed(a)
	a.chat.AddMessage("assistant", "")
	a = beginStream(a)
	a, openCmd := openNextStream(a)
	return a, tea.Batch(openCmd, a.spinner.Tick)
}

var applySubagentWaveComplete = func(a App, entries []tuichat.SubagentLiveEntry) App {
	if len(entries) == 0 {
		return a
	}
	return queueSubagentResume(a, tuichat.FormatSubagentWaveNotify(entries))
}
