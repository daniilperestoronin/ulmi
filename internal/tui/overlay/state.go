// Package overlay owns the TUI window stack and picker models. App holds
// *State and applies chrome from Outcome; this package must not import
// parent tui. Widgets live in ui/*.
package overlay

import (
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/composer"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/list"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/ops"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/status"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/strip"
)

// State groups overlay picker models and chat-strip flags so App copies
// and tests can treat overlays as one object. Composer autocomplete
// pickers (slash, @, $) live here too; CloseAll leaves them alone so
// typing is not dismissed.
//
// Full-screen windows live on Stack (last = top); Showing(id) is derived.
// Chat strips (confirm / question / retry) and composer pickers are not
// windows. App holds *State (never nil after New) so Bubble Tea's value
// copy of App aliases the same overlay instead of cloning picker models
// on every message. Mutate fields through the pointer; do not replace
// a.overlay.
type State struct {
	Stack []ID

	ModelsPicker  list.ModelsModel
	AgentsPicker  list.AgentsModel
	EditorOverlay composer.EditorOverlayModel
	HelpView      list.HelpModel
	HistorySearch composer.HistorySearchModel
	DetailsView   list.DetailsModel
	StatusPanel   status.StatusPanelModel
	ContextView   status.ContextModel

	ShowSlashPicker bool
	SlashPicker     composer.SlashPickerModel

	ShowAtPicker bool
	AtPicker     composer.AtPickerModel

	ShowDollarPicker bool
	DollarPicker     composer.DollarPickerModel

	ShowConfirm bool
	ConfirmView strip.ConfirmModel

	ShowQuestion bool
	QuestionView strip.QuestionModel

	ShowExitConfirm bool

	PermissionsView ops.PermissionsModel
	SessionsPicker  list.SessionsModel
	ThemesPicker    list.ThemePickerModel
	MCPView         ops.MCPModel
	TasksView       ops.TasksModel
	PsView          ops.PsModel
	SkillsPicker    list.SkillsModel
	DiffView        ops.DiffModel

	ShowRetry bool
	RetryView strip.RetryConfirmModel
}

// New allocates picker models. New always uses this so App.overlay is
// never nil after construction; zero-value App in tests must call it too.
func New() *State {
	return &State{
		SlashPicker:  composer.NewSlashPickerModel(),
		DollarPicker: composer.NewDollarPickerModel(),
	}
}
