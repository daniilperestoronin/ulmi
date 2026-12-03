package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/daniilperestoronin/ulmi/internal/config"
	"github.com/daniilperestoronin/ulmi/internal/llm"
	"github.com/daniilperestoronin/ulmi/internal/prompthistory"
	"github.com/daniilperestoronin/ulmi/internal/session"
	tuichrome "github.com/daniilperestoronin/ulmi/internal/tui/chrome"
	"github.com/daniilperestoronin/ulmi/internal/tui/proj"
	tuisess "github.com/daniilperestoronin/ulmi/internal/tui/sess"
	tueturn "github.com/daniilperestoronin/ulmi/internal/tui/turn"
	tuiops "github.com/daniilperestoronin/ulmi/internal/tui/ui/ops"
	tuistatus "github.com/daniilperestoronin/ulmi/internal/tui/ui/status"
)

var handleNew = func(a App) (tea.Model, tea.Cmd) {
	a.sess.ResetKeepingSystem()
	a.turn.ResetForNew()
	a, _ = a.applyChromeOutcome(tuichrome.ResetSession())
	a = applySystemPrompt(a)
	syncSubagentSession(a)
	tuichrome.DiscardMgr(a.deps.snapshotMgr)
	a.deps.snapshotMgr = nil
	a.deps.snapshotSID = ""
	a.bash.ClearShells()
	a.chat.AddMessage("tool", tuichrome.NewSession().ChatNotice)
	return a, nil
}

var handleInit = func(a App) (tea.Model, tea.Cmd) {
	return a, func() tea.Msg {
		path, err := tuisess.WriteStarterConfig()
		return initDoneMsg{Path: path, Err: err}
	}
}

var handleSessions = func(a App) (tea.Model, tea.Cmd) {
	if a.sess.Store == nil {
		a.chat.AddMessage("tool", tuisess.SessionsUnconfigured)
		return a, nil
	}
	return a, a.sess.ListCmd(a.Context())
}

var handleSessionSelected = func(a App, id string) (tea.Model, tea.Cmd) {
	a.overlay.CloseSessions()
	if a.sess.Store == nil {
		return a, nil
	}
	return a, a.sess.LoadCmd(a.Context(), id)
}

var loadSession = func(a App, sess *session.Session) (tea.Model, tea.Cmd) {
	return loadSessionWithNotice(a, sess, tuisess.ResumeNotice(sess.Title))
}

var loadSessionWithNotice = func(a App, sess *session.Session, notice string) (tea.Model, tea.Cmd) {
	a.sess.LoadFrom(sess)
	a = applySessionUsageTotals(a)
	if sw := proj.LoadedSessionModel(a.deps.registry, a.deps.model, sess.Model); sw.OK {
		a.deps.model = sw.Model
		a.deps.provider = sw.Provider
		a.status.Model = sw.Status
		a = refreshModelInfo(a)
	}
	proj.RebuildLoadedChat(&a.chat, sess)
	if notice != "" {
		a.chat.AddMessage("tool", notice)
	}
	syncSubagentSession(a)
	return a, nil
}

var handleCompact = func(a App) (tea.Model, tea.Cmd) {
	if notice, blocked := tuisess.CompactBlocked(a.turn.Stream.Streaming, len(a.sess.History)); blocked {
		if notice != "" {
			a.chat.AddMessage("tool", notice)
		}
		return a, nil
	}
	return a, a.sess.CompactCmd(a.Context(), a.deps.provider, a.deps.model, 0)
}

const autoCompactKeepRecent = 6

var maybeAutoCompact = func(a App) (App, tea.Cmd) {
	if !tuisess.ShouldAutoCompact(
		a.sess.ModelInfo.ContextWindow, a.sess.AutoCompactTokens,
		a.status.ContextUsed, a.turn.Stream.CompactFailures,
		len(a.sess.History), a.turn.Stream.Compacting,
	) {
		return a, nil
	}
	a.turn.Stream.Compacting = true
	a.chat.AddMessage("tool", tuisess.AutoCompactNotice)
	return a, a.sess.CompactCmd(a.Context(), a.deps.provider, a.deps.model, autoCompactKeepRecent)
}

var handleExport = func(a App) (tea.Model, tea.Cmd) {
	return a, a.sess.ExportCmd(a.deps.model, a.deps.agentDef.Name, a.status.Cost)
}

var handleUndo = func(a App) (tea.Model, tea.Cmd) {
	return a.applyChromeOutcome(tuichrome.Undo(a.deps.snapshotMgr, false))
}
var handleRedo = func(a App) (tea.Model, tea.Cmd) {
	return a.applyChromeOutcome(tuichrome.Undo(a.deps.snapshotMgr, true))
}

var handleUndoDone = func(a App, msg undoDoneMsg) tea.Model {
	a, _ = a.applyChromeOutcome(tuichrome.Outcome{
		ChatNotices: tuichrome.UndoNotices(msg.IsRedo, msg.Result, msg.Err),
	})
	return a
}

// ExitDump holds data printed to the terminal after the TUI leaves the
// alternate screen.
type ExitDump struct {
	SessionID  string
	Transcript string // full in-TUI chat render; "" if the chat is empty
}

// CollectExitDump returns the session id and optional chat transcript for
// post-exit printing. Transcript is empty when the chat has no messages.
// Named distinctly from the ExitDump type so it can be a package function.
func CollectExitDump(a App) ExitDump {
	return ExitDump{
		SessionID:  a.sess.ID,
		Transcript: a.chat.ExitTranscript(),
	}
}

var saveSessionCmd = func(a App) tea.Cmd {
	return a.sess.SaveCmd(a.Context(), a.deps.model, a.deps.agentDef.Name, a.status.Cost)
}

const ephemeralSnapshotSID = "ephemeral"

// ensureSnapshotManager opens or rebinds the per-session snapshot manager.
// A nil opener leaves undo disabled. Open failures toast and leave the
// manager nil; the session id is still recorded so we do not retry every
// tool call.
var ensureSnapshotManager = func(a App) App {
	b := tuichrome.RebindSnapshot(a.deps.snapshotOpen, a.deps.snapshotSID, a.sess.ID, a.status.Dir, a.deps.snapshotMgr)
	if b.Skip {
		return a
	}
	a.deps.snapshotSID = b.SID
	a.deps.snapshotMgr = b.Mgr
	if b.Out.ToastText != "" {
		a, _ = a.applyChromeOutcome(b.Out)
	}
	return a
}

var handleForkSlash = func(a App) (tea.Model, tea.Cmd) {
	if notice := tuisess.ForkBlocked(a.turn.Stream.Streaming, a.sess.CanFork()); notice != "" {
		a.chat.AddMessage("tool", notice)
		return a, nil
	}
	goal := a.sess.Goal
	forked, err := a.sess.Fork(a.Context(), a.deps.model, a.deps.agentDef.Name, a.status.Cost)
	if err != nil {
		a.chat.AddMessage("tool", tuisess.ForkFailed(err))
		return a, nil
	}
	m, cmd := loadSessionWithNotice(a, forked, tuisess.ForkNotice(forked.Title))
	app, ok := m.(App)
	if !ok {
		return m, cmd
	}
	app.sess.Goal = goal
	if goal != "" {
		app = applySystemPrompt(app)
	}
	return ensureSnapshotManager(app), cmd
}

// WithPromptHistory attaches a prompt-history store and loads project-scoped
// entries into the input navigator. Pass nil store to keep in-memory-only recall
// for the current process after the first Push.
func WithPromptHistory(store prompthistory.Store, cfg config.PromptHistoryConfig) Option {
	return func(a *App) {
		if !cfg.IsEnabled() {
			a.promptHist.Store = nil
			a.promptHist.Nav = nil
			a.promptHist.Max = 0
			a.input.SetHistoryNavigator(nil)
			return
		}
		a.promptHist.Store = store
		a.promptHist.Max = cfg.MaxEntriesOrDefault()
		nav := prompthistory.NewNavigator()
		a.promptHist.Nav = nav
		a.input.SetHistoryNavigator(nav)
		if store != nil {
			reloadPromptHistory(*a)
		}
	}
}

var reloadPromptHistory = func(a App) {
	tuisess.ReloadPromptNav(withLogIdentity(a.Context(), a), a.promptHist.Store, a.promptHist.Nav, a.status.Dir)
}

var recordPromptHistory = func(a App, text string) {
	tuisess.RecordPrompt(withLogIdentity(a.Context(), a), tuisess.PromptRecord{
		Store:     a.promptHist.Store,
		Nav:       a.promptHist.Nav,
		Text:      text,
		CWD:       a.status.Dir,
		SessionID: a.sess.ID,
		Limit:     a.promptHist.Max,
	})
}

var openHistorySearch = func(a App) tea.Model {
	var entries []string
	if a.promptHist.Nav != nil {
		entries = a.promptHist.Nav.Entries()
	}
	a.overlay.OpenHistory(entries, a.input.Value(), a.width, a.height)
	return a
}

var recordStreamUsage = func(a App, usage llm.Usage) App {
	if usage.IsZero() {
		usage = tuisess.EstimateMissingUsage(a.deps.model, a.sess.History, a.chat.LastAssistantText())
	}
	sum, cost := a.sess.RecordStreamUsage(a.sess.ModelInfo, usage, a.deps.model)
	a.status.Tokens = sum
	a = refreshContextUsed(a)
	if a.status.ContextUsed == 0 {
		a.status.ContextUsed = usage.ContextTokens()
	}
	a.status.Cost = cost
	return a
}

var finishTurnUsage = func(a App) App {
	line, ok := a.sess.FinishTurn()
	if !ok {
		return a
	}
	a.chat.SetLastAssistantUsage(line)
	a.turn.UsageFinished = true
	return a
}

var applySessionUsageTotals = func(a App) App {
	sum, cost := a.sess.ApplyUsageTotals(a.sess.ModelInfo)
	a.status.Tokens = sum
	a.status.Cost = cost
	a = refreshContextUsed(a)
	if a.status.ContextUsed == 0 {
		a.status.ContextUsed = a.sess.Stats.LastTurn.Usage.ContextTokens()
	}
	return a
}

var refreshContextUsed = func(a App) App {
	a.status.ContextUsed = buildContextData(a).EstimatedTotal
	return a
}

var rollupSubagentUsage = func(a App, job tuiops.TaskItem) App {
	if job.InputTokens == 0 && job.OutputTokens == 0 {
		return a
	}
	intoTurn := a.turn.Stream.Streaming || a.turn.Stream.ToolRunning
	sum, cost := a.sess.AddJobUsage(a.sess.ModelInfo, job.InputTokens, job.OutputTokens, intoTurn)
	a.status.Tokens = sum
	a.status.Cost += cost
	return a
}

var buildContextData = func(a App) tuistatus.ContextData {
	last := ""
	streaming := a.turn.Stream.Streaming || a.turn.Stream.ToolRunning
	if streaming {
		last = a.chat.LastAssistantText()
	}
	return proj.BuildContextData(proj.ContextInput{
		Model:            a.deps.model,
		History:          a.sess.History,
		Streaming:        streaming,
		LastAssistant:    last,
		ToolDefs:         tueturn.ToolDefs(a.deps.tools),
		Skills:           a.deps.skillCatalog,
		ContextWindow:    a.sess.ModelInfo.ContextWindow,
		SessionTokens:    a.status.Tokens,
		AutoCompactAt:    a.sess.AutoCompactTokens,
		MaxOutput:        a.sess.ModelInfo.MaxOutput,
		CacheReadTokens:  a.sess.Stats.CacheReadTokens,
		CacheWriteTokens: a.sess.Stats.CacheWriteTokens,
		CacheHitRate:     a.sess.Stats.CostUsage().CacheHitRate(),
	})
}
