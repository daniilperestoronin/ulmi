package overlay

import (
	tea "charm.land/bubbletea/v2"

	"github.com/daniilperestoronin/ulmi/internal/tui/ui/composer"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/list"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/ops"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/status"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/strip"
)

// Outcome is chrome data from overlay policy. State never takes App;
// App.applyOverlayOutcome is the only mutator of chat/input/layout.
type Outcome struct {
	Help        *list.HelpModel
	Details     *list.DetailsModel
	Status      *status.StatusPanelModel
	Context     *status.ContextModel
	Themes      *list.ThemePickerModel
	Models      *list.ModelsModel
	Agents      *list.AgentsModel
	Skills      *list.SkillsModel
	Editor      *composer.EditorOverlayModel
	MCP         *ops.MCPModel
	Diff        *ops.DiffModel
	Tasks       *ops.TasksModel
	Ps          *ops.PsModel
	Permissions *ops.PermissionsModel
	Retry       *strip.RetryConfirmModel

	Close      ID
	Notice     string
	ResetInput bool
	Relayout   bool
	Cmd        tea.Cmd

	ReplaceDollar   string
	ReplaceAt       string
	ReplaceEditorAt string
}

// Apply writes window models onto State. Chat notices, input reset, and
// relayout stay on App.applyOverlayOutcome.
func (o *State) Apply(out Outcome) {
	if o == nil {
		return
	}
	if out.Close != "" {
		o.closeWindow(out.Close)
	}
	o.applyOpened(out)
}

func (o *State) applyOpened(out Outcome) {
	if out.Help != nil {
		o.OpenHelp(*out.Help)
	}
	if out.Details != nil {
		o.OpenDetails(*out.Details)
	}
	if out.Status != nil {
		o.OpenStatusPanel(*out.Status)
	}
	if out.Context != nil {
		o.OpenContext(*out.Context)
	}
	if out.Themes != nil {
		o.OpenThemes(*out.Themes)
	}
	o.applyPickers(out)
}

func (o *State) applyPickers(out Outcome) {
	if out.Models != nil {
		o.OpenModels(*out.Models)
	}
	if out.Agents != nil {
		o.OpenAgents(*out.Agents)
	}
	if out.Skills != nil {
		o.OpenSkills(*out.Skills)
	}
	if out.Editor != nil {
		o.OpenEditor(*out.Editor)
	}
	if out.MCP != nil {
		o.OpenMCP(*out.MCP)
	}
	if out.Diff != nil {
		o.OpenDiff(*out.Diff)
	}
	if out.Tasks != nil {
		o.OpenTasks(*out.Tasks)
	}
	if out.Ps != nil {
		o.OpenPs(*out.Ps)
	}
	if out.Permissions != nil {
		o.OpenPermissions(*out.Permissions)
	}
	if out.Retry != nil {
		o.OpenRetry(*out.Retry)
	}
}
