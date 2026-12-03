package overlay

import (
	"charm.land/lipgloss/v2"

	"github.com/daniilperestoronin/ulmi/internal/theme"
)

// PaintCentered paints the stack-top window centered over base when it is a
// uniform overlay. Diff and editor have bespoke geometry and are skipped.
func (o *State) PaintCentered(base string, th theme.Theme, w, h int) string {
	id, ok := o.Top()
	if !ok {
		return base
	}
	var content string
	switch id {
	case Models:
		content = o.ModelsPicker.View(th)
	case Agents:
		content = o.AgentsPicker.View(th)
	case Help:
		content = o.HelpView.View(th)
	case History:
		content = o.HistorySearch.View(th)
	case Details:
		content = o.DetailsView.View(th)
	case Status:
		content = o.StatusPanel.View(th)
	case Context:
		content = o.ContextView.View(th)
	case Sessions:
		content = o.SessionsPicker.View(th)
	case Themes:
		content = o.ThemesPicker.View(th)
	case MCP:
		content = o.MCPView.View(th)
	case Permissions:
		content = o.PermissionsView.View(th)
	case Tasks:
		content = o.TasksView.View(th)
	case Ps:
		content = o.PsView.View(th)
	case Skills:
		content = o.SkillsPicker.View(th)
	default:
		return base
	}
	return lipgloss.Place(w, h, lipgloss.Center, lipgloss.Center, content)
}

// PickerHeight is the composer-autocomplete strip height (slash, $, or @).
func (o *State) PickerHeight() int {
	if o == nil {
		return 0
	}
	switch {
	case o.ShowSlashPicker:
		return o.SlashPicker.Height()
	case o.ShowDollarPicker:
		return o.DollarPicker.Height()
	case o.ShowAtPicker:
		return o.AtPicker.Height()
	}
	return 0
}

// Relayout sizes pickers, strips, and windows for the current frame.
func (o *State) Relayout(w, h int) {
	if o == nil {
		return
	}
	o.SlashPicker.SetSize(w)
	o.DollarPicker.SetSize(w)
	o.AtPicker.SetSize(w)
	o.ResizeCentered(w, h)
	if o.ShowConfirm {
		o.ConfirmView.SetWidth(w)
	}
	if o.ShowQuestion {
		o.QuestionView.SetWidth(w)
	}
	if o.ShowRetry {
		o.RetryView.SetWidth(w)
	}
	if o.Showing(Diff) {
		o.DiffView.SetSize(w, h)
	}
	if o.Showing(Editor) {
		overlayH := h
		if o.ShowAtPicker && !o.AtPicker.IsEmpty() {
			o.AtPicker.SetSize(w)
			overlayH = h - o.AtPicker.Height()
			if overlayH < 4 {
				overlayH = 4
			}
		}
		o.EditorOverlay.SetSize(w, overlayH)
	}
}

// PaintLayers is the chrome strings PaintMain stacks.
type PaintLayers struct {
	Status string
	Chat   string
	Pinned []string
	Toast  string
	Input  string
	Hints  string
}

// PaintMain joins chrome layers and paints the top overlay window.
func (o *State) PaintMain(th theme.Theme, w, h int, layers PaintLayers) string {
	parts := []string{layers.Status, layers.Chat}
	if o.ShowSlashPicker {
		parts = append(parts, o.SlashPicker.View(th))
	}
	if o.ShowDollarPicker {
		parts = append(parts, o.DollarPicker.View(th))
	}
	if o.ShowAtPicker {
		parts = append(parts, o.AtPicker.View(th))
	}
	parts = append(parts, layers.Pinned...)
	if layers.Toast != "" {
		parts = append(parts, layers.Toast)
	}
	parts = append(parts, layers.Input, layers.Hints)
	base := lipgloss.JoinVertical(lipgloss.Top, parts...)
	base = o.PaintCentered(base, th, w, h)
	top, _ := o.Top()
	if top == Diff {
		base = o.DiffView.View(th)
	}
	if top == Editor {
		if o.ShowAtPicker && !o.AtPicker.IsEmpty() {
			base = lipgloss.JoinVertical(lipgloss.Top, o.EditorOverlay.View(th), o.AtPicker.View(th))
		} else {
			base = o.EditorOverlay.View(th)
		}
	}
	return base
}

// ResizeCentered sizes every uniform window still on the stack.
func (o *State) ResizeCentered(w, h int) {
	if o.Showing(Models) {
		o.ModelsPicker.SetSize(w, h)
	}
	if o.Showing(Agents) {
		o.AgentsPicker.SetSize(w, h)
	}
	if o.Showing(Help) {
		o.HelpView.SetSize(w, h)
	}
	if o.Showing(History) {
		o.HistorySearch.SetSize(w, h)
	}
	if o.Showing(Details) {
		o.DetailsView.SetSize(w)
	}
	if o.Showing(Status) {
		o.StatusPanel.SetSize(w)
	}
	if o.Showing(Context) {
		o.ContextView.SetSize(w)
	}
	if o.Showing(Sessions) {
		o.SessionsPicker.SetSize(w, h)
	}
	if o.Showing(Themes) {
		o.ThemesPicker.SetSize(w, h)
	}
	if o.Showing(MCP) {
		o.MCPView.SetSize(w, h)
	}
	if o.Showing(Permissions) {
		o.PermissionsView.SetSize(w, h)
	}
	if o.Showing(Tasks) {
		o.TasksView.SetSize(w, h)
	}
	if o.Showing(Ps) {
		o.PsView.SetSize(w, h)
	}
	if o.Showing(Skills) {
		o.SkillsPicker.SetSize(w, h)
	}
}
