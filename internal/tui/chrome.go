package tui

import (
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	tuichrome "github.com/daniilperestoronin/ulmi/internal/tui/chrome"
	tuistatus "github.com/daniilperestoronin/ulmi/internal/tui/ui/status"
)

var handleThinking = func(a App) App {
	next, notice := tuichrome.ToggleThinking(a.showThinking)
	a.showThinking = next
	a.chat.AddMessage("tool", notice)
	return a
}

var handleToolOutput = func(a App) App {
	next, notice := tuichrome.ToggleToolOutput(a.chat.ToolOutputCompact())
	a.chat.SetToolOutputCompact(next)
	a.chat.AddMessage("tool", notice)
	return a
}

var handleExpandTool = func(a App) tea.Model {
	if !a.chat.ExpandVisibleOrLast() {
		a.chat.AddMessage("tool", tuichrome.ExpandToolNotice())
	}
	return a
}

var handleCopySlash = func(a App) (tea.Model, tea.Cmd) {
	return copyLastReply(a, true)
}

var copyLastReply = func(a App, warnEmpty bool) (tea.Model, tea.Cmd) {
	return a.applyChromeOutcome(tuichrome.CopyReply(a.chat.LastAssistantText(), warnEmpty))
}

var pinnedPanelViews = func(a App) []string {
	return tuichrome.PinnedFrom(a.overlay, a.chrome, a.turn.Queue.Len(), a.Theme())
}

var pinnedPanelHeight = func(a App) int {
	return tuichrome.PinnedHeight(pinnedPanelViews(a))
}

var blocksFileOpen = func(a App) bool {
	return tuichrome.BlocksOpen(a.focus.Active(), a.overlay.BlocksFileOpen())
}

var blocksChatScroll = func(a App) bool {
	return tuichrome.BlocksScroll(a.focus.Active(), a.overlay.BlocksChatScroll())
}

var handleExternalEditor = func(a App) (tea.Model, tea.Cmd) {
	cmd, skip := tuichrome.PrepareComposer(a.turn.Stream.Streaming, a.fileOpener.Editor, a.input.Value())
	if skip {
		return a, nil
	}
	return a, cmd
}

var handleEditorPrepared = func(a App, msg editorPreparedMsg) (tea.Model, tea.Cmd) {
	if msg.Err != nil {
		a.chat.AddMessage("tool", "⚠  editor: "+msg.Err.Error())
		return a, nil
	}
	return a, tuichrome.ExecEditorCmd(a.Context(), msg.Editor, msg.TmpPath)
}

var handleOpenVisibleFile = func(a App) (tea.Model, tea.Cmd) {
	path, line, ok := a.chat.VisibleOpenTarget()
	if !ok {
		return a, nil
	}
	return handleOpenInEditor(a, path, line)
}

var handleOpenInEditor = func(a App, path string, line int) (tea.Model, tea.Cmd) {
	cmd, notice, skip := tuichrome.OpenPath(a.Context(), a.turn.Stream.Streaming, a.fileOpener, path, a.status.Dir, line)
	if skip {
		return a, nil
	}
	if notice != "" {
		a.chat.AddMessage("tool", notice)
		return a, nil
	}
	return a, cmd
}

var handleMouse = func(a App, msg tea.Msg) (tea.Model, tea.Cmd) {
	x, y, ok := tuichrome.LeftClick(msg, a.mouseEnabled)
	if !ok || blocksFileOpen(a) {
		return a, nil
	}
	if path, line, ok := a.chat.HitOpenFile(x, y); ok {
		return handleOpenInEditor(a, path, line)
	}
	return a, nil
}

var scrollChat = func(a App, msg tea.Msg) (tea.Model, tea.Cmd) {
	newChat, cmd := a.chat.Update(msg)
	a.chat = newChat
	return a, cmd
}

// setChromeFocus moves keyboard ownership and updates strip/composer chrome.
// Invalid targets (empty queue / closed tasks) fall back to the composer.
var setChromeFocus = func(a App, f chromeFocus) (App, tea.Cmd) {
	queueLen := a.turn.Queue.Len()
	f = a.chrome.NormalizeFocus(f, queueLen)
	a.chrome.Focus = f
	a.chrome.SyncPanelFocus(queueLen)
	if f == tuichrome.FocusComposer {
		return a.applyChromeOutcome(tuichrome.ComposerFocused())
	}
	a.input.Blur()
	return a, nil
}

// cycleChromeFocus moves focus by dir (+1 / -1) among visible chrome targets.
var cycleChromeFocus = func(a App, dir int) (App, tea.Cmd) {
	next := a.chrome.Cycle(dir, a.turn.Queue.Len())
	return setChromeFocus(a, next)
}

var refreshQueuePanel = func(a App) {
	editIdx, editing := a.turn.Queue.EditSlot()
	a.chrome.RefreshQueue(a.turn.Queue.Texts(), editIdx, editing, a.width, a.turn.Queue.Len())
}

var handleQueuePopEdit = func(a App) (tea.Model, tea.Cmd) {
	if !tuichrome.PopEditLast(&a.turn.Queue, &a.input) {
		return a, nil
	}
	a, cmd := setChromeFocus(a, tuichrome.FocusComposer)
	refreshQueuePanel(a)
	return a.relayout(), cmd
}

var handleQueueEdit = func(a App, msg tuistatus.QueueEditMsg) (tea.Model, tea.Cmd) {
	if !tuichrome.BeginEditAt(&a.turn.Queue, &a.input, msg.Index, msg.Text) {
		return a, nil
	}
	a, cmd := setChromeFocus(a, tuichrome.FocusComposer)
	refreshQueuePanel(a)
	return a.relayout(), cmd
}

var handleQueueDelete = func(a App, index int) (tea.Model, tea.Cmd) {
	ok, emptied := tuichrome.DeleteAt(&a.turn.Queue, &a.input, index)
	if !ok {
		return a, nil
	}
	var cmd tea.Cmd
	if emptied {
		a, cmd = setChromeFocus(a, tuichrome.FocusComposer)
	}
	refreshQueuePanel(a)
	return a.relayout(), cmd
}

var finishQueueEdit = func(a App, text string) (tea.Model, tea.Cmd) {
	if trimmed := strings.TrimSpace(text); trimmed != "" {
		recordPromptHistory(a, trimmed)
	}
	a.turn.Queue.CommitEdit(text)
	refreshQueuePanel(a)
	a = a.relayout()
	if a.turn.Busy() {
		return a, nil
	}
	return dequeueNextSend(a)
}

var handleQueueEditCancel = func(a App) (tea.Model, tea.Cmd) {
	if !tuichrome.CancelEdit(&a.turn.Queue, &a.input) {
		return a, nil
	}
	a, cmd := setChromeFocus(a, tuichrome.FocusComposer)
	refreshQueuePanel(a)
	a = a.relayout()
	if a.turn.Busy() {
		return a, cmd
	}
	a, next := dequeueNextSend(a)
	if next != nil {
		return a, tea.Batch(cmd, next)
	}
	return a, cmd
}

// applyChromeOutcome is the named chrome-apply point for chrome.Outcome.
// Chrome policy never takes App; composer focus, notices, and layout stay here.
func (a App) applyChromeOutcome(out ChromeOutcome) (App, tea.Cmd) { //nolint:cyclop // linear chrome flags; no nested policy
	if out.ClearChat {
		a.chat.Clear()
	}
	if out.ZeroUsage {
		a.status.Tokens = 0
		a.status.ContextUsed = 0
		a.status.Cost = 0
	}
	if out.ClosePs {
		a.overlay.ClosePs()
	}
	if out.ChatNotice != "" {
		a.chat.AddMessage("tool", out.ChatNotice)
	}
	for _, n := range out.ChatNotices {
		a.chat.AddMessage("tool", n)
	}
	if out.ToastText != "" {
		dur := out.ToastDur
		if dur == 0 {
			dur = 3 * time.Second
		}
		if out.DesktopNotify {
			a.chrome.ShowToast(out.ToastText, out.ToastKind, dur, a.width)
		} else {
			a.chrome.SetToast(out.ToastText, out.ToastKind, dur, a.width)
		}
		out.Cmd = tea.Batch(out.Cmd, tuichrome.ClearToastCmd(dur))
	}
	if out.Copied {
		a.status.Copied = true
	}
	if out.BlurComposer {
		a.input.Blur()
	}
	var cmd tea.Cmd
	if out.RestoreComposer {
		cmd = a.input.Focus()
	}
	if out.Relayout {
		a = a.relayout()
	}
	if out.Copied {
		cmd = tea.Batch(cmd, func() tea.Msg {
			time.Sleep(1500 * time.Millisecond)
			return clearCopiedMsg{}
		})
	}
	if out.Cmd != nil {
		cmd = tea.Batch(cmd, out.Cmd)
	}
	return a, cmd
}
