package ops

import (
	"fmt"
	"strconv"
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/daniilperestoronin/ulmi/internal/theme"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/kit"
)

// View renders the tasks overlay.
func (m TasksModel) View(th theme.Theme) string {
	switch m.mode {
	case tasksModeAttach:
		return m.viewAttach(th)
	case tasksModePeek:
		return m.viewPeek(th)
	case tasksModeDetail:
		return m.viewDetail(th)
	default:
		return m.viewList(th)
	}
}
func (m TasksModel) viewList(th theme.Theme) string {
	title := "Sub-agent Tasks"
	emptyHint := "Use the task tool or /batch  ·  Space peek  Enter session  q close"
	if m.global {
		title = "Agents (all sessions)"
		emptyHint = "No persisted sub-agent jobs  ·  /attach <id>  q close"
	}
	if len(m.jobs) == 0 {
		return kit.PickerEmptyPanel(th,
			title,
			"No sub-agent jobs yet.",
			emptyHint,
			m.width, m.height,
		)
	}

	tree := BuildTaskTree(m.jobs)
	frame := kit.ComputePickerFrame(m.width, m.height)
	var b strings.Builder
	b.WriteString(kit.PickerPanelTitle(th, title))
	b.WriteString("\n\n")

	maxVisible := max(4, (frame.InnerH-6)/2)
	start, end := kit.VisibleWindow(m.cursor, len(tree), maxVisible)
	if start > 0 || end < len(tree) {
		fmt.Fprintf(&b, "%s\n\n", kit.PickerMutedStyle(th).Render(fmt.Sprintf("  %d–%d of %d", start+1, end, len(tree))))
	}

	for i := start; i < end; i++ {
		b.WriteString(m.renderTreeLine(th, tree[i], i == m.cursor, frame.InnerW))
		b.WriteByte('\n')
		j := tree[i].Job
		if j.Error != "" && (j.Status == TaskFailed || j.Status == TaskCancelled) {
			errStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(th.Error)).PaddingLeft(4)
			indent := len([]rune(TaskTreePrefix(tree[i].Level, tree[i].LastSibling)))
			if indent > 0 {
				errStyle = errStyle.PaddingLeft(4 + indent)
			}
			b.WriteString(errStyle.Render("└─ " + kit.CompactPickerLine(j.Error, kit.PickerDescWidth(frame.InnerW))))
			b.WriteByte('\n')
		}
	}

	b.WriteString("\n")
	b.WriteString(kit.PickerMutedStyle(th).Render("↑↓ navigate  Space peek  Enter session  R resume  i info  x stop  r refresh  q close"))

	return kit.RenderStyledPickerOverlay(b.String(), m.width, m.height, kit.PickerBorderStyle(th))
}
func (m TasksModel) renderTreeLine(th theme.Theme, e TaskTreeEntry, selected bool, innerW int) string {
	t := th
	j := e.Job

	statusStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(taskStatusColor(th, j.Status)))
	nameStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(t.Normal))
	descStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(t.Muted))
	elapsedStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(t.Muted))

	if selected {
		nameStyle = nameStyle.Bold(true).Foreground(lipgloss.Color(t.Primary))
	}

	cursor := "  "
	if selected {
		cursor = "▶ "
	}

	prefix := TaskTreePrefix(e.Level, e.LastSibling)
	agentLabel := j.Agent
	if e.Descendants > 0 {
		agentLabel = fmt.Sprintf("%s (+%d)", j.Agent, e.Descendants)
	}

	desc := kit.CompactPickerLine(j.Description, kit.PickerDescWidth(innerW)/2)
	if desc == "" {
		desc = kit.CompactPickerLine(j.Prompt, kit.PickerDescWidth(innerW)/2)
	}
	if m.global && j.ParentID != "" {
		desc = kit.CompactPickerLine(fmt.Sprintf("sess:%s · %s", taskShortID(j.ParentID), desc), kit.PickerDescWidth(innerW)/2)
	}
	switch {
	case j.Status == TaskRunning:
		desc = kit.CompactPickerLine(FormatTaskProgressLine(j), kit.PickerDescWidth(innerW)/2)
	case j.Depth > 0 || e.Level > 0:
		desc = kit.CompactPickerLine(fmt.Sprintf("depth-%d · %s", j.Depth, desc), kit.PickerDescWidth(innerW)/2)
	}
	elapsed := formatElapsed(j)

	// Name first (Claude/Codex/Cursor pattern), then colored status, then detail.
	return fmt.Sprintf("%s%s%s %s  %s  %s",
		cursor,
		prefix,
		nameStyle.Render(padRight(agentLabel, 16)),
		statusStyle.Render(padRight(string(j.Status), 10)),
		descStyle.Render(desc),
		elapsedStyle.Render(elapsed),
	)
}
func (m TasksModel) viewPeek(th theme.Theme) string {
	j := m.selectedJob()
	if j == nil {
		return kit.PickerEmptyPanel(th, "Sub-agent Tasks", "No task selected.", "q close", m.width, m.height)
	}

	frame := kit.ComputePickerFrame(m.width, m.height)
	crumb := TaskBreadcrumb(m.jobs, j.ID)
	title := fmt.Sprintf("Peek %s · %s", taskShortID(j.ID), crumb)
	var b strings.Builder
	b.WriteString(kit.PickerPanelTitle(th, title))
	b.WriteString("\n\n")
	b.WriteString(renderTaskTranscript(th, j.Transcript, frame.InnerW, taskPeekLines, 0))
	if j.Status == TaskRunning {
		b.WriteString("\n")
		b.WriteString(kit.PickerMutedStyle(th).Render("… " + FormatTaskProgressLine(*j)))
	}
	b.WriteString("\n\n")
	b.WriteString(kit.PickerMutedStyle(th).Render("Enter session  Esc back  x stop"))

	return kit.RenderStyledPickerOverlay(b.String(), m.width, m.height, kit.PickerBorderStyle(th))
}
func (m TasksModel) viewAttach(th theme.Theme) string {
	j := m.selectedJob()
	if j == nil {
		return kit.PickerEmptyPanel(th, "Sub-agent Tasks", "No task selected.", "q close", m.width, m.height)
	}

	frame := kit.ComputePickerFrame(m.width, m.height)
	composer := jobAttachComposer(j.Status)
	footerH := 3
	if composer != "" {
		footerH = taskAttachInputH + 3
	}
	bodyH := max(6, frame.InnerH-footerH)
	crumb := TaskBreadcrumb(m.jobs, j.ID)
	title := fmt.Sprintf("Attach %s · %s · %s", taskShortID(j.ID), crumb, j.Status)
	contentW := kit.PickerDescWidth(frame.InnerW)

	var b strings.Builder
	b.WriteString(kit.PickerPanelTitle(th, title))
	b.WriteString("\n\n")
	b.WriteString(renderAttachWindow(th, buildAttachDocument(th, *j, contentW), bodyH, m.attachScroll))

	if composer != "" {
		b.WriteString("\n")
		promptStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(th.Primary)).Bold(true)
		inputStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(th.Normal))
		line := "> " + kit.CompactPickerLine(m.steerDraft, contentW)
		b.WriteString(promptStyle.Render(composer+":") + " " + inputStyle.Render(line))
	}

	b.WriteString("\n\n")
	hints := "↑↓ scroll  Space peek  Esc back"
	switch composer {
	case "Steer":
		hints = "↑↓ scroll  Enter steer  Space peek  Esc back  x stop"
	case "Resume":
		hints = "↑↓ scroll  Enter resume in foreground  Space peek  Esc back"
	}
	b.WriteString(kit.PickerMutedStyle(th).Render(hints))

	return kit.RenderStyledPickerOverlay(b.String(), m.width, m.height, kit.PickerBorderStyle(th))
}

// jobAttachComposer returns the attach-mode input label, or "" when none.
func jobAttachComposer(st TaskStatus) string {
	switch st {
	case TaskRunning:
		return "Steer"
	case TaskDone, TaskFailed, TaskCancelled:
		return "Resume"
	default:
		return ""
	}
}
func (m TasksModel) maxAttachScroll() int {
	j := m.selectedJob()
	if j == nil {
		return 0
	}
	frame := kit.ComputePickerFrame(m.width, m.height)
	footerH := 3
	if jobAttachComposer(j.Status) != "" {
		footerH = taskAttachInputH + 3
	}
	bodyH := max(6, frame.InnerH-footerH)
	lines := buildAttachDocument(theme.CatppuccinMocha, *j, kit.PickerDescWidth(frame.InnerW))
	if len(lines) <= bodyH {
		return 0
	}
	return len(lines) - bodyH
}
func (m TasksModel) viewDetail(th theme.Theme) string {
	j := m.selectedJob()
	if j == nil {
		return kit.PickerEmptyPanel(th, "Sub-agent Tasks", "No task selected.", "q close", m.width, m.height)
	}

	t := th
	frame := kit.ComputePickerFrame(m.width, m.height)
	contentW := kit.PickerDescWidth(frame.InnerW)
	labelStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(t.Muted)).Width(14)
	valStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(t.Normal))

	var b strings.Builder
	b.WriteString(kit.PickerPanelTitle(th, "Task "+taskShortID(j.ID)))
	b.WriteString("\n\n")

	statusStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(taskStatusColor(th, j.Status)))
	b.WriteString(labelStyle.Render("Status:") + statusStyle.Render(string(j.Status)) + "\n")
	b.WriteString(labelStyle.Render("Path:") + valStyle.Render(TaskBreadcrumb(m.jobs, j.ID)) + "\n")
	b.WriteString(labelStyle.Render("Agent:") + valStyle.Render(j.Agent) + "\n")
	b.WriteString(labelStyle.Render("Depth:") + valStyle.Render(strconv.Itoa(j.Depth)) + "\n")
	if j.Model != "" {
		b.WriteString(labelStyle.Render("Model:") + valStyle.Render(j.Model) + "\n")
	}
	if j.Description != "" {
		b.WriteString(labelStyle.Render("Description:") + "\n")
		for _, line := range wrapPlainBlock(j.Description, contentW) {
			b.WriteString(valStyle.Render(line) + "\n")
		}
	}
	b.WriteString(labelStyle.Render("Background:") + valStyle.Render(strconv.FormatBool(j.Background)) + "\n")
	if elapsed := formatElapsed(*j); elapsed != "" {
		b.WriteString(labelStyle.Render("Elapsed:") + valStyle.Render(elapsed) + "\n")
	}
	if j.WorktreePath != "" {
		b.WriteString(labelStyle.Render("Worktree:") + "\n")
		for _, line := range wrapPlainBlock(j.WorktreePath, contentW) {
			b.WriteString(valStyle.Render(line) + "\n")
		}
	}

	sectionStyle := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(t.Normal))
	b.WriteString("\n")
	b.WriteString(sectionStyle.Render("─── Prompt ───"))
	b.WriteString("\n")
	for _, line := range wrapPlainBlock(j.Prompt, contentW) {
		b.WriteString(valStyle.Render(line) + "\n")
	}

	if j.Result != "" {
		b.WriteString("\n")
		b.WriteString(sectionStyle.Render("─── Result ───"))
		b.WriteString("\n")
		for _, line := range renderMarkdownBlock(th, j.Result, contentW) {
			b.WriteString(line + "\n")
		}
	}
	if j.Error != "" {
		b.WriteString("\n")
		errStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(t.Error))
		b.WriteString(sectionStyle.Render("─── Error ───"))
		b.WriteString("\n")
		for _, line := range wrapPlainBlock(j.Error, contentW) {
			b.WriteString(errStyle.Render(line) + "\n")
		}
	}

	b.WriteString("\n")
	b.WriteString(kit.PickerMutedStyle(th).Render("Enter session  Esc back  x stop running task  q close"))

	return kit.RenderStyledPickerOverlay(b.String(), m.width, m.height, kit.PickerBorderStyle(th))
}
