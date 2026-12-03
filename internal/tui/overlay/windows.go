package overlay

import (
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/daniilperestoronin/ulmi/internal/diff"
	"github.com/daniilperestoronin/ulmi/internal/llm"
	"github.com/daniilperestoronin/ulmi/internal/skill"
	"github.com/daniilperestoronin/ulmi/internal/theme"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/composer"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/list"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/ops"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/status"
)

// ToggleDetails opens or closes the session-statistics panel.
func ToggleDetails(showing bool, data list.DetailsData, width int) Outcome {
	if showing {
		return Outcome{Close: Details}
	}
	m := list.NewDetailsModel(data)
	m.SetSize(width)
	return Outcome{Details: &m}
}

// ToggleStatus opens or closes the extended session status panel.
func ToggleStatus(showing bool, data status.StatusPanelData, width int) Outcome {
	if showing {
		return Outcome{Close: Status}
	}
	m := status.NewStatusPanelModel(data)
	m.SetSize(width)
	return Outcome{Status: &m}
}

// ToggleContext opens or closes the context-window breakdown panel.
func ToggleContext(showing bool, data status.ContextData, width int) Outcome {
	if showing {
		return Outcome{Close: Context}
	}
	m := status.NewContextModel(data)
	m.SetSize(width)
	return Outcome{Context: &m}
}

// OpenThemes builds the theme picker window.
func OpenThemes(themes []theme.Theme, current string, w, h int) Outcome {
	picker := list.NewThemePickerModel(themes, current)
	picker.SetSize(w, h)
	return Outcome{Themes: &picker}
}

// OpenEditor builds the full-screen composer editor. Streaming callers
// should skip this and return a zero Outcome.
func OpenEditor(seed string, w, h int) Outcome {
	ov := composer.NewEditorOverlayModel(seed)
	ov.SetSize(w, h)
	return Outcome{Editor: &ov, ResetInput: true, Relayout: true, Cmd: ov.Init()}
}

// OpenModels builds the model picker window.
func OpenModels(models []llm.ModelInfo, groups []llm.Group, current string, w, h int) Outcome {
	picker := list.NewModelsModel(models, groups, current)
	picker.SetSize(w, h)
	return Outcome{Models: &picker}
}

// OpenAgents builds the agent picker window.
func OpenAgents(items []list.AgentItem, current string, w, h int) Outcome {
	picker := list.NewAgentsModel(items, current)
	picker.SetSize(w, h)
	return Outcome{Agents: &picker}
}

// OpenAgentsForSession prefers the active session mode when it matches a
// profile, so Shift+Tab and /mode stay aligned. Falls back to defName.
func OpenAgentsForSession(items []list.AgentItem, defName, mode string, w, h int) Outcome {
	current := defName
	if mode != "" {
		for _, it := range items {
			if it.Name == mode {
				current = mode
				break
			}
		}
	}
	return OpenAgents(items, current, w, h)
}

// OpenMCP builds the MCP overlay.
func OpenMCP(items []ops.MCPServerItem, disabled map[string]bool, w, h int) Outcome {
	v := ops.NewMCPModelWithDisabled(items, disabled)
	v.SetSize(w, h)
	return Outcome{MCP: &v}
}

// OpenSkills builds the skill picker window.
func OpenSkills(all, active []skill.Skill, w, h int) Outcome {
	picker := list.NewSkillsModel(all, active)
	picker.SetSize(w, h)
	return Outcome{Skills: &picker}
}

// ReplaceSkills rebuilds the skill picker in place (stack already showing).
func ReplaceSkills(all, active []skill.Skill, w, h int) list.SkillsModel {
	picker := list.NewSkillsModel(all, active)
	picker.SetSize(w, h)
	return picker
}

// OpenDiff builds the workspace diff viewer. Cmd is the refresh tick.
func OpenDiff(data diff.ViewerData, dir string, w, h int, refresh tea.Cmd) Outcome {
	dv := ops.NewDiffModel(data, dir)
	dv.SetSize(w, h)
	return Outcome{Diff: &dv, Cmd: refresh}
}

// OpenTasks builds the task list window.
func OpenTasks(items []ops.TaskItem, w, h int) Outcome {
	v := ops.NewTasksModel(items)
	v.SetGlobal(false)
	v.SetSize(w, h)
	return Outcome{Tasks: &v}
}

// OpenPs builds the process-list window.
func OpenPs(items []ops.ShellItem, w, h int) Outcome {
	v := ops.NewPsModel(items)
	v.SetSize(w, h)
	return Outcome{Ps: &v}
}

// OpenPermissions builds the permissions editor. Relayout follows because
// the window replaces the composer.
func OpenPermissions(m ops.PermissionsModel, w, h int) Outcome {
	m.SetSize(w, h)
	return Outcome{Permissions: &m, Relayout: true}
}

// DiffRefreshCmd ticks the workspace diff viewer.
func DiffRefreshCmd() tea.Cmd {
	return tea.Tick(2*time.Second, func(time.Time) tea.Msg {
		return ops.DiffRefreshTickMsg{}
	})
}

// ApplyDiffSource switches the viewer to sourceIndex with the given files.
func ApplyDiffSource(cur diff.ViewerData, sourceIndex int, files []diff.FileChange) (diff.ViewerData, bool) {
	if sourceIndex < 0 || sourceIndex >= len(cur.Sources) {
		return cur, false
	}
	cur.SourceIndex = sourceIndex
	cur.Files = files
	cur.FileIndex = 0
	return cur, true
}
