package tui

import (
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/daniilperestoronin/ulmi/internal/customcmd"
	"github.com/daniilperestoronin/ulmi/internal/slash"
	tuichrome "github.com/daniilperestoronin/ulmi/internal/tui/chrome"
	tuioverlay "github.com/daniilperestoronin/ulmi/internal/tui/overlay"
	"github.com/daniilperestoronin/ulmi/internal/tui/proj"
	tuisess "github.com/daniilperestoronin/ulmi/internal/tui/sess"
	"github.com/daniilperestoronin/ulmi/internal/tui/shell"
)

// slashInput carries the parsed slash command and its argument forms to a
// registered handler.
type slashInput struct {
	cmd  slash.Command
	args string
	text string
}

// slashHandler runs one slash command against the current App.
type slashHandler func(App, slashInput) (tea.Model, tea.Cmd)

// slashHandlers maps each slash action to its handler. Declaring the routing
// as data keeps dispatchSlash trivial and makes adding a command a one-line
// change instead of another switch branch.
var slashHandlers = map[slash.Action]slashHandler{
	slash.ActionHelp:          func(a App, _ slashInput) (tea.Model, tea.Cmd) { return overlayCmds.Help(a) },
	slash.ActionNew:           func(a App, _ slashInput) (tea.Model, tea.Cmd) { return handleNew(a) },
	slash.ActionMode:          func(a App, _ slashInput) (tea.Model, tea.Cmd) { return overlayCmds.Agents(a) },
	slash.ActionAgents:        func(a App, _ slashInput) (tea.Model, tea.Cmd) { return openAgentsDispatcher(a), nil },
	slash.ActionAttach:        func(a App, in slashInput) (tea.Model, tea.Cmd) { return handleAttachSlash(a, in.text) },
	slash.ActionExportSubtask: func(a App, in slashInput) (tea.Model, tea.Cmd) { return handleExportSubtaskSlash(a, in.text), nil },
	slash.ActionDetails:       func(a App, _ slashInput) (tea.Model, tea.Cmd) { return overlayCmds.Details(a) },
	slash.ActionStatus:        func(a App, _ slashInput) (tea.Model, tea.Cmd) { return overlayCmds.Status(a) },
	slash.ActionContext:       func(a App, _ slashInput) (tea.Model, tea.Cmd) { return overlayCmds.Context(a) },
	slash.ActionModel:         func(a App, in slashInput) (tea.Model, tea.Cmd) { return handleModelSlash(a, in.args) },
	slash.ActionThinking:      func(a App, _ slashInput) (tea.Model, tea.Cmd) { return handleThinking(a), nil },
	slash.ActionToolOutput:    func(a App, _ slashInput) (tea.Model, tea.Cmd) { return handleToolOutput(a), nil },
	slash.ActionExit:          func(a App, _ slashInput) (tea.Model, tea.Cmd) { return handleExit(a) },
	slash.ActionInit:          func(a App, _ slashInput) (tea.Model, tea.Cmd) { return handleInit(a) },
	slash.ActionSessions:      func(a App, _ slashInput) (tea.Model, tea.Cmd) { return handleSessions(a) },
	slash.ActionCompact:       func(a App, _ slashInput) (tea.Model, tea.Cmd) { return handleCompact(a) },
	slash.ActionExport:        func(a App, _ slashInput) (tea.Model, tea.Cmd) { return handleExport(a) },
	slash.ActionThemes:        func(a App, _ slashInput) (tea.Model, tea.Cmd) { return overlayCmds.Themes(a) },
	slash.ActionEditor:        func(a App, _ slashInput) (tea.Model, tea.Cmd) { return overlayCmds.Editor(a) },
	slash.ActionUndo:          func(a App, _ slashInput) (tea.Model, tea.Cmd) { return handleUndo(a) },
	slash.ActionRedo:          func(a App, _ slashInput) (tea.Model, tea.Cmd) { return handleRedo(a) },
	slash.ActionMCP:           func(a App, _ slashInput) (tea.Model, tea.Cmd) { return overlayCmds.MCP(a) },
	slash.ActionDiff:          func(a App, _ slashInput) (tea.Model, tea.Cmd) { return overlayCmds.Diff(a) },
	slash.ActionSkills:        func(a App, _ slashInput) (tea.Model, tea.Cmd) { return overlayCmds.Skills(a) },
	slash.ActionTasks:         func(a App, _ slashInput) (tea.Model, tea.Cmd) { return overlayCmds.Tasks(a) },
	slash.ActionPs:            func(a App, _ slashInput) (tea.Model, tea.Cmd) { return overlayCmds.Ps(a) },
	slash.ActionBatch:         func(a App, in slashInput) (tea.Model, tea.Cmd) { return handleBatchSlash(a, in.text) },
	slash.ActionPlan:          func(a App, in slashInput) (tea.Model, tea.Cmd) { return handlePlanSlash(a, in.args) },
	slash.ActionAsk:           func(a App, in slashInput) (tea.Model, tea.Cmd) { return handleAskSlash(a, in.args) },
	slash.ActionBuild:         func(a App, _ slashInput) (tea.Model, tea.Cmd) { return handleBuildSlash(a), nil },
	slash.ActionPermissions:   func(a App, _ slashInput) (tea.Model, tea.Cmd) { return overlayCmds.Permissions(a) },
	slash.ActionFork:          func(a App, _ slashInput) (tea.Model, tea.Cmd) { return handleForkSlash(a) },
	slash.ActionGoal:          func(a App, in slashInput) (tea.Model, tea.Cmd) { return handleGoalSlash(a, in.args), nil },
	slash.ActionUsage:         func(a App, _ slashInput) (tea.Model, tea.Cmd) { return overlayCmds.Details(a) },
	slash.ActionCopy:          func(a App, _ slashInput) (tea.Model, tea.Cmd) { return handleCopySlash(a) },
	slash.ActionCustom: func(a App, in slashInput) (tea.Model, tea.Cmd) {
		return handleCustomSlash(a, in.cmd, in.args, in.text)
	},
}

// dispatchSlash routes a matched slash command to its handler.
// The third return value reports whether the command was handled.
var dispatchSlash = func(a App, cmd slash.Command, args, text string) (tea.Model, tea.Cmd, bool) {
	handler, ok := slashHandlers[cmd.Action]
	if !ok {
		return a, nil, false
	}
	m, c := handler(a, slashInput{cmd: cmd, args: args, text: text})
	return m, c, true
}

// handleCustomSlash expands a user-defined slash command and sends it as a prompt.
var handleCustomSlash = func(a App, cmd slash.Command, args, display string) (tea.Model, tea.Cmd) {
	custom, ok := slashRegistry(a).Custom(cmd.Name)
	if !ok {
		a.chat.AddMessage("tool", tuisess.CustomUnknown(cmd.Name))
		return a, nil
	}

	expanded, err := customcmd.ExpandContext(a.Context(), custom.Template, args, a.status.Dir)
	if err != nil {
		a.chat.AddMessage("tool", tuisess.CustomExpandFailed(cmd.Name, err))
		return a, nil
	}

	a = applyCustomCommandOverrides(a, custom)

	if tuisess.CustomEmptyPrompt(expanded) {
		a.chat.AddMessage("tool", tuisess.CustomEmpty(cmd.Name))
		a = restoreCustomAllowedTools(a)
		return a, nil
	}

	return deliverUserPrompt(a, tuisess.CustomSlashDisplay(cmd.Name, args, display), expanded)
}

var applyCustomCommandOverrides = func(a App, custom customcmd.Command) App {
	if custom.Agent != "" {
		if updated, ok := handleAgentSelected(a, custom.Agent).(App); ok {
			a = updated
		}
	}
	if custom.Model != "" {
		model, _ := handleModelSelected(a, custom.Model)
		if updated, ok := model.(App); ok {
			a = updated
		}
	}
	if len(custom.AllowedTools) > 0 && a.deps.allTools != nil {
		a.turn.CaptureCustomTools(a.deps.agentDef.AllowedTools)
		a.deps.agentDef.AllowedTools = append([]string(nil), custom.AllowedTools...)
		refreshToolsForMode(a)
	}
	return a
}

// deliverUserPrompt sends a user message to the LLM. displayText is shown in
// the chat; promptText is expanded for the provider (may include @-mentions).
var deliverUserPrompt = func(a App, displayText, promptText string) (tea.Model, tea.Cmd) {
	if strings.TrimSpace(promptText) == "" {
		return a, nil
	}

	// User took over — do not auto-resume a prior background wave afterward.
	a = clearSubagentResume(a)
	a = activateSkillMentions(a, promptText)
	content, newID := a.sess.PrepareSend(a.Context(), displayText, promptText, a.deps.mentionResolver)
	if newID {
		syncSubagentSession(a)
	}
	a = ensureSnapshotManager(a)
	a.sess.AppendUser(content)
	a = refreshContextUsed(a)
	a.chat.AddMessage("user", displayText)
	a.chat.AddMessage("assistant", "")
	a, openCmd := startTurn(a)
	return a, tea.Batch(openCmd, a.spinner.Tick)
}

var browsingPromptHistory = func(a App) bool {
	nav := a.input.HistoryNavigator()
	return nav != nil && nav.Browsing()
}

var dismissAutocompletePickers = func(a App) App {
	if a.overlay.DismissAutocomplete() {
		a = a.relayout()
	}
	return a
}

var refreshComposerAutocomplete = func(a App) App {
	if browsingPromptHistory(a) {
		return dismissAutocompletePickers(a)
	}
	if a.overlay.RefreshComposer(composerMatches(a)) {
		a = a.relayout()
	}
	return a
}

var composerMatches = func(a App) tuioverlay.ComposerMatches {
	dq, dok := a.input.DollarQuery()
	aq, aok := a.input.AtQuery()
	return tuioverlay.GatherComposerMgr(tuioverlay.ComposerGatherInput{
		Value:    a.input.Value(),
		Slash:    slashRegistry(a),
		Skills:   a.deps.skillCatalog,
		Files:    a.deps.fileIndex,
		DollarQ:  dq,
		DollarOK: dok,
		AtQ:      aq,
		AtOK:     aok,
	}, a.deps.taskMgr)
}

var refreshEditorAtPicker = func(a App) App {
	query, ok := a.overlay.EditorOverlay.AtQuery()
	if a.overlay.RefreshEditorAt(query, ok, tuioverlay.SearchAt(ok, query, a.deps.fileIndex, maxAtPickerResults), a.width) {
		a = a.relayout()
	}
	return a
}

var refreshSlashPicker = func(a App) App {
	val := a.input.Value()
	if a.overlay.RefreshSlash(val, tuioverlay.SlashMatches(val, slashRegistry(a))) {
		a = a.relayout()
	}
	return a
}

const maxAtPickerResults = 10

// ── Slash command dispatch ────────────────────────────────────────────────────

var handleSend = func(a App, text string) (tea.Model, tea.Cmd) {
	trimmed := strings.TrimSpace(text)

	// Queue-edit commit takes priority: restore the slot (or cancel on empty)
	// before any send/slash path. Dequeue stays blocked until this returns.
	if a.turn.Queue.IsEditing() {
		return finishQueueEdit(a, text)
	}

	if m, c, handled := handleBusyInput(a, text, trimmed); handled {
		return m, c
	}

	// Record composer input for ↑/↓ / Ctrl+R (slash, shell, and prompts).
	recordPromptHistory(a, trimmed)
	if a.overlay.CloseRetryIfShown() {
		a = a.relayout()
	}

	return routeSendInput(a, text)
}

// handleBusyInput deals with composer input that arrives while the agent is
// streaming or running tools: busy-safe slash commands fall through, other
// slash commands are rejected, shell "!" runs inline, and plain prompts are
// queued. The bool result reports whether the input was fully handled here.
var handleBusyInput = func(a App, text, trimmed string) (tea.Model, tea.Cmd, bool) {
	_, shellOK := shell.Parse(text)
	kind := proj.ClassifyBusy(
		a.turn.Busy(), text, trimmed,
		shellOK && a.shellMode.IsEnabled(),
		proj.ShouldQueueUserMessage(a.turn.Stream.Streaming, a.turn.Stream.ToolRunning, a.turn.Stream.ToolRunningSoft),
		slashRegistry(a),
	)
	if kind == proj.BusyPass {
		return a, nil, false
	}
	recordPromptHistory(a, trimmed)
	switch kind {
	case proj.BusyRejectSlash:
		a.chat.AddMessage("tool", proj.BusySlashNotice)
		return a, nil, true
	case proj.BusyShell:
		cmd, _ := shell.Parse(text)
		m, c := handleUserShell(a, cmd)
		return m, c, true
	case proj.BusyQueue:
		return enqueueUserMessage(a, text)
	default:
		return a, nil, false
	}
}

// enqueueUserMessage parks text for after the current turn, or toasts when the
// queue is full.
var enqueueUserMessage = func(a App, text string) (tea.Model, tea.Cmd, bool) {
	if a.turn.Queue.Enqueue(text) {
		refreshQueuePanel(a)
		a = a.relayout()
		return a, nil, true
	}
	a, cmd := a.applyChromeOutcome(tuichrome.QueueFull())
	return a, cmd, true
}

// routeSendInput dispatches a non-busy composer submission to the matching
// path: slash command, /batch, shell "!", or a plain user prompt.
var routeSendInput = func(a App, text string) (tea.Model, tea.Cmd) {
	var (
		cmd  slash.Command
		args string
		ok   bool
	)
	if slash.IsSlash(text) {
		cmd, args, ok = slashRegistry(a).ParseWithArgs(text)
	} else {
		cmd, ok = slashRegistry(a).Parse(text)
	}
	if ok {
		if m, c, handled := dispatchSlash(a, cmd, args, text); handled {
			return m, c
		}
	}

	if proj.IsBatchLine(text) {
		return handleBatchSlash(a, text)
	}

	if cmd, ok := shell.Parse(text); ok && a.shellMode.IsEnabled() {
		return handleUserShell(a, cmd)
	}

	if text == "" {
		return a, nil
	}

	return deliverUserPrompt(a, text, text)
}
