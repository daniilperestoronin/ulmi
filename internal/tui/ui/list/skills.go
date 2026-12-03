package list

import (
	"io"
	"strings"

	"charm.land/bubbles/v2/list"
	tea "charm.land/bubbletea/v2"

	"github.com/daniilperestoronin/ulmi/internal/skill"
	"github.com/daniilperestoronin/ulmi/internal/theme"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/kit"
)

// SkillSelectedMsg is emitted when the user invokes a skill with Enter.
type SkillSelectedMsg struct{ SkillName string }

// SkillToggleMsg is emitted when the user toggles a skill with Space.
type SkillToggleMsg struct{ SkillName string }

// SkillPickerClosedMsg is emitted when the user cancels the skills picker.
type SkillPickerClosedMsg struct{}

type skillItem struct {
	skill  skill.Skill
	active bool
}

// FilterValue implements list.Item.
func (s skillItem) FilterValue() string {
	return s.skill.Name + " " + s.skill.Description + " " + strings.Join(s.skill.Globs, " ")
}

// Title implements list.Item.
func (s skillItem) Title() string {
	prefix := "  "
	if s.active {
		prefix = "✓ "
	}
	return prefix + s.skill.Name
}
func (s skillItem) summaryLine(innerW int) string {
	desc := s.skill.Description
	if desc == "" {
		desc = "No description"
	}

	var tags []string
	if len(s.skill.Globs) > 0 {
		tags = append(tags, "scoped")
	} else {
		tags = append(tags, "manual")
	}
	if s.active {
		tags = append(tags, "active")
	}
	suffix := "  ·  " + strings.Join(tags, " · ")

	budget := kit.PickerDescWidth(innerW) - kit.ANSIStringWidth(suffix)
	if budget < 8 {
		budget = 8
	}
	return kit.CompactPickerLine(desc, budget) + suffix
}

type skillDelegate struct {
	innerW int
	th     theme.Theme
}

// Height implements list.ItemDelegate.
func (skillDelegate) Height() int { return 2 }

// Spacing implements list.ItemDelegate.
func (skillDelegate) Spacing() int { return 1 }

// Update implements list.ItemDelegate.
func (skillDelegate) Update(_ tea.Msg, _ *list.Model) tea.Cmd { return nil }

// Render implements list.ItemDelegate.
func (d skillDelegate) Render(w io.Writer, m list.Model, index int, item list.Item) {
	th := d.th
	si, ok := item.(skillItem)
	if !ok {
		return
	}
	kit.WritePickerRow(th, w, si.Title(), si.summaryLine(d.innerW), index == m.Index(), d.innerW)
}

// SkillsModel is a full-screen overlay for browsing and invoking skills.
type SkillsModel struct {
	list     list.Model
	delegate *skillDelegate
	width    int
	height   int
}

// NewSkillsModel creates the skills picker populated with all loaded skills.
// active lists skills currently injected into the system prompt.
func NewSkillsModel(all []skill.Skill, active []skill.Skill) SkillsModel {
	activeSet := make(map[string]bool, len(active))
	for _, s := range active {
		activeSet[s.Name] = true
	}

	items := make([]list.Item, len(all))
	for i, s := range all {
		items[i] = skillItem{skill: s, active: activeSet[s.Name]}
	}

	frame := kit.ComputePickerFrame(80, 24)
	delegate := &skillDelegate{innerW: frame.InnerW}
	return SkillsModel{
		list:     kit.NewPickerList(items, delegate, "Skills"),
		delegate: delegate,
	}
}

// SetSize updates the picker dimensions.
func (m *SkillsModel) SetSize(w, h int) {
	m.width = w
	m.height = h
	frame := kit.ComputePickerFrame(w, h)
	m.delegate.innerW = frame.InnerW
	kit.ApplyPickerListSize(&m.list, w, h)
}

// Init satisfies tea.Model.
func (m SkillsModel) Init() tea.Cmd { return nil }

// Update handles key presses and list navigation.
func (m SkillsModel) Update(msg tea.Msg) (SkillsModel, tea.Cmd) {
	if key, ok := msg.(tea.KeyPressMsg); ok {
		switch key.String() {
		case "enter":
			if sel := m.list.SelectedItem(); sel != nil {
				si, ok := sel.(skillItem)
				if !ok {
					break
				}
				return m, func() tea.Msg { return SkillSelectedMsg{SkillName: si.skill.Name} }
			}
		case "space":
			if sel := m.list.SelectedItem(); sel != nil {
				si, ok := sel.(skillItem)
				if !ok {
					break
				}
				return m, func() tea.Msg { return SkillToggleMsg{SkillName: si.skill.Name} }
			}
		case "esc", "ctrl+c":
			return m, func() tea.Msg { return SkillPickerClosedMsg{} }
		case "q":
			if m.list.FilterState() != list.Filtering {
				return m, func() tea.Msg { return SkillPickerClosedMsg{} }
			}
		}
	}

	var cmd tea.Cmd
	m.list, cmd = m.list.Update(msg)
	return m, cmd
}

// View renders the picker as a bordered overlay.
func (m SkillsModel) View(th theme.Theme) string {
	m.delegate.th = th
	kit.ApplyPickerListChrome(&m.list, th)
	if len(m.list.Items()) == 0 {
		return kit.PickerEmptyPanel(th,
			"Skills",
			"No skills found.\n\nAdd skills to ~/.config/ulmi/skills/ or .ulmi/skills/\nInvoke with $skill-name or /skills",
			"q close",
			m.width, m.height,
		)
	}
	return kit.RenderPickerOverlay(th, m.list.View(), m.width, m.height)
}
