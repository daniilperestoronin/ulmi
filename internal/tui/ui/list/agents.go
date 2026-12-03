package list

import (
	"fmt"
	"io"
	"strings"

	"charm.land/bubbles/v2/list"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/daniilperestoronin/ulmi/internal/theme"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/kit"
)

// AgentSelectedMsg is emitted when the user picks an agent in the picker.
type AgentSelectedMsg struct{ AgentName string }

// AgentPickerClosedMsg is emitted when the user cancels the agents picker.
type AgentPickerClosedMsg struct{}

type agentItem struct {
	item   AgentItem
	active bool
}

// FilterValue implements list.Item.
func (a agentItem) FilterValue() string {
	return a.item.Name + " " + a.item.Mode + " " + a.item.Description
}

// Title implements list.Item.
func (a agentItem) Title() string {
	if a.active {
		return a.item.Name + "  (active)"
	}
	return a.item.Name
}

// Description implements list.Item.
func (a agentItem) Description() string {
	parts := []string{a.item.Mode}
	if len(a.item.AllowedTools) > 0 {
		parts = append(parts, "tools: "+strings.Join(a.item.AllowedTools, ", "))
	} else {
		parts = append(parts, "tools: all")
	}
	return strings.Join(parts, "  ·  ")
}
func agentNormalTitleStyle(th theme.Theme) lipgloss.Style {
	return lipgloss.NewStyle().
		Foreground(lipgloss.Color(th.Normal)).
		PaddingLeft(2)
}
func agentNormalDescStyle(th theme.Theme) lipgloss.Style {
	return lipgloss.NewStyle().
		Foreground(lipgloss.Color(th.Muted)).
		PaddingLeft(2)
}
func agentSelectedTitleStyle(th theme.Theme) lipgloss.Style {
	t := th
	return lipgloss.NewStyle().
		Foreground(lipgloss.Color(t.Success)).
		Bold(true).
		PaddingLeft(1).
		Border(lipgloss.NormalBorder(), false, false, false, true).
		BorderForeground(lipgloss.Color(t.Success))
}
func agentSelectedDescStyle(th theme.Theme) lipgloss.Style {
	return lipgloss.NewStyle().
		Foreground(lipgloss.Color(th.Warning)).
		PaddingLeft(2)
}
func agentPickerBorderStyle(th theme.Theme) lipgloss.Style {
	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color(th.Success)).
		Padding(1, 2)
}

type agentDelegate struct {
	innerW int
	th     theme.Theme
}

// Height implements list.ItemDelegate.
func (agentDelegate) Height() int { return 2 }

// Spacing implements list.ItemDelegate.
func (agentDelegate) Spacing() int { return 1 }

// Update implements list.ItemDelegate.
func (agentDelegate) Update(_ tea.Msg, _ *list.Model) tea.Cmd { return nil }

// Render implements list.ItemDelegate.
func (d *agentDelegate) Render(w io.Writer, m list.Model, index int, item list.Item) {
	th := d.th
	ai, ok := item.(agentItem)
	if !ok {
		return
	}
	title := ai.Title()
	desc := kit.CompactPickerLine(ai.Description(), kit.PickerDescWidth(d.innerW))
	if index == m.Index() {
		_, _ = fmt.Fprintf(w, "%s\n%s",
			agentSelectedTitleStyle(th).Render(title),
			agentSelectedDescStyle(th).Render(desc),
		)
	} else {
		_, _ = fmt.Fprintf(w, "%s\n%s",
			agentNormalTitleStyle(th).Render(title),
			agentNormalDescStyle(th).Render(desc),
		)
	}
}

// AgentsModel is a full-screen overlay that lets the user pick an agent.
type AgentsModel struct {
	list     list.Model
	delegate *agentDelegate
	width    int
	height   int
	selected int // pre-selected index; re-applied on SetSize
}

// NewAgentsModel creates the agents picker pre-populated with all built-in
// agents and any additional defs. current is the currently active agent or
// session-mode name (build|plan|ask) to pre-select and mark as active.
func NewAgentsModel(defs []AgentItem, current string) AgentsModel {
	items := make([]list.Item, len(defs))
	selected := 0
	found := false
	for i, d := range defs {
		active := d.Name == current
		items[i] = agentItem{item: d, active: active}
		if active {
			selected = i
			found = true
		}
	}
	if !found {
		selected = 0
	}

	frame := kit.ComputePickerFrame(80, 24)
	delegate := &agentDelegate{innerW: frame.InnerW}
	l := kit.NewPickerList(items, delegate, "Select a mode")
	l.Styles.Title = lipgloss.NewStyle().
		Foreground(lipgloss.Color(theme.CatppuccinMocha.Success)).
		Bold(true).
		PaddingLeft(2)

	l.Select(selected)

	return AgentsModel{list: l, delegate: delegate, selected: selected}
}

// SetSize updates the picker dimensions.
func (m *AgentsModel) SetSize(w, h int) {
	m.width = w
	m.height = h
	frame := kit.ComputePickerFrame(w, h)
	m.delegate.innerW = frame.InnerW
	kit.ApplyPickerListSize(&m.list, w, h)
	// Re-apply selection after pagination recalculates PerPage.
	if m.selected >= 0 && m.selected < len(m.list.Items()) {
		m.list.Select(m.selected)
	}
}

// Init satisfies tea.Model.
func (m AgentsModel) Init() tea.Cmd { return nil }

// Update handles key presses and list navigation.
func (m AgentsModel) Update(msg tea.Msg) (AgentsModel, tea.Cmd) {
	if key, ok := msg.(tea.KeyPressMsg); ok {
		switch key.String() {
		case "enter":
			if sel := m.list.SelectedItem(); sel != nil {
				ai, ok := sel.(agentItem)
				if !ok {
					break
				}
				return m, func() tea.Msg { return AgentSelectedMsg{AgentName: ai.item.Name} }
			}
		case "esc", "ctrl+c":
			return m, func() tea.Msg { return AgentPickerClosedMsg{} }
		case "q":
			if m.list.FilterState() != list.Filtering {
				return m, func() tea.Msg { return AgentPickerClosedMsg{} }
			}
		}
	}

	var cmd tea.Cmd
	m.list, cmd = m.list.Update(msg)
	return m, cmd
}

// View renders the picker as a bordered overlay.
func (m AgentsModel) View(th theme.Theme) string {
	m.delegate.th = th
	m.list.Styles.Title = lipgloss.NewStyle().
		Foreground(lipgloss.Color(th.Success)).
		Bold(true).
		PaddingLeft(2)
	return kit.RenderStyledPickerOverlay(m.list.View(), m.width, m.height, agentPickerBorderStyle(th))
}
