package status

import (
	"fmt"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/daniilperestoronin/ulmi/internal/theme"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/kit"
)

// TaskPanelToggleMsg toggles the pinned task panel.
type TaskPanelToggleMsg struct{}

// TaskPanelOpenOverlayMsg opens the full /tasks overlay from the panel.
type TaskPanelOpenOverlayMsg struct{}

// TaskOpenSessionMsg opens the full-screen Session view for a sub-agent job.
type TaskOpenSessionMsg struct {
	ID string
}

// PanelJob is the pinned-strip projection of a sub-agent job.
type PanelJob struct {
	ID             string
	Agent          string
	Status         string
	Description    string
	ProgressPhase  string
	ProgressDetail string
	LastStep       string
	InputTokens    int
	OutputTokens   int
}

// TaskPanelModel is a compact pinned strip of running/pending jobs.
type TaskPanelModel struct {
	jobs   []PanelJob
	width  int
	cursor int
	focus  bool
}

// NewTaskPanelModel creates an empty pinned task panel.
func NewTaskPanelModel() TaskPanelModel {
	return TaskPanelModel{}
}

// SetSize updates panel width.
func (m *TaskPanelModel) SetSize(w int) { m.width = w }

// SetFocus marks whether keyboard navigation is active.
func (m *TaskPanelModel) SetFocus(on bool) { m.focus = on }

// Focused reports whether the panel owns navigation keys.
func (m TaskPanelModel) Focused() bool { return m.focus }

// SetJobs replaces the job list (running/pending only).
func (m *TaskPanelModel) SetJobs(jobs []PanelJob) {
	m.jobs = jobs
	m.cursor = kit.ClampPinnedCursor(m.cursor, len(m.jobs))
}

// Cursor returns the selected index.
func (m TaskPanelModel) Cursor() int { return m.cursor }

// SelectedJob returns the job under the cursor, if any.
func (m TaskPanelModel) SelectedJob() (PanelJob, bool) {
	if m.cursor < 0 || m.cursor >= len(m.jobs) {
		return PanelJob{}, false
	}
	return m.jobs[m.cursor], true
}

// Jobs returns a snapshot of panel jobs.
func (m TaskPanelModel) Jobs() []PanelJob {
	if len(m.jobs) == 0 {
		return nil
	}
	out := make([]PanelJob, len(m.jobs))
	copy(out, m.jobs)
	return out
}

// Height returns rows occupied when visible (title + up to 3 jobs + hints).
// Empty panels report 0 — the App auto-hides the strip when idle.
func (m TaskPanelModel) Height() int {
	return kit.PinnedStripHeight(len(m.jobs), false)
}

// Update handles navigation inside the focused pinned panel.
func (m TaskPanelModel) Update(msg tea.Msg) (TaskPanelModel, tea.Cmd) {
	kp, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return m, nil
	}
	key := kp.String()
	if delta, ok := kit.PinnedNavDelta(key); ok {
		m.cursor = kit.MovePinnedCursor(m.cursor, len(m.jobs), delta)
		return m, nil
	}
	switch key {
	case "enter":
		if j, ok := m.SelectedJob(); ok {
			id := j.ID
			return m, func() tea.Msg { return TaskOpenSessionMsg{ID: id} }
		}
		return m, func() tea.Msg { return TaskPanelOpenOverlayMsg{} }
	case "esc", "q":
		return m, func() tea.Msg { return ChromeFocusDismissMsg{} }
	}
	return m, nil
}
func (m TaskPanelModel) hint() string {
	if m.focus {
		return "↑↓ navigate  enter session  /tasks all  esc composer"
	}
	return "tab focus  /tasks all  ctrl+x b toggle"
}

// View renders the compact panel via shared pinned-strip chrome.
func (m TaskPanelModel) View(th theme.Theme) string {
	const title = "Running tasks"
	var body []string
	if len(m.jobs) == 0 {
		body = []string{kit.PinnedStripMuted(th, "No active sub-agents · /tasks for history")}
	} else {
		start, end := kit.PinnedStripWindow(m.cursor, len(m.jobs))
		body = make([]string, 0, end-start)
		for i := start; i < end; i++ {
			j := m.jobs[i]
			sel := i == m.cursor
			statusStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(panelJobStatusColor(th, j.Status)))
			meta := taskPanelMeta(j)
			line := fmt.Sprintf("%s%s %s  %s",
				kit.PinnedCursorPrefix(sel, m.focus, true),
				kit.PinnedRowStyle(th, sel, m.focus, true).Render(padRight(j.Agent, 12)),
				statusStyle.Render(padRight(j.Status, 10)),
				kit.PinnedStripMuted(th, kit.CompactPickerLine(meta, 48)),
			)
			body = append(body, line)
		}
	}
	return kit.RenderPinnedStrip(th, title, m.hint(), m.width, body, m.focus)
}
func taskPanelMeta(j PanelJob) string {
	var parts []string
	switch {
	case j.LastStep != "":
		parts = append(parts, "step: "+j.LastStep)
	case j.ProgressPhase != "":
		step := j.ProgressPhase
		if j.ProgressDetail != "" {
			step += " · " + j.ProgressDetail
		}
		parts = append(parts, step)
	case j.Description != "":
		parts = append(parts, j.Description)
	}
	used := j.InputTokens + j.OutputTokens
	if used > 0 {
		parts = append(parts, fmt.Sprintf("tok %s", formatPanelTokens(used)))
	}
	if len(parts) == 0 {
		return ""
	}
	return strings.Join(parts, " · ")
}
func panelJobStatusColor(th theme.Theme, status string) string {
	switch status {
	case "done":
		return th.Success
	case "running":
		return th.Warning
	case "failed":
		return th.Error
	case "cancelled":
		return th.Muted
	default:
		return th.Muted
	}
}
func formatPanelTokens(n int) string {
	if n >= 1_000_000 {
		return fmt.Sprintf("%.1fM", float64(n)/1_000_000)
	}
	if n >= 1000 {
		return fmt.Sprintf("%.0fk", float64(n)/1000)
	}
	return strconv.Itoa(n)
}
func padRight(s string, n int) string {
	if n <= 0 {
		return ""
	}
	if len(s) >= n {
		return s[:n]
	}
	return s + strings.Repeat(" ", n-len(s))
}
