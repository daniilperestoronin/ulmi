package overlay

import (
	tea "charm.land/bubbletea/v2"
)

func (o *State) updateModels(msg tea.Msg) tea.Cmd {
	p, c := o.ModelsPicker.Update(msg)
	o.ModelsPicker = p
	return c
}

func (o *State) updateAgents(msg tea.Msg) tea.Cmd {
	p, c := o.AgentsPicker.Update(msg)
	o.AgentsPicker = p
	return c
}

func (o *State) updateSessions(msg tea.Msg) tea.Cmd {
	p, c := o.SessionsPicker.Update(msg)
	o.SessionsPicker = p
	return c
}

func (o *State) updateThemes(msg tea.Msg) tea.Cmd {
	p, c := o.ThemesPicker.Update(msg)
	o.ThemesPicker = p
	return c
}

func (o *State) updateMCP(msg tea.Msg) tea.Cmd {
	v, c := o.MCPView.Update(msg)
	o.MCPView = v
	return c
}

func (o *State) updatePermissions(msg tea.Msg) tea.Cmd {
	v, c := o.PermissionsView.Update(msg)
	o.PermissionsView = v
	return c
}

func (o *State) updateTasks(msg tea.Msg) tea.Cmd {
	v, c := o.TasksView.Update(msg)
	o.TasksView = v
	return c
}

func (o *State) updatePs(msg tea.Msg) tea.Cmd {
	v, c := o.PsView.Update(msg)
	o.PsView = v
	return c
}

func (o *State) updateSkills(msg tea.Msg) tea.Cmd {
	p, c := o.SkillsPicker.Update(msg)
	o.SkillsPicker = p
	return c
}

// UpdateConfirm routes a message to the confirm strip.
func (o *State) UpdateConfirm(msg tea.Msg) tea.Cmd {
	v, c := o.ConfirmView.Update(msg)
	o.ConfirmView = v
	return c
}

// UpdateQuestion routes a message to the question strip.
func (o *State) UpdateQuestion(msg tea.Msg) tea.Cmd {
	v, c := o.QuestionView.Update(msg)
	o.QuestionView = v
	return c
}

// UpdateRetry routes a message to the retry strip.
func (o *State) UpdateRetry(msg tea.Msg) tea.Cmd {
	v, c := o.RetryView.Update(msg)
	o.RetryView = v
	return c
}

// UpdateEditor routes a message to the editor window.
func (o *State) UpdateEditor(msg tea.Msg) tea.Cmd {
	v, c := o.EditorOverlay.Update(msg)
	o.EditorOverlay = v
	return c
}

func (o *State) updateDiff(msg tea.Msg) tea.Cmd {
	v, c := o.DiffView.Update(msg)
	o.DiffView = v
	return c
}

func (o *State) updateHelp(msg tea.Msg) tea.Cmd {
	v, c := o.HelpView.Update(msg)
	o.HelpView = v
	return c
}

func (o *State) updateHistorySearch(msg tea.Msg) tea.Cmd {
	v, c := o.HistorySearch.Update(msg)
	o.HistorySearch = v
	return c
}

func (o *State) updateDetails(msg tea.Msg) tea.Cmd {
	v, c := o.DetailsView.Update(msg)
	o.DetailsView = v
	return c
}

func (o *State) updateStatusPanel(msg tea.Msg) tea.Cmd {
	v, c := o.StatusPanel.Update(msg)
	o.StatusPanel = v
	return c
}

func (o *State) updateContext(msg tea.Msg) tea.Cmd {
	v, c := o.ContextView.Update(msg)
	o.ContextView = v
	return c
}

// UpdateWindow routes a message to the window named by id. Unknown ids are
// ignored so a corrupt stack cannot panic.
func (o *State) UpdateWindow(id ID, msg tea.Msg) tea.Cmd {
	switch id {
	case Models:
		return o.updateModels(msg)
	case Agents:
		return o.updateAgents(msg)
	case Help:
		return o.updateHelp(msg)
	case History:
		return o.updateHistorySearch(msg)
	case Details:
		return o.updateDetails(msg)
	case Status:
		return o.updateStatusPanel(msg)
	case Context:
		return o.updateContext(msg)
	case Sessions:
		return o.updateSessions(msg)
	case Themes:
		return o.updateThemes(msg)
	case MCP:
		return o.updateMCP(msg)
	case Permissions:
		return o.updatePermissions(msg)
	case Tasks:
		return o.updateTasks(msg)
	case Ps:
		return o.updatePs(msg)
	case Skills:
		return o.updateSkills(msg)
	case Diff:
		return o.updateDiff(msg)
	case Editor:
		return o.UpdateEditor(msg)
	default:
		return nil
	}
}

// ForwardIfShowing routes msg to id when that window is on the stack.
func (o *State) ForwardIfShowing(id ID, msg tea.Msg) tea.Cmd {
	if o == nil || !o.Showing(id) {
		return nil
	}
	return o.UpdateWindow(id, msg)
}
