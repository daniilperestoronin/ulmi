package tui

import (
	"strings"

	tea "charm.land/bubbletea/v2"

	tuichrome "github.com/daniilperestoronin/ulmi/internal/tui/chrome"
	"github.com/daniilperestoronin/ulmi/internal/tui/keymap"
	tuioverlay "github.com/daniilperestoronin/ulmi/internal/tui/overlay"
	"github.com/daniilperestoronin/ulmi/internal/tui/shell"
)

// keyRouter handles a key press for one input context. The bool reports whether
// the key was consumed so handleKey can stop routing.
type keyRouter func(App, tea.KeyPressMsg, string) (tea.Model, tea.Cmd, bool)

// keyRouters lists the key-press sub-routers in priority order. handleKey tries
// each in turn; the first to consume the key wins. Bodies are package functions
// (keyRouter), not App method values.
var keyRouters = []keyRouter{
	handleModalKey,
	handleSlashPickerKey,
	handleMentionPickerKey,
	handleLeaderKey,
	handleDirectBindingKey,
	handleChromeFocusKey,
}

// handleSlashPickerKey handles shell-mode exit and slash-command autocomplete
// navigation before the composer sees the key.
func handleSlashPickerKey(a App, _ tea.KeyPressMsg, key string) (tea.Model, tea.Cmd, bool) {
	if shell.IsBareShell(a.input.Value()) {
		switch key {
		case "esc", "escape", "ctrl+u":
			a.input.Reset()
			return a, nil, true
		}
	}
	nav := a.overlay.NavSlash(key)
	if !nav.Handled {
		return a, nil, false
	}
	a, cmd := a.applyOverlayOutcome(nav.Outcome)
	if nav.SubmitSlash != "" {
		m, c := handleSend(a, nav.SubmitSlash)
		return m, tea.Batch(cmd, c), true
	}
	return a, cmd, true
}

// handleMentionPickerKey handles $skill and @mention autocomplete navigation
// before the composer sees the key.
func handleMentionPickerKey(a App, _ tea.KeyPressMsg, key string) (tea.Model, tea.Cmd, bool) {
	nav := a.overlay.NavDollar(key)
	if !nav.Handled {
		nav = a.overlay.NavAt(key)
	}
	if !nav.Handled {
		return a, nil, false
	}
	a, cmd := a.applyOverlayOutcome(nav.Outcome)
	return a, cmd, true
}

// handleDirectBindingKey handles global bindings that are active at all times.
func handleDirectBindingKey(a App, _ tea.KeyPressMsg, key string) (tea.Model, tea.Cmd, bool) {
	switch {
	case key == "ctrl+c":
		streamBusy := a.turn.Stream.Streaming || a.turn.Stream.ToolRunning
		bashBusy := a.bash.Terminal != nil && a.bash.Terminal.IsRunning()
		if streamBusy || bashBusy {
			if a.turn.Stream.Stop != nil {
				a.turn.Stream.Stop()
			}
			if a.bash.StreamCancel != nil {
				a.bash.StreamCancel()
			}
			return a, nil, true
		}
		cancelLifetime(a)
		return a, tea.Quit, true

	case a.km.IsLeader(key):
		a.leaderMode = true
		return a, nil, true

	case a.km.Matches(keymap.ActionCopy, key):
		return handled(copyLastReply(a, false))

	case a.km.Matches(keymap.ActionToggleMouse, key):
		a.mouseEnabled = !a.mouseEnabled
		return a, nil, true

	case a.km.Matches(keymap.ActionOpenFile, key):
		return handled(handleOpenVisibleFile(a))

	case a.km.MatchesDirect(keymap.ActionTaskPanel, key):
		return handled(handleTaskPanelToggle(a))

	case a.km.Matches(keymap.ActionCycleMode, key):
		return handleCycleSessionMode(a), nil, true

	case a.km.Matches(keymap.ActionHistorySearch, key):
		return openHistorySearch(a), nil, true
	}
	return a, nil, false
}

// handleChromeFocusKey handles the pinned queue/tasks strips: Tab cycles focus,
// the focused strip receives navigation keys, and empty-composer shortcuts act
// on the queue.
func handleChromeFocusKey(a App, msg tea.KeyPressMsg, key string) (tea.Model, tea.Cmd, bool) {
	if a.overlay.ShowSlashPicker || a.overlay.ShowDollarPicker || a.overlay.ShowAtPicker {
		return a, nil, false
	}
	if key == "tab" && a.chrome.HasPanels(a.turn.Queue.Len()) {
		a, cfCmd := cycleChromeFocus(a, 1)
		return a, cfCmd, true
	}
	cmd, consumed, swallow := a.chrome.HandleStripKey(msg, key)
	if consumed {
		return a, cmd, true
	}
	if swallow {
		return a, nil, true
	}
	if a.turn.Queue.IsEditing() && (key == "esc" || key == "escape") {
		return handled(handleQueueEditCancel(a))
	}
	if !a.turn.Queue.IsEditing() && a.turn.Queue.Len() > 0 && strings.TrimSpace(a.input.Value()) == "" {
		switch key {
		case "up":
			return handled(handleQueuePopEdit(a))
		case "down":
			a, cfCmd := setChromeFocus(a, tuichrome.FocusQueue)
			return a, cfCmd, true
		case "d", "backspace", "delete":
			return handled(handleQueueDelete(a, a.turn.Queue.Len()-1))
		}
	}
	return a, nil, false
}

type leaderBinding struct {
	action keymap.Action
	run    func(App) (tea.Model, tea.Cmd)
}

// leaderBindings routes the second key of a Ctrl+X sequence. Handlers are
// function literals so they do not count as package-tui App coordinators.
var leaderBindings = []leaderBinding{
	{keymap.ActionHelp, overlayCmds.Help},
	{keymap.ActionNew, handleNew},
	{keymap.ActionModels, overlayCmds.Models},
	{keymap.ActionMode, overlayCmds.Agents},
	{keymap.ActionDetails, overlayCmds.Details},
	{keymap.ActionExpandTool, func(a App) (tea.Model, tea.Cmd) {
		return handleExpandTool(a), nil
	}},
	{keymap.ActionQuit, handleExit},
	{keymap.ActionInit, handleInit},
	{keymap.ActionSessions, handleSessions},
	{keymap.ActionThemes, overlayCmds.Themes},
	{keymap.ActionTaskPanel, handleTaskPanelToggle},
	{keymap.ActionEditor, handleExternalEditor},
	{keymap.ActionUndo, handleUndo},
	{keymap.ActionRedo, handleRedo},
	{keymap.ActionDiff, overlayCmds.Diff},
}

// handleLeaderKey dispatches the second key of a Ctrl+X leader sequence.
func handleLeaderKey(a App, _ tea.KeyPressMsg, key string) (tea.Model, tea.Cmd, bool) {
	if !a.leaderMode {
		return a, nil, false
	}
	a.leaderMode = false
	lower := strings.ToLower(key)
	for _, b := range leaderBindings {
		if a.km.Matches(b.action, lower) {
			return handled(b.run(a))
		}
	}
	return a, nil, true
}

// handleComposerKey delegates a key that no context consumed: PgUp/PgDown scroll
// the chat; everything else goes to the composer input.
func handleComposerKey(a App, msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	// PgUp/PgDown scroll the chat history only -- don't also move the input cursor.
	if msg.Code == tea.KeyPgUp || msg.Code == tea.KeyPgDown {
		newChat, chatCmd := a.chat.Update(msg)
		a.chat = newChat
		return a, chatCmd
	}

	// Delegate remaining keys to the input and chat sub-models.
	var cmds []tea.Cmd

	newInput, inputCmd := a.input.Update(msg)
	a.input = newInput
	a.input.SyncShellChrome()
	cmds = append(cmds, inputCmd)

	// Refresh autocomplete pickers to match the updated input value.
	a = refreshComposerAutocomplete(a)

	return a, tea.Batch(cmds...)
}

// isChatScrollKey reports whether msg should scroll the chat viewport rather
// than being handled by an overlay (confirm, retry, input, etc.).
func isChatScrollKey(msg tea.KeyPressMsg) bool {
	switch msg.Code {
	case tea.KeyPgUp, tea.KeyPgDown, tea.KeyUp, tea.KeyDown:
		return true
	}
	switch msg.String() {
	case "pgup", "pgdown", "b", "f", "space",
		"up", "down", "k", "j",
		"u", "ctrl+u", "d", "ctrl+d":
		return true
	}
	return false
}

// isPageScrollKey reports keys that only page-scroll the chat. Use this when an
// overlay owns ↑↓/j/k/space (e.g. the question dialog) but should still allow
// paging through chat history.
func isPageScrollKey(msg tea.KeyPressMsg) bool {
	switch msg.Code {
	case tea.KeyPgUp, tea.KeyPgDown:
		return true
	}
	switch msg.String() {
	case "pgup", "pgdown", "ctrl+u", "ctrl+d":
		return true
	}
	return false
}

// handleModalKey routes keys to a blocking dialog or overlay that owns input
// while it is open: exit confirm, then the top window on the overlay stack,
// then confirm/question/retry strips when no window is open.
func handleModalKey(a App, msg tea.KeyPressMsg, key string) (tea.Model, tea.Cmd, bool) {
	if a.overlay.ShowExitConfirm {
		switch key {
		case "y", "Y":
			if a.turn.Stream.Stop != nil {
				a.turn.Stream.Stop()
			}
			cancelLifetime(a)
			return a, tea.Quit, true
		case "n", "N", "esc":
			a.overlay.CloseExitConfirm()
			return a, nil, true
		}
		return a, nil, true
	}

	if id, ok := a.overlay.Top(); ok {
		if id == tuioverlay.Editor {
			m, c := handleEditorOverlayKey(a, msg, key)
			return m, c, true
		}
		return a, a.overlay.UpdateWindow(id, msg), true
	}

	if a.overlay.ShowConfirm {
		if isChatScrollKey(msg) {
			m, c := scrollChat(a, msg)
			return m, c, true
		}
		return a, a.overlay.UpdateConfirm(msg), true
	}
	if a.overlay.ShowQuestion {
		if isPageScrollKey(msg) {
			m, c := scrollChat(a, msg)
			return m, c, true
		}
		return a, a.overlay.UpdateQuestion(msg), true
	}
	if a.overlay.ShowRetry {
		if isChatScrollKey(msg) {
			m, c := scrollChat(a, msg)
			return m, c, true
		}
		return a, a.overlay.UpdateRetry(msg), true
	}

	return a, nil, false
}

// handleEditorOverlayKey handles keys while the editor overlay is open,
// giving @-mention picker navigation priority over the textarea.
func handleEditorOverlayKey(a App, msg tea.KeyPressMsg, key string) (tea.Model, tea.Cmd) {
	nav := a.overlay.NavEditorAt(key)
	if nav.Handled {
		return a.applyOverlayOutcome(nav.Outcome)
	}
	cmd := a.overlay.UpdateEditor(msg)
	a = refreshEditorAtPicker(a)
	return a, cmd
}
