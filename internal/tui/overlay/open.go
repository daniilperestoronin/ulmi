package overlay

import (
	"github.com/daniilperestoronin/ulmi/internal/mcp"
	"github.com/daniilperestoronin/ulmi/internal/tui/proj"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/composer"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/list"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/ops"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/status"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/strip"
)

// CloseAll hides every full-screen window. Slash/@/$ pickers and chat
// strips (confirm/question/retry) stay so autocomplete and pending
// permission prompts are not dismissed as a side effect.
func (o *State) CloseAll() {
	o.closeWindows()
}

// CloseModels pops the models window.
func (o *State) CloseModels() { o.closeWindow(Models) }

// CloseAgents pops the agents window.
func (o *State) CloseAgents() { o.closeWindow(Agents) }

// CloseEditor pops the editor window.
func (o *State) CloseEditor() { o.closeWindow(Editor) }

// CloseHelp pops the help window.
func (o *State) CloseHelp() { o.closeWindow(Help) }

// CloseHistorySearch pops the history-search window.
func (o *State) CloseHistorySearch() { o.closeWindow(History) }

// CloseDetails pops the details panel.
func (o *State) CloseDetails() { o.closeWindow(Details) }

// CloseStatusPanel pops the status panel.
func (o *State) CloseStatusPanel() { o.closeWindow(Status) }

// CloseContext pops the context panel.
func (o *State) CloseContext() { o.closeWindow(Context) }

// CloseConfirm hides the permission confirm strip.
func (o *State) CloseConfirm() { o.ShowConfirm = false }

// CloseQuestion hides the question strip.
func (o *State) CloseQuestion() { o.ShowQuestion = false }

// CloseExitConfirm hides the exit-confirm strip.
func (o *State) CloseExitConfirm() { o.ShowExitConfirm = false }

// ClosePermissions pops the permissions window.
func (o *State) ClosePermissions() { o.closeWindow(Permissions) }

// CloseSessions pops the sessions window.
func (o *State) CloseSessions() { o.closeWindow(Sessions) }

// CloseThemes pops the themes window.
func (o *State) CloseThemes() { o.closeWindow(Themes) }

// CloseMCP pops the MCP window.
func (o *State) CloseMCP() { o.closeWindow(MCP) }

// CloseTasks pops the tasks window.
func (o *State) CloseTasks() { o.closeWindow(Tasks) }

// ClosePs pops the process-list window.
func (o *State) ClosePs() { o.closeWindow(Ps) }

// CloseSkills pops the skills window.
func (o *State) CloseSkills() { o.closeWindow(Skills) }

// CloseDiff pops the diff window.
func (o *State) CloseDiff() { o.closeWindow(Diff) }

// CloseRetry hides the retry strip.
func (o *State) CloseRetry() { o.ShowRetry = false }

// CloseRetryIfShown hides the retry strip and reports whether it was visible.
func (o *State) CloseRetryIfShown() bool {
	if o == nil || !o.ShowRetry {
		return false
	}
	o.CloseRetry()
	return true
}

// CloseSlashPicker hides the slash autocomplete picker.
func (o *State) CloseSlashPicker() { o.ShowSlashPicker = false }

// CloseAtPicker hides the @-mention picker.
func (o *State) CloseAtPicker() { o.ShowAtPicker = false }

// CloseDollarPicker hides the $-variable picker.
func (o *State) CloseDollarPicker() { o.ShowDollarPicker = false }

// OpenHelp pushes the help window. The model is built by OpenHelp(HelpInput).
func (o *State) OpenHelp(m list.HelpModel) {
	o.HelpView = m
	o.push(Help)
}

// OpenModels pushes the models window.
func (o *State) OpenModels(m list.ModelsModel) {
	o.ModelsPicker = m
	o.push(Models)
}

// OpenAgents pushes the agents window.
func (o *State) OpenAgents(m list.AgentsModel) {
	o.AgentsPicker = m
	o.push(Agents)
}

// OpenThemes pushes the themes window.
func (o *State) OpenThemes(m list.ThemePickerModel) {
	o.ThemesPicker = m
	o.push(Themes)
}

// OpenMCP pushes the MCP window.
func (o *State) OpenMCP(m ops.MCPModel) {
	o.MCPView = m
	o.push(MCP)
}

// OpenSkills pushes the skills window.
func (o *State) OpenSkills(m list.SkillsModel) {
	o.SkillsPicker = m
	o.push(Skills)
}

// OpenDiff pushes the diff window.
func (o *State) OpenDiff(m ops.DiffModel) {
	o.DiffView = m
	o.push(Diff)
}

// OpenPs pushes the process-list window.
func (o *State) OpenPs(m ops.PsModel) {
	o.PsView = m
	o.push(Ps)
}

// OpenTasks pushes the tasks window.
func (o *State) OpenTasks(m ops.TasksModel) {
	o.TasksView = m
	o.push(Tasks)
}

// OpenGlobalTasks pushes the cross-session /agents board.
func (o *State) OpenGlobalTasks(items []ops.TaskItem, w, h int) {
	if o == nil {
		return
	}
	v := ops.NewTasksModel(items)
	v.SetGlobal(true)
	v.SetSize(w, h)
	o.OpenTasks(v)
}

// RefreshMCP rebuilds the MCP overlay in place when it is showing.
func (o *State) RefreshMCP(items []ops.MCPServerItem, w, h int) {
	if o == nil || !o.Showing(MCP) {
		return
	}
	v := ops.NewMCPModelWithDisabled(items, o.MCPView.DisabledTools())
	v.SetSize(w, h)
	o.ReplaceMCP(v)
}

// RefreshMCPFrom rebuilds the MCP overlay from a live manager (nil-safe).
func (o *State) RefreshMCPFrom(mgr *mcp.Manager, w, h int) {
	if mgr == nil {
		return
	}
	o.RefreshMCP(proj.MCPServerItemsFrom(mgr.States()), w, h)
}

// OpenEditor pushes the editor window.
func (o *State) OpenEditor(m composer.EditorOverlayModel) {
	o.EditorOverlay = m
	o.push(Editor)
}

// OpenDetails pushes the details panel.
func (o *State) OpenDetails(m list.DetailsModel) {
	o.DetailsView = m
	o.push(Details)
}

// OpenStatusPanel pushes the status panel.
func (o *State) OpenStatusPanel(m status.StatusPanelModel) {
	o.StatusPanel = m
	o.push(Status)
}

// OpenContext pushes the context panel.
func (o *State) OpenContext(m status.ContextModel) {
	o.ContextView = m
	o.push(Context)
}

// OpenExitConfirm shows the exit-confirm strip.
func (o *State) OpenExitConfirm() { o.ShowExitConfirm = true }

// OpenConfirm shows the permission confirm strip.
func (o *State) OpenConfirm(m strip.ConfirmModel) {
	o.ConfirmView = m
	o.ShowConfirm = true
}

// ReplaceConfirm swaps the confirm strip model without changing visibility.
func (o *State) ReplaceConfirm(m strip.ConfirmModel) { o.ConfirmView = m }

// OpenQuestion shows the question strip.
func (o *State) OpenQuestion(m strip.QuestionModel) {
	o.QuestionView = m
	o.ShowQuestion = true
}

// OpenQuestionFrom builds and shows the question strip.
func (o *State) OpenQuestionFrom(items []strip.QuestionItem, agent string, width int) {
	o.OpenQuestion(strip.NewQuestionModel(items, agent, width))
}

// OpenRetry shows the retry strip.
func (o *State) OpenRetry(m strip.RetryConfirmModel) {
	o.RetryView = m
	o.ShowRetry = true
}

// RetryErr builds the retry strip for a stream failure.
func RetryErr(err string, width int) Outcome {
	m := strip.NewRetryConfirmModel(err, width)
	return Outcome{Retry: &m, Relayout: true}
}

// OpenSessions pushes the sessions window.
func (o *State) OpenSessions(m list.SessionsModel) {
	o.SessionsPicker = m
	o.push(Sessions)
}

// OpenPermissions pushes the permissions window.
func (o *State) OpenPermissions(m ops.PermissionsModel) {
	o.PermissionsView = m
	o.push(Permissions)
}

// OpenHistorySearch pushes the history-search window.
func (o *State) OpenHistorySearch(m composer.HistorySearchModel) {
	o.HistorySearch = m
	o.push(History)
}

// OpenSlash shows the slash autocomplete picker.
func (o *State) OpenSlash() { o.ShowSlashPicker = true }

// OpenDollar shows the $-variable picker.
func (o *State) OpenDollar() { o.ShowDollarPicker = true }

// OpenAt shows the @-mention picker.
func (o *State) OpenAt() { o.ShowAtPicker = true }

// ReplaceSkills swaps the skills picker model.
func (o *State) ReplaceSkills(m list.SkillsModel) { o.SkillsPicker = m }

// ReplaceMCP swaps the MCP overlay model.
func (o *State) ReplaceMCP(m ops.MCPModel) { o.MCPView = m }

// ReplaceDiff swaps the diff viewer model.
func (o *State) ReplaceDiff(m ops.DiffModel) { o.DiffView = m }

// ResetAtPicker replaces the @-mention picker with an empty one.
func (o *State) ResetAtPicker() { o.AtPicker = composer.NewAtPickerModel() }
