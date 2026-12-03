package tui

import (
	"github.com/daniilperestoronin/ulmi/internal/config"
	"github.com/daniilperestoronin/ulmi/internal/llm"
	"github.com/daniilperestoronin/ulmi/internal/permission"
	"github.com/daniilperestoronin/ulmi/internal/session"
	tuibash "github.com/daniilperestoronin/ulmi/internal/tui/bash"
	tuichrome "github.com/daniilperestoronin/ulmi/internal/tui/chrome"
	tuifocus "github.com/daniilperestoronin/ulmi/internal/tui/focus"
	tuioverlay "github.com/daniilperestoronin/ulmi/internal/tui/overlay"
	tuiperm "github.com/daniilperestoronin/ulmi/internal/tui/perm"
	"github.com/daniilperestoronin/ulmi/internal/tui/proj"
	tuisess "github.com/daniilperestoronin/ulmi/internal/tui/sess"
	tueturn "github.com/daniilperestoronin/ulmi/internal/tui/turn"
	tuiops "github.com/daniilperestoronin/ulmi/internal/tui/ui/ops"
)

// Aliases keep short names in package tui after the coordinator split.
type (
	// Turn is the in-flight agent loop owned by App.
	Turn = tueturn.Turn
	// TurnOutcome is one tagged result from OnStreamDone or OnToolsDone.
	TurnOutcome = tueturn.Outcome
	// OutcomeKind tags TurnOutcome.
	OutcomeKind = tueturn.OutcomeKind
	// StreamDoneInput is the policy and env OnStreamDone needs.
	StreamDoneInput = tueturn.StreamDoneInput
	// ToolsDoneInput is handed to OnToolsDone after App applies tool chrome.
	ToolsDoneInput = tueturn.ToolsDoneInput
	// ToolEnv is the execution environment for a tool batch.
	ToolEnv = tueturn.ToolEnv
	// PermEval pre-screens a tool call.
	PermEval = tueturn.PermEval
	// AskItem is a tool call that requires user confirmation.
	AskItem               = tueturn.AskItem
	streamOpenedMsg       = tueturn.StreamOpenedMsg
	streamErrMsg          = tueturn.StreamErrMsg
	toolsExecutedMsg      = tueturn.ToolsExecutedMsg
	toolProgressMsg       = tueturn.ToolProgressMsg
	toolSoftTimeoutMsg    = tueturn.ToolSoftTimeoutMsg
	streamTokenMsg        = tueturn.TokenMsg
	streamDoneMsg         = tueturn.StreamDoneMsg
	fileIndexRefreshedMsg = tueturn.FileIndexRefreshedMsg

	overlayState = tuioverlay.State
	overlayID    = tuioverlay.ID
	// OverlayOutcome is chrome data from overlay.OpenHelp and related policy.
	OverlayOutcome = tuioverlay.Outcome

	// SessionRuntime is the conversation/persist bucket owned by App.
	SessionRuntime    = tuisess.Runtime
	sessionStats      = tuisess.Stats
	sessionsLoadedMsg = tuisess.ListMsg
	sessionLoadedMsg  = tuisess.LoadedMsg
	sessionSavedMsg   = tuisess.SavedMsg
	compactDoneMsg    = tuisess.CompactDoneMsg
	initDoneMsg       = tuisess.InitDone
	promptHistState   = tuisess.PromptHist

	chromeState = tuichrome.State
	chromeFocus = tuichrome.Focus
	// ChromeOutcome is bottom-chrome apply data for App.applyChromeOutcome.
	ChromeOutcome     = tuichrome.Outcome
	clearToastMsg     = tuichrome.ClearToastMsg
	desktopNotifyMsg  = tuichrome.DesktopNotifyMsg
	clearCopiedMsg    = tuichrome.CopiedClearMsg
	editorPreparedMsg = tuichrome.EditorPrepared
	editorDoneMsg     = tuichrome.EditorDone
	fileOpenDoneMsg   = tuichrome.FileOpenDone
	mcpActionDoneMsg  = tuichrome.MCPActionDone
	undoDoneMsg       = tuichrome.UndoDone

	permState           = tuiperm.State
	pendingConfirmState = tuiperm.Pending
	// PermConfirm is the confirm-dialog payload for App.applyPermOutcome.
	PermConfirm = tuiperm.Confirm
	// PermOutcome is chrome data from permission confirms.
	PermOutcome    = tuiperm.Outcome
	questionMsg    = tuiperm.QuestionMsg
	subagentAskMsg = tuiperm.AskMsg

	sessionFocusState = tuifocus.State
	// FocusOutcome is Session-view chrome for App.applyFocusOutcome.
	FocusOutcome = tuifocus.Outcome

	bashRunState = tuibash.State
	// BashOutcome is PTY chrome for App.applyBashOutcome.
	BashOutcome = tuibash.Outcome

	taskParams   = proj.TaskParams
	batchDoneMsg = proj.BatchDoneMsg
)

func newTurn() *Turn                           { return tueturn.New() }
func newOverlayState() *overlayState           { return tuioverlay.New() }
func newSessionRuntime() *SessionRuntime       { return tuisess.New() }
func newPromptHistState() *promptHistState     { return tuisess.NewPromptHist() }
func newChromeState() *chromeState             { return tuichrome.New() }
func newPermState() *permState                 { return tuiperm.New() }
func newSessionFocusState() *sessionFocusState { return tuifocus.New() }
func newBashRunState() *bashRunState           { return tuibash.New() }

func turnUsageLines(turns []session.TurnRecord) []string { return tuisess.TurnUsageLines(turns) }
func hasForkableHistory(history []llm.Message) bool      { return tuisess.HasForkableHistory(history) }
func builtinSessionMode(name string) (permission.SessionMode, bool) {
	return tuiperm.BuiltinSessionMode(name)
}
func newPermissionsOverlay(cfg config.PermissionsConfig, preset permission.Preset) tuiops.PermissionsModel {
	return tuiperm.NewPermissionsOverlay(cfg, preset)
}
