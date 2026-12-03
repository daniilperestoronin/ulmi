package tui

import (
	"fmt"
	"os"

	tea "charm.land/bubbletea/v2"

	"github.com/daniilperestoronin/ulmi/internal/config"
	"github.com/daniilperestoronin/ulmi/internal/permission"
	tuichrome "github.com/daniilperestoronin/ulmi/internal/tui/chrome"
	"github.com/daniilperestoronin/ulmi/internal/tui/proj"
	tuisess "github.com/daniilperestoronin/ulmi/internal/tui/sess"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/composer"
	tuilist "github.com/daniilperestoronin/ulmi/internal/tui/ui/list"
	tuiops "github.com/daniilperestoronin/ulmi/internal/tui/ui/ops"
	tuistatus "github.com/daniilperestoronin/ulmi/internal/tui/ui/status"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/strip"
)

// updateDispatcher handles one message group and reports whether it claimed it.
type updateDispatcher func(App, tea.Msg) (tea.Model, tea.Cmd, bool)

// updateDispatchers is the message map in priority order. The first claim wins.
// Bodies only route; they are package functions, not App method values.
var updateDispatchers = []updateDispatcher{
	updateWindowInput,
	updatePickerClose,
	updatePanelDialogs,
	updateChromeQueue,
	updateStreamChain,
	updateBashPs,
	updateStreamEnd,
	updateThemeEditor,
	updateMCPPerms,
	updateTaskControls,
	updateTaskEvents,
	updateSessionResults,
}

// handled adapts a handler that returns (model, cmd) into the sub-dispatcher's
// (model, cmd, true) shape, forwarding the result directly.
func handled(m tea.Model, c tea.Cmd) (tea.Model, tea.Cmd, bool) {
	return m, c, true
}

// updateWindowInput handles window resize, key, mouse, and top-level send.
func updateWindowInput(a App, msg tea.Msg) (tea.Model, tea.Cmd, bool) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		a.width = msg.Width
		a.height = msg.Height
		a = a.relayout()
		return a, nil, true

	case tea.KeyPressMsg:
		return handled(handleKey(a, msg))

	case tea.MouseClickMsg, tea.MouseReleaseMsg:
		return handled(handleMouse(a, msg))

	case tea.MouseWheelMsg:
		if a.mouseEnabled && !blocksChatScroll(a) {
			if a.focus.Active() {
				newChat, chatCmd := a.focus.Chat.Update(msg)
				a.focus.Chat = newChat
				return a, chatCmd, true
			}
			newChat, chatCmd := a.chat.Update(msg)
			a.chat = newChat
			return a, chatCmd, true
		}
		return a, nil, true

	case composer.SendMsg:
		if a.focus.Active() {
			return handled(handleSessionFocusSend(a, msg.Text))
		}
		return handled(handleSend(a, msg.Text))

	case tuistatus.TaskOpenSessionMsg:
		return handled(openSessionFocus(a, msg.ID))
	}
	return a, nil, false
}

// updatePickerClose handles model/agent/skill picker selections and the
// editor, help, and prompt-history overlays.
func updatePickerClose(a App, msg tea.Msg) (tea.Model, tea.Cmd, bool) {
	ev, ok := a.overlay.ApplyPickerMsg(msg)
	if !ok {
		return a, nil, false
	}
	if ev.Relayout {
		a = a.relayout()
	}
	if ev.SetInput != "" {
		a.input.SetValue(ev.SetInput)
	}
	if ev.AcceptHist && a.promptHist.Nav != nil {
		a.promptHist.Nav.Accept()
	}
	switch {
	case ev.ModelID != "":
		return handled(handleModelSelected(a, ev.ModelID))
	case ev.AgentName != "":
		return handleAgentSelected(a, ev.AgentName), nil, true
	case ev.ToggleSkill != "":
		return handleSkillToggle(a, ev.ToggleSkill), nil, true
	case ev.SkillName != "":
		return handleSkillSelected(a, ev.SkillName), nil, true
	case ev.Submit:
		return handled(handleSend(a, ev.Text))
	}
	return a, nil, true
}

// updatePanelDialogs handles the diff/details/status/context panels and the
// confirm/question dialogs.
func updatePanelDialogs(a App, msg tea.Msg) (tea.Model, tea.Cmd, bool) {
	if ev, ok := a.overlay.ApplyPanelMsg(msg); ok {
		switch {
		case ev.DiffSourceOK:
			return handleDiffSourceChanged(a, ev.DiffSource), nil, true
		case ev.DiffRefresh:
			return handled(handleDiffRefresh(a))
		case ev.OpenFile:
			return handled(handleOpenInEditor(a, ev.OpenPath, 1))
		}
		return a, nil, true
	}
	switch msg := msg.(type) {
	case strip.ConfirmApprovedMsg:
		return handled(handleConfirmApproved(a, msg))
	case strip.ConfirmDeniedMsg:
		return handled(handleConfirmDenied(a))

	case subagentAskMsg:
		a = applySubagentAsk(a, msg)
		return a, nil, true

	case questionMsg:
		a = applyQuestion(a, msg)
		return a, nil, true
	case strip.QuestionSubmittedMsg:
		a = replyPendingQuestion(a, permission.QuestionReply{Answers: proj.QuestionAnswersTo(msg.Answers)})
		a = a.relayout()
		return a, ensureQuestionListen(a), true
	case strip.QuestionCanceledMsg:
		a = replyPendingQuestion(a, permission.QuestionReply{Canceled: true})
		a = a.relayout()
		return a, ensureQuestionListen(a), true
	}
	return a, nil, false
}

// updateChromeQueue handles the pinned task panel, message queue, and toast.
func updateChromeQueue(a App, msg tea.Msg) (tea.Model, tea.Cmd, bool) {
	switch msg := msg.(type) {
	case clearToastMsg:
		a.chrome.ClearToast()
		a = a.relayout()
		return a, nil, true

	case desktopNotifyMsg:
		return a, nil, true

	case tuistatus.TaskPanelToggleMsg:
		return handled(handleTaskPanelToggle(a))
	case tuistatus.TaskPanelOpenOverlayMsg:
		// Keep the pinned strip; clearing it without relayout left a gap above input.
		a, cmd := setChromeFocus(a, tuichrome.FocusComposer)
		a, tcmd := asApp(overlayCmds.Tasks(a))
		return a, tea.Batch(cmd, tcmd), true
	case tuistatus.QueueEditMsg:
		return handled(handleQueueEdit(a, msg))
	case tuistatus.QueueDeleteMsg:
		return handled(handleQueueDelete(a, msg.Index))
	case tuistatus.ChromeFocusDismissMsg:
		a, cfCmd := setChromeFocus(a, tuichrome.FocusComposer)
		return a, cfCmd, true
	}
	return a, nil, false
}

// updateBashPs handles the bash streaming pipeline and the /ps overlay.
func updateBashPs(a App, msg tea.Msg) (tea.Model, tea.Cmd, bool) {
	ev, ok := a.bash.ApplyStreamMsg(msg)
	if !ok {
		return a, nil, false
	}
	switch {
	case ev.ClosePs:
		a.overlay.ClosePs()
		return a, nil, true
	case ev.RefreshPs:
		return refreshPsOverlay(a), nil, true
	case ev.Kill:
		return handled(handlePsKill(a, ev.KillID))
	case ev.HasInput:
		writeBashStdin(a, ev.InputID, ev.Input)
		return a, nil, true
	case ev.Done:
		return handled(handleBashDone(a, ev.DoneMsg))
	}
	if ev.Paint {
		a = a.applyBashOutcome(a.bash.InlinePaint(a.Theme()))
	}
	if ev.Listen {
		syncPsOverlaySessions(a)
		return a, bashListenCmd(a.bash.Events), true
	}
	return a, nil, true
}

// updateThemeEditor handles the /init result, theme picker, and external
// editor / file-open results.
func updateThemeEditor(a App, msg tea.Msg) (tea.Model, tea.Cmd, bool) {
	switch msg := msg.(type) {
	case initDoneMsg:
		a.chat.AddMessage("tool", tuisess.InitDoneNotice(msg.Path, msg.Err))
		return a, nil, true

	case tuilist.ThemePreviewMsg:
		a = applyThemeByName(a, msg.Name)
		a.chat.RefreshMarkdownStyle()
		return a, nil, true
	case tuilist.ThemeSelectedMsg:
		a = applyThemeByName(a, msg.Name)
		a.chat.RefreshMarkdownStyle()
		a.overlay.CloseThemes()
		if err := config.SaveTheme(msg.Name); err != nil {
			fmt.Fprintf(os.Stderr, "warning: could not save theme: %v\n", err)
		}
		a.chat.AddMessage("tool", fmt.Sprintf("✦ Theme: %s", msg.Name))
		return a, nil, true
	case tuilist.ThemePickerClosedMsg:
		if msg.OriginalName != "" {
			a = applyThemeByName(a, msg.OriginalName)
		}
		a.chat.RefreshMarkdownStyle()
		a.overlay.CloseThemes()
		return a, nil, true

	case editorPreparedMsg:
		return handled(handleEditorPrepared(a, msg))

	case editorDoneMsg:
		if msg.Err != nil {
			a.chat.AddMessage("tool", fmt.Sprintf("⚠  editor: %v", msg.Err))
			return a, nil, true
		}
		if msg.Content != "" {
			return handled(handleSend(a, msg.Content))
		}
		return a, nil, true

	case fileOpenDoneMsg:
		if msg.Err != nil {
			a.chat.AddMessage("tool", fmt.Sprintf("⚠  open %s: %v", msg.Path, msg.Err))
		}
		return a, nil, true
	}
	return a, nil, false
}

// updateMCPPerms handles the file-index refresh, undo/redo results, and the
// MCP and permissions overlays.
func updateMCPPerms(a App, msg tea.Msg) (tea.Model, tea.Cmd, bool) {
	switch msg := msg.(type) {
	case fileIndexRefreshedMsg:
		return a, nil, true

	case undoDoneMsg:
		return handleUndoDone(a, msg), nil, true

	case tuiops.MCPClosedMsg:
		a.overlay.CloseMCP()
		return a, nil, true
	case tuiops.MCPReconnectMsg:
		return handled(handleMCPReconnect(a, msg.Server))
	case tuiops.MCPDisableMsg:
		return handled(handleMCPDisable(a, msg.Server))
	case tuiops.MCPEnableMsg:
		return handled(handleMCPEnable(a, msg.Server))
	case tuiops.MCPToolToggleMsg:
		return handleMCPToolToggle(a, msg.Server, msg.Tool), nil, true
	case mcpActionDoneMsg:
		return handleMCPActionDone(a, msg), nil, true

	case tuiops.PermissionsClosedMsg:
		return handlePermissionsClosed(a, msg), nil, true
	case tuiops.PermissionsChangedMsg:
		return handlePermissionsChanged(a, msg), nil, true
	case tuiops.PermissionsPersistMsg:
		return handlePermissionsPersist(a, msg), nil, true
	}
	return a, nil, false
}

// updateSessionResults handles the session picker and persistence results.
func updateSessionResults(a App, msg tea.Msg) (tea.Model, tea.Cmd, bool) {
	switch msg := msg.(type) {
	case tuilist.SessionSelectedMsg:
		return handled(handleSessionSelected(a, msg.SessionID))
	case tuilist.SessionPickerClosedMsg:
		a.overlay.CloseSessions()
		return a, nil, true
	}
	ev, ok := tuisess.ApplyPersistMsg(msg, a.turn.Stream.CompactFailures)
	if !ok {
		return a, nil, false
	}
	if ev.OpenPicker {
		picker := tuilist.NewSessionsModel(proj.SessionItemsFrom(ev.Sessions))
		picker.SetSize(a.width, a.height)
		a.overlay.OpenSessions(picker)
		return a, nil, true
	}
	if ev.LoadErr != "" {
		a.chat.AddMessage("tool", ev.LoadErr)
		return a, nil, true
	}
	if ev.Load != nil {
		return handled(loadSession(a, ev.Load))
	}
	if ev.SaveErr != "" {
		a.chat.AddMessage("tool", ev.SaveErr)
		return a, nil, true
	}
	if ev.Compact {
		a.turn.Stream.Compacting = false
		a.turn.Stream.CompactFailures = ev.Failures
		if ev.CompactErr != "" {
			a.chat.AddMessage("tool", ev.CompactErr)
			return a, nil, true
		}
		a.sess.History = ev.History
		a = applySystemPrompt(a)
		a = refreshContextUsed(a)
		a.chat.AddMessage("tool", "✦ Conversation compacted")
		a.chat.AddMessage("assistant", ev.Summary)
		return a, saveSessionCmd(a), true
	}
	if ev.ExportErr != "" {
		a.chat.AddMessage("tool", ev.ExportErr)
	} else if ev.ExportOK != "" {
		a.chat.AddMessage("tool", ev.ExportOK)
	}
	return a, nil, true
}
