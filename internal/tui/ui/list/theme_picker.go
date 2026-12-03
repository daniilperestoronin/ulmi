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

// ThemeSelectedMsg is emitted when the user confirms a theme (Enter).
type ThemeSelectedMsg struct{ Name string }

// ThemePreviewMsg is emitted when the cursor moves to a theme for live preview.
type ThemePreviewMsg struct{ Name string }

// ThemePickerClosedMsg is emitted when the picker is dismissed without saving.
// OriginalName is the theme that was active before the picker was opened, so
// the caller can restore it.
type ThemePickerClosedMsg struct{ OriginalName string }

// themeItem wraps theme.Theme for the bubbles list.
type themeItem struct {
	th theme.Theme
}

// FilterValue implements list.Item.
func (i themeItem) FilterValue() string { return i.th.Name }

// Title implements list.Item.
func (i themeItem) Title() string { return i.th.Name }

// Description implements list.Item.
func (i themeItem) Description() string { return i.th.Description }

// colorSwatch renders a compact row of colored blocks to preview the palette.
func colorSwatch(t theme.Theme) string {
	colors := []string{t.Primary, t.Success, t.Warning, t.Error, t.Accent, t.Info}
	var sb strings.Builder
	for _, c := range colors {
		sb.WriteString(lipgloss.NewStyle().Foreground(lipgloss.Color(c)).Render("■ "))
	}
	return sb.String()
}

// themeDelegate controls how each row is rendered.
// savedTheme is the name persisted in config; the checkmark is shown only for
// this theme, not for themes that are merely being previewed.
type themeDelegate struct {
	savedTheme string
	innerW     int
	th         theme.Theme
}

// Height implements list.ItemDelegate.
func (themeDelegate) Height() int { return 2 }

// Spacing implements list.ItemDelegate.
func (themeDelegate) Spacing() int { return 1 }

// Update implements list.ItemDelegate.
func (themeDelegate) Update(_ tea.Msg, _ *list.Model) tea.Cmd { return nil }

// Render implements list.ItemDelegate.
func (d *themeDelegate) Render(w io.Writer, m list.Model, index int, item list.Item) {
	th := d.th
	ti, ok := item.(themeItem)
	if !ok {
		return
	}
	isActive := index == m.Index()

	name := ti.Title()
	if ti.th.Name == d.savedTheme {
		name = "✓ " + name
	} else {
		name = "  " + name
	}

	swatch := colorSwatch(ti.th)
	swatchW := kit.ANSIStringWidth(swatch) + 2
	desc := kit.CompactPickerLine(ti.th.Description, max(8, kit.PickerDescWidth(d.innerW)-swatchW))

	if isActive {
		_, _ = fmt.Fprintf(w, "%s\n%s  %s",
			kit.PickerSelectedTitle(th).Render(name),
			kit.PickerSelectedDesc(th).Render(desc),
			swatch)
	} else {
		_, _ = fmt.Fprintf(w, "%s\n%s  %s",
			kit.PickerNormalTitle(th).Render(name),
			kit.PickerNormalDesc(th).Render(desc),
			swatch)
	}
}

// ThemePickerModel is a full-screen overlay that lets the user choose a theme.
type ThemePickerModel struct {
	list          list.Model
	delegate      *themeDelegate
	width         int
	height        int
	originalTheme string // theme active when the picker was opened; restored on cancel
	lastIndex     int    // tracks previous cursor position to detect movement
}

// NewThemePickerModel creates the theme picker populated with all available
// themes (built-in + custom). current is the App palette name to check and
// restore on cancel; empty falls back to the process-global shim.
func NewThemePickerModel(themes []theme.Theme, current string) ThemePickerModel {
	if current == "" {
		current = theme.CatppuccinMocha.Name
	}
	items := make([]list.Item, len(themes))
	for i, t := range themes {
		items[i] = themeItem{th: t}
	}

	frame := kit.ComputePickerFrame(80, 24)
	delegate := &themeDelegate{savedTheme: current, innerW: frame.InnerW}
	l := kit.NewPickerList(items, delegate, "Themes")

	startIndex := 0
	for i, item := range items {
		if ti, ok := item.(themeItem); ok && ti.th.Name == current {
			l.Select(i)
			startIndex = i
			break
		}
	}

	return ThemePickerModel{
		list:          l,
		delegate:      delegate,
		originalTheme: current,
		lastIndex:     startIndex,
	}
}

// SetSize updates the picker dimensions.
func (m *ThemePickerModel) SetSize(w, h int) {
	m.width = w
	m.height = h
	frame := kit.ComputePickerFrame(w, h)
	m.delegate.innerW = frame.InnerW
	kit.ApplyPickerListSize(&m.list, w, h)
}

// Init satisfies tea.Model.
func (m ThemePickerModel) Init() tea.Cmd { return nil }

// Update handles navigation, live-preview, and selection.
func (m ThemePickerModel) Update(msg tea.Msg) (ThemePickerModel, tea.Cmd) {
	if kp, ok := msg.(tea.KeyPressMsg); ok {
		switch kp.String() {
		case "enter":
			if sel := m.list.SelectedItem(); sel != nil {
				ti, ok := sel.(themeItem)
				if !ok {
					break
				}
				return m, func() tea.Msg { return ThemeSelectedMsg{Name: ti.th.Name} }
			}
		case "esc", "q":
			orig := m.originalTheme
			return m, func() tea.Msg { return ThemePickerClosedMsg{OriginalName: orig} }
		}
	}

	var cmd tea.Cmd
	m.list, cmd = m.list.Update(msg)

	// Emit a preview message whenever the cursor moves to a different item.
	if newIdx := m.list.Index(); newIdx != m.lastIndex {
		m.lastIndex = newIdx
		if sel := m.list.SelectedItem(); sel != nil {
			ti, ok := sel.(themeItem)
			if ok {
				name := ti.th.Name
				prev := cmd
				cmd = tea.Batch(prev, func() tea.Msg { return ThemePreviewMsg{Name: name} })
			}
		}
	}

	return m, cmd
}

// View renders the picker as a bordered overlay.
func (m ThemePickerModel) View(th theme.Theme) string {
	m.delegate.th = th
	kit.ApplyPickerListChrome(&m.list, th)
	return kit.RenderPickerOverlay(th, m.list.View(), m.width, m.height)
}
