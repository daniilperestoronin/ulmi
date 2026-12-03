package list

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/daniilperestoronin/ulmi/internal/slash"
	"github.com/daniilperestoronin/ulmi/internal/theme"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/kit"
)

// HelpClosedMsg is emitted when the help overlay is dismissed.
type HelpClosedMsg struct{}

// HelpEntry describes a single keybinding row shown in the help overlay.
type HelpEntry struct {
	Keys        string
	Description string
}

// HelpModel renders the keybindings and slash-command help overlay.
// It reuses the shared picker frame chrome (same as /mcp) and pages
// content left/right — there is no selectable cursor.
type HelpModel struct {
	keybindings []HelpEntry
	commands    []slash.Command
	width       int
	height      int
	page        int
}

func helpKeyStyle(th theme.Theme) lipgloss.Style {
	return lipgloss.NewStyle().Foreground(lipgloss.Color(th.Primary)).Bold(true)
}
func helpDescStyle(th theme.Theme) lipgloss.Style {
	return lipgloss.NewStyle().Foreground(lipgloss.Color(th.Normal))
}
func helpSectionStyle(th theme.Theme) lipgloss.Style {
	return lipgloss.NewStyle().Foreground(lipgloss.Color(th.Warning)).Bold(true)
}
func helpAliasStyle(th theme.Theme) lipgloss.Style {
	return lipgloss.NewStyle().Foreground(lipgloss.Color(th.Muted))
}

// NewHelpModel creates a HelpModel pre-populated with the provided keybinding
// entries.  Call DefaultHelpEntries to obtain the standard set.
func NewHelpModel(keybindings []HelpEntry) HelpModel {
	return HelpModel{keybindings: keybindings}
}

// SetCommands replaces the slash-command list shown in the overlay.
// App supplies a.slashReg.All(); help does not call slash.All.
func (m *HelpModel) SetCommands(cmds []slash.Command) {
	m.commands = append([]slash.Command(nil), cmds...)
}

// Commands returns the slash-command list shown in the overlay.
func (m HelpModel) Commands() []slash.Command {
	return append([]slash.Command(nil), m.commands...)
}

// SetSize updates the overlay dimensions and clamps the current page.
func (m *HelpModel) SetSize(w, h int) {
	m.width = w
	m.height = h
	m.clampPage()
}

// Init satisfies tea.Model.
func (m HelpModel) Init() tea.Cmd { return nil }

// Update handles keyboard events. Esc/q dismiss; ←/→ page through content.
func (m HelpModel) Update(msg tea.Msg) (HelpModel, tea.Cmd) {
	kp, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return m, nil
	}
	switch kp.String() {
	case "esc", "q", "ctrl+c":
		return m, func() tea.Msg { return HelpClosedMsg{} }
	case "left", "h", "pgup":
		if m.page > 0 {
			m.page--
		}
	case "right", "l", "pgdown", " ":
		if m.page < m.pageCount()-1 {
			m.page++
		}
	case "home":
		m.page = 0
	case "end":
		m.page = m.pageCount() - 1
		m.clampPage()
	}
	return m, nil
}

// View renders the help overlay using the shared picker frame.
func (m HelpModel) View(th theme.Theme) string {
	t := th
	frame := kit.ComputePickerFrame(m.width, m.height)
	lines := m.contentLines(th)
	pageSize := helpPageSize(frame.InnerH)
	pages := helpPageCount(len(lines), pageSize)
	page := m.page
	if page < 0 {
		page = 0
	}
	if page >= pages {
		page = pages - 1
	}

	start := page * pageSize
	end := start + pageSize
	if end > len(lines) {
		end = len(lines)
	}

	var b strings.Builder
	b.WriteString(kit.PickerPanelTitle(th, "Help"))
	b.WriteString("\n\n")

	muted := lipgloss.NewStyle().Foreground(lipgloss.Color(t.Muted))
	if pages > 1 {
		fmt.Fprintf(&b, "%s\n\n", muted.Render(fmt.Sprintf("  page %d of %d", page+1, pages)))
	}

	for _, line := range lines[start:end] {
		b.WriteString(line)
		b.WriteByte('\n')
	}

	b.WriteString("\n")
	hints := "esc / q close"
	if pages > 1 {
		hints = "←→ page  " + hints
	}
	b.WriteString(muted.Render(hints))

	return kit.RenderStyledPickerOverlay(b.String(), m.width, m.height, kit.PickerBorderStyle(th))
}
func helpPageSize(innerH int) int {
	// title + blank + optional page line + blank + blank + hints ≈ 6 chrome lines.
	return max(4, innerH-6)
}
func helpPageCount(total, pageSize int) int {
	if total <= 0 || pageSize <= 0 {
		return 1
	}
	return (total + pageSize - 1) / pageSize
}
func (m HelpModel) pageSize() int {
	frame := kit.ComputePickerFrame(m.width, m.height)
	return helpPageSize(frame.InnerH)
}
func (m HelpModel) pageCount() int {
	return helpPageCount(len(m.contentLines(theme.CatppuccinMocha)), m.pageSize())
}
func (m *HelpModel) clampPage() {
	maxPage := m.pageCount() - 1
	if maxPage < 0 {
		maxPage = 0
	}
	if m.page < 0 {
		m.page = 0
	}
	if m.page > maxPage {
		m.page = maxPage
	}
}
func (m HelpModel) contentLines(th theme.Theme) []string {
	ks := helpKeyStyle(th)
	ds := helpDescStyle(th)
	ss := helpSectionStyle(th)
	as := helpAliasStyle(th)

	var lines []string
	add := func(s string) { lines = append(lines, s) }

	add(ss.Render("  Keybindings"))
	add("")
	for _, e := range m.keybindings {
		add(ks.Render(fmt.Sprintf("  %-26s", e.Keys)) + ds.Render(e.Description))
	}
	add("")

	add(ss.Render("  Slash Commands"))
	add("")
	for _, cmd := range m.commands {
		aliasSuffix := ""
		if len(cmd.Aliases) > 0 {
			aliasList := make([]string, len(cmd.Aliases))
			for i, a := range cmd.Aliases {
				aliasList[i] = "/" + a
			}
			aliasSuffix = as.Render("  aliases: " + strings.Join(aliasList, ", "))
		}
		name := "/" + cmd.Name
		if cmd.Custom {
			name += " [custom]"
		}
		hintSuffix := ""
		if cmd.Custom && cmd.ArgumentHint != "" {
			hintSuffix = as.Render("  " + cmd.ArgumentHint)
		}
		add(ks.Render(fmt.Sprintf("  %-28s", name)) +
			ds.Render(cmd.Description) +
			aliasSuffix +
			hintSuffix)
	}
	return lines
}

// DefaultHelpEntries returns the standard keybinding entries for the help
// overlay.  leaderKey is the human-readable leader key label (e.g. "Ctrl+X").
func DefaultHelpEntries(leaderKey string) []HelpEntry {
	lk := leaderKey
	return []HelpEntry{
		{Keys: "enter", Description: "Send message"},
		{Keys: "! command", Description: "Run a shell command directly"},
		{Keys: "alt+enter / ctrl+j", Description: "Insert newline"},
		{Keys: lk + " h", Description: "Open this help"},
		{Keys: lk + " n", Description: "New session"},
		{Keys: lk + " m", Description: "Switch model"},
		{Keys: lk + " a", Description: "Switch agent"},
		{Keys: lk + " d", Description: "Session details"},
		{Keys: lk + " l", Description: "Sessions list (resume)"},
		{Keys: lk + " t", Description: "Theme picker"},
		{Keys: lk + " e", Description: "Open $EDITOR for long prompts  (use /editor for built-in)"},
		{Keys: lk + " u", Description: "Undo last file mutation"},
		{Keys: lk + " r", Description: "Redo last undone file mutation"},
		{Keys: lk + " f", Description: "Open diff viewer (/diff)"},
		{Keys: lk + " i", Description: "Config init"},
		{Keys: lk + " q", Description: "Quit"},
		{Keys: "ctrl+y", Description: "Copy last reply to clipboard"},
		{Keys: "ctrl+o", Description: "Open visible file card in external editor"},
		{Keys: lk + " v", Description: "Expand/collapse truncated tool output"},
		{Keys: "ctrl+r", Description: "Search prompt history"},
		{Keys: "shift+tab", Description: "Cycle mode: build → plan → ask"},
		{Keys: "ctrl+c", Description: "Interrupt generation / Quit"},
		{Keys: "ctrl+s", Description: "Toggle mouse / text-select mode"},
		{Keys: "enter", Description: "Send message (queues while agent is busy)"},
		{Keys: "tab", Description: "Cycle focus: message queue ↔ tasks ↔ composer"},
		{Keys: "↑ ↓", Description: "Empty composer + queue: edit last / focus queue; else recall prompts"},
		{Keys: "d", Description: "Delete queued message (empty composer / focused queue)"},
		{Keys: "esc", Description: "Cancel queue edit (restore slot) or return focus to composer"},
		{Keys: "pgup pgdn", Description: "Scroll chat history"},
	}
}
