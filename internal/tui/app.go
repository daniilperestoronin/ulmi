// Package tui implements the Bubble Tea terminal user interface for ulmi.
package tui

import (
	"context"

	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/daniilperestoronin/ulmi/internal/agent"
	"github.com/daniilperestoronin/ulmi/internal/config"
	"github.com/daniilperestoronin/ulmi/internal/llm"
	"github.com/daniilperestoronin/ulmi/internal/mcp"
	"github.com/daniilperestoronin/ulmi/internal/mention"
	"github.com/daniilperestoronin/ulmi/internal/mention/index"
	"github.com/daniilperestoronin/ulmi/internal/skill"
	"github.com/daniilperestoronin/ulmi/internal/slash"
	"github.com/daniilperestoronin/ulmi/internal/snapshot"
	"github.com/daniilperestoronin/ulmi/internal/taskmgr"
	"github.com/daniilperestoronin/ulmi/internal/theme"
	"github.com/daniilperestoronin/ulmi/internal/tool"
	"github.com/daniilperestoronin/ulmi/internal/tui/fileopener"
	tuifocus "github.com/daniilperestoronin/ulmi/internal/tui/focus"
	"github.com/daniilperestoronin/ulmi/internal/tui/keymap"
	tuioverlay "github.com/daniilperestoronin/ulmi/internal/tui/overlay"
	tuichat "github.com/daniilperestoronin/ulmi/internal/tui/ui/chat"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/composer"
	tuistatus "github.com/daniilperestoronin/ulmi/internal/tui/ui/status"
)

// ── App ───────────────────────────────────────────────────────────────────────

// App is the root BubbleTea model: a message router plus named chrome-apply
// points. Feature logic lives on pointer buckets. App stays a value tea.Model;
// do not switch to a pointer receiver without a test that tea.Cmd mutations show.
type App struct {
	status  tuistatus.StatusModel
	chat    tuichat.ChatModel
	input   composer.InputModel
	spinner spinner.Model

	overlay  *overlayState // pointer so TEA value-copies alias picker models
	deps     *Deps         // never nil after New; mutate fields, do not replace
	sess     *SessionRuntime
	turn     *Turn
	chrome   *chromeState
	perm     *permState
	km       keymap.Keymap
	slashReg *slash.Registry // never nil after New

	th            theme.Theme // WithTheme / /themes; View(th) takes a.Theme()
	fileOpener    fileopener.Config
	loginShell    string
	leaderMode    bool
	showThinking  bool
	width, height int

	appCtx    context.Context
	cancelApp context.CancelFunc

	mouseEnabled bool
	promptHist   *promptHistState
	focus        *sessionFocusState
	bash         *bashRunState
	shellMode    config.ShellModeConfig
}

// inputHeight is the fixed height of the input box.
const inputHeight = 6

// Option configures App during New. Each option runs against a pointer only
// inside the constructor; New still returns a value tea.Model. Do not add
// pointer-App methods — runtime mutations use buckets and outcomes.
type Option func(*App)

// New creates an App ready to pass to tea.NewProgram. Options are applied
// before New returns so composition-root wiring is already on the value.
//
//	app := tui.New(provider, model, reg,
//	    tui.WithSlashRegistry(slashReg),
//	    tui.WithTools(tools),
//	    tui.WithTheme(name),
//	)
func New(provider llm.Provider, modelID string, registry *llm.Registry, opts ...Option) App {
	sp := spinner.New()
	sp.Spinner = spinner.MiniDot

	status := tuistatus.NewStatusModel()
	status.Model = modelID

	appCtx, cancelApp := context.WithCancel(context.Background()) // root; quit cancels it
	th := theme.LoadOrDefault("")
	a := App{
		status:       status,
		chat:         tuichat.NewChatModel(),
		input:        composer.NewInputModel(),
		spinner:      sp,
		deps:         newDeps(provider, modelID, registry),
		sess:         newSessionRuntime(),
		turn:         newTurn(),
		appCtx:       appCtx,
		cancelApp:    cancelApp,
		perm:         newPermState(),
		km:           keymap.Default(),
		slashReg:     slash.NewRegistry(nil),
		th:           th,
		overlay:      newOverlayState(),
		bash:         newBashRunState(),
		focus:        newSessionFocusState(),
		chrome:       newChromeState(),
		promptHist:   newPromptHistState(),
		mouseEnabled: true,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&a)
		}
	}
	return a
}

// Theme returns the palette this App renders with. Hand-built App values
// with an empty Name fall back to the built-in default.
func (a App) Theme() theme.Theme {
	if a.th.Name != "" {
		return a.th
	}
	return theme.LoadOrDefault("")
}

// Context returns the app-lifetime context, cancelled when the TUI quits.
// The nil-App fallback is Background for tests that construct App by hand.
func (a App) Context() context.Context {
	if a.appCtx != nil {
		return a.appCtx
	}
	return context.Background()
}

// withLogIdentity mixes session_id and model onto ctx. Context() stays the
// bare cancel scope so tests can compare identity; stream and persist wrap
// at the I/O boundary instead.
func withLogIdentity(ctx context.Context, a App) context.Context {
	model := ""
	if a.deps != nil {
		model = a.deps.model
	}
	return a.sess.WithLogIdentity(ctx, model)
}

// LogContext returns the app cancel scope with session_id and model mixed
// in for slog. Use this at I/O boundaries outside package tui.
var LogContext = func(a App) context.Context {
	return withLogIdentity(a.Context(), a)
}

var cancelLifetime = func(a App) {
	if a.cancelApp != nil {
		a.cancelApp()
	}
}

var quit = func(a App) (tea.Model, tea.Cmd) {
	cancelLifetime(a)
	return a, tea.Quit
}

// Init starts spinner, input, and optional event listeners.
func (a App) Init() tea.Cmd {
	cmds := []tea.Cmd{a.spinner.Tick, a.input.Init()}
	if a.chrome.TaskEvents != nil {
		cmds = append(cmds, taskListenCmd(a.chrome.TaskEvents))
	}
	if cmd := ensureAskListen(a); cmd != nil {
		cmds = append(cmds, cmd)
	}
	if cmd := ensureQuestionListen(a); cmd != nil {
		cmds = append(cmds, cmd)
	}
	return tea.Batch(cmds...)
}

// Update handles TUI messages and returns the next model and commands.
func (a App) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	for _, dispatch := range updateDispatchers {
		if m, c, ok := dispatch(a, msg); ok {
			return m, c
		}
	}
	return updateFallback(a, msg)
}

// updateFallback routes messages that no dispatcher claimed: to an open picker
// overlay, otherwise to the chat and input sub-models.
var updateFallback = func(a App, msg tea.Msg) (tea.Model, tea.Cmd) {
	if id, ok := a.overlay.Top(); ok {
		return a, a.overlay.UpdateWindow(id, msg)
	}

	// Delegate remaining messages to sub-models.
	var cmds []tea.Cmd

	newChat, chatCmd := a.chat.Update(msg)
	a.chat = newChat
	cmds = append(cmds, chatCmd)

	newInput, inputCmd := a.input.Update(msg)
	a.input = newInput
	a.input.SyncShellChrome()
	cmds = append(cmds, inputCmd)

	return a, tea.Batch(cmds...)
}

// ── Layout ────────────────────────────────────────────────────────────────────

func (a App) relayout() App {
	pickerH := a.overlay.PickerHeight()
	panelH := pinnedPanelHeight(a)
	toastH := 0
	if a.chrome.Toast.Alive() {
		toastH = 1
	}
	if a.focus.Active() {
		composerH := 0
		job, ok := lookupFocusJob(a, a.focus.JobID)
		if tuifocus.ComposerActive(job, ok) {
			composerH = inputHeight
		}
		a.status.SetSize(a.width)
		a.focus.Relayout(a.width, a.height, composerH)
		return a
	}
	chatH := tuioverlay.ChatHeight(a.height, inputHeight, pickerH, panelH, toastH)
	a.status.SetSize(a.width)
	a.chat.SetSize(a.width, chatH)
	a.input.SetSize(a.width, inputHeight)
	a.overlay.Relayout(a.width, a.height)
	if a.bash.Terminal != nil {
		a.bash.Terminal.SetWidth(a.width)
		a = a.applyBashOutcome(a.bash.InlinePaint(a.Theme()))
	}
	return a
}

// ── Key handling ──────────────────────────────────────────────────────────────

func handleKey(a App, msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	key := msg.String()

	// Sub-agent Session view owns all keys while focused (except exit confirm).
	if a.focus.Active() && !a.overlay.ShowExitConfirm {
		job, ok := lookupFocusJob(a, a.focus.JobID)
		res := a.focus.HandleKey(msg, tuifocus.JobRunning(job, ok), tuifocus.ComposerActive(job, ok))
		if res.Close {
			return closeSessionFocus(a)
		}
		return a, res.Cmd
	}

	// Route through the input contexts in priority order; the first to consume
	// the key wins. Anything left over goes to the composer.
	for _, route := range keyRouters {
		if m, c, ok := route(a, msg, key); ok {
			return m, c
		}
	}
	return handleComposerKey(a, msg)
}

// View renders the full TUI frame.
func (a App) View() tea.View {
	mouseMode := tea.MouseModeNone
	if a.mouseEnabled {
		mouseMode = tea.MouseModeCellMotion
	}
	t := a.Theme()
	v := tea.View{
		AltScreen:       true,
		MouseMode:       mouseMode,
		BackgroundColor: lipgloss.Color(t.Background),
		ForegroundColor: lipgloss.Color(t.Normal),
	}
	if a.width == 0 {
		v.SetContent("Loading…")
		return v
	}

	top, _ := a.overlay.Top()
	hintsState := tuioverlay.Hints(tuioverlay.HintsInput{
		Streaming: a.turn.Stream.Streaming, ToolRunning: a.turn.Stream.ToolRunning,
		ToolRunningSoft: a.turn.Stream.ToolRunningSoft, QueuedMessages: a.turn.Queue.Occupied(),
		ShowTaskPanel: a.chrome.ShowTaskPanel, LeaderMode: a.leaderMode, Top: top,
		ExitConfirm: a.overlay.ShowExitConfirm, ShowConfirm: a.overlay.ShowConfirm,
		ShowRetry: a.overlay.ShowRetry, HasWindow: a.overlay.HasWindow(),
		ChatAtBottom: a.chat.AtBottom(), Copied: a.status.Copied, MouseEnabled: a.mouseEnabled,
		BashRunning: a.bash.Terminal != nil && a.bash.Terminal.IsRunning(),
		LeaderKey:   a.km.Leader(), Width: a.width,
	})

	if a.focus.Active() {
		job, ok := lookupFocusJob(a, a.focus.JobID)
		v.SetContent(a.focus.LayoutView(t, a.width, a.status.View(t), tuifocus.LayoutFlags{
			Hints: hintsState, Running: tuifocus.JobRunning(job, ok),
			Resumable: tuifocus.JobResumable(job, ok), ComposerActive: tuifocus.ComposerActive(job, ok),
		}))
		return v
	}

	toast := ""
	if a.chrome.Toast.Alive() {
		toast = a.chrome.Toast.View(t)
	}
	v.SetContent(a.overlay.PaintMain(
		t, a.width, a.height,
		tuioverlay.PaintLayers{
			Status: a.status.View(t),
			Chat:   a.chat.View(t),
			Pinned: pinnedPanelViews(a),
			Toast:  toast,
			Input:  a.input.View(t),
			Hints:  tuistatus.HintsView(hintsState, t),
		},
	))
	return v
}

// Deps is the TUI composition-root container: provider, registries, and
// managers that App routes to. App holds *Deps (never nil after New). Mutate
// fields through the pointer; do not replace a.deps. Bubble Tea copies App by
// value, so a shared pointer keeps the same services aliased across Update.
type Deps struct {
	provider llm.Provider
	registry *llm.Registry
	model    string

	tools    *tool.Registry
	allTools *tool.Registry
	agentDef agent.Def
	agentReg *agent.Registry

	mcpManager   *mcp.Manager
	taskMgr      *taskmgr.Manager
	snapshotMgr  *snapshot.Manager
	snapshotOpen snapshot.OpenFunc
	snapshotSID  string

	skillCatalog    *skill.Catalog
	fileIndex       *index.Index
	mentionResolver *mention.Resolver

	// activeGroup is the model-group name selected by the user (empty = none).
	activeGroup string
	// promptCache is forwarded on every LLM request.
	promptCache llm.CacheConfig
	themes      []theme.Theme
}

func newDeps(provider llm.Provider, modelID string, registry *llm.Registry) *Deps {
	return &Deps{
		provider: provider,
		model:    modelID,
		registry: registry,
		agentDef: agent.BuildDef,
	}
}
