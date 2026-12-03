package list

import (
	"fmt"
	"io"
	"strconv"
	"strings"

	"charm.land/bubbles/v2/list"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/daniilperestoronin/ulmi/internal/llm"
	"github.com/daniilperestoronin/ulmi/internal/theme"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/kit"
)

// ModelSelectedMsg is emitted when the user picks a model in the picker.
type ModelSelectedMsg struct{ ModelID string }

// ModelPickerClosedMsg is emitted when the user cancels (Escape).
type ModelPickerClosedMsg struct{}

// ── list items ────────────────────────────────────────────────────────────────

// modelItem wraps llm.ModelInfo for individual models.
type modelItem struct {
	info llm.ModelInfo
}

// FilterValue implements list.Item.
func (m modelItem) FilterValue() string {
	return m.info.ID + " " + m.info.Name + " " + m.info.Provider
}

// Title implements list.Item.
func (m modelItem) Title() string { return m.info.ID }

// Description implements list.Item.
func (m modelItem) Description() string {
	parts := []string{m.info.Provider}
	if m.info.ContextWindow > 0 {
		parts = append(parts, fmt.Sprintf("ctx %s", fmtTokens(m.info.ContextWindow)))
	}
	if m.info.InputPrice > 0 || m.info.OutputPrice > 0 {
		parts = append(parts, fmt.Sprintf("$%.2f/$%.2f per 1M", m.info.InputPrice, m.info.OutputPrice))
	}
	return strings.Join(parts, "  ·  ")
}

// sectionItem is a non-selectable visual header that groups related models.
type sectionItem struct {
	title       string
	description string
}

// FilterValue implements list.Item.
func (s sectionItem) FilterValue() string { return s.title + " " + s.description }

// Title implements list.Item.
func (s sectionItem) Title() string { return s.title }

// Description implements list.Item.
func (s sectionItem) Description() string { return s.description }

// ── styles ────────────────────────────────────────────────────────────────────

func fmtTokens(n int) string {
	if n >= 1_000_000 {
		return fmt.Sprintf("%.0fM", float64(n)/1_000_000)
	}
	if n >= 1000 {
		return fmt.Sprintf("%.0fK", float64(n)/1000)
	}
	return strconv.Itoa(n)
}
func sectionTitle(th theme.Theme) lipgloss.Style {
	return lipgloss.NewStyle().Foreground(lipgloss.Color(th.Warning)).Bold(true).PaddingLeft(1)
}

func sectionDesc(th theme.Theme) lipgloss.Style {
	return lipgloss.NewStyle().Foreground(lipgloss.Color(th.Muted)).Italic(true).PaddingLeft(1)
}

// ── delegate ──────────────────────────────────────────────────────────────────

type modelDelegate struct {
	innerW int
	th     theme.Theme
}

// Height implements list.ItemDelegate.
func (modelDelegate) Height() int { return 2 }

// Spacing implements list.ItemDelegate.
func (modelDelegate) Spacing() int { return 1 }

// Update implements list.ItemDelegate.
func (modelDelegate) Update(_ tea.Msg, _ *list.Model) tea.Cmd { return nil }

// Render implements list.ItemDelegate.
func (d *modelDelegate) Render(w io.Writer, m list.Model, index int, item list.Item) {
	th := d.th
	isSelected := index == m.Index()
	switch v := item.(type) {
	case sectionItem:
		title := "── " + v.Title() + " ──"
		desc := kit.CompactPickerLine(v.Description(), kit.PickerDescWidth(d.innerW))
		_, _ = fmt.Fprintf(w, "%s\n%s", sectionTitle(th).Render(title), sectionDesc(th).Render(desc))
	case modelItem:
		kit.WritePickerRow(th, w, "  "+v.Title(), v.Description(), isSelected, d.innerW)
	}
}

// ── ModelsModel ───────────────────────────────────────────────────────────────

// ModelsModel is a full-screen overlay that lets the user pick a model or group.
type ModelsModel struct {
	list     list.Model
	delegate *modelDelegate
	width    int
	height   int
}

// NewModelsModel creates the model picker with models organised under section
// headers derived from model groups. Models not belonging to any group are
// listed under a "Models" section at the bottom.
func NewModelsModel(models []llm.ModelInfo, groups []llm.Group, current string) ModelsModel {
	modelByID := make(map[string]llm.ModelInfo, len(models))
	for _, m := range models {
		modelByID[m.ID] = m
	}

	items := make([]list.Item, 0, len(models)+len(groups))
	used := make(map[string]bool)

	// Section per group — header followed by its models.
	for _, g := range groups {
		items = append(items, sectionItem{
			title:       g.Name,
			description: g.Description,
		})
		for _, mid := range g.Models {
			if used[mid] {
				continue
			}
			if info, ok := modelByID[mid]; ok {
				items = append(items, modelItem{info: info})
				used[mid] = true
			}
		}
	}

	// Remaining models that don't belong to any group.
	var ungrouped []llm.ModelInfo
	for _, m := range models {
		if !used[m.ID] {
			ungrouped = append(ungrouped, m)
		}
	}
	if len(ungrouped) > 0 {
		title, desc := "Models", "From configuration"
		if len(groups) > 0 {
			title, desc = "Other", "Configured models outside groups"
		}
		items = append(items, sectionItem{
			title:       title,
			description: desc,
		})
		for _, m := range ungrouped {
			items = append(items, modelItem{info: m})
		}
	}

	frame := kit.ComputePickerFrame(80, 24)
	delegate := &modelDelegate{innerW: frame.InnerW}
	l := kit.NewPickerList(items, delegate, "Select a model")

	// Pre-select the current model if present.
	for i, item := range items {
		if v, ok := item.(modelItem); ok && v.info.ID == current {
			l.Select(i)
			break
		}
	}

	return ModelsModel{list: l, delegate: delegate}
}

// SetSize updates the picker dimensions.
func (m *ModelsModel) SetSize(w, h int) {
	m.width = w
	m.height = h
	frame := kit.ComputePickerFrame(w, h)
	m.delegate.innerW = frame.InnerW
	kit.ApplyPickerListSize(&m.list, w, h)
}

// Init satisfies tea.Model.
func (m ModelsModel) Init() tea.Cmd { return nil }

// Update handles keys and list messages.
func (m ModelsModel) Update(msg tea.Msg) (ModelsModel, tea.Cmd) {
	if key, ok := msg.(tea.KeyPressMsg); ok {
		switch key.String() {
		case "enter":
			if sel := m.list.SelectedItem(); sel != nil {
				if v, ok := sel.(modelItem); ok {
					id := v.info.ID
					return m, func() tea.Msg { return ModelSelectedMsg{ModelID: id} }
				}
			}
		case "esc", "ctrl+c":
			return m, func() tea.Msg { return ModelPickerClosedMsg{} }
		case "q":
			if m.list.FilterState() != list.Filtering {
				return m, func() tea.Msg { return ModelPickerClosedMsg{} }
			}
		}
	}

	var cmd tea.Cmd
	m.list, cmd = m.list.Update(msg)
	return m, cmd
}

// View renders the picker as a bordered overlay.
func (m ModelsModel) View(th theme.Theme) string {
	m.delegate.th = th
	kit.ApplyPickerListChrome(&m.list, th)
	return kit.RenderPickerOverlay(th, m.list.View(), m.width, m.height)
}
