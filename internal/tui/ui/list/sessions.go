package list

import (
	"fmt"
	"io"
	"time"

	"charm.land/bubbles/v2/list"
	tea "charm.land/bubbletea/v2"

	"github.com/daniilperestoronin/ulmi/internal/theme"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/kit"
)

// SessionSelectedMsg is emitted when the user picks a session to resume.
type SessionSelectedMsg struct{ SessionID string }

// SessionPickerClosedMsg is emitted when the sessions picker is dismissed.
type SessionPickerClosedMsg struct{}

// sessionItem adapts SessionItem to the bubbles list.Item interface.
type sessionItem struct {
	s SessionItem
}

// FilterValue implements list.Item.
func (i sessionItem) FilterValue() string { return i.s.Title }

// Title implements list.Item.
func (i sessionItem) Title() string { return i.s.Title }

// Description implements list.Item.
func (i sessionItem) Description() string {
	age := sessionAge(i.s.UpdatedAt)
	parts := fmt.Sprintf("%-16s  %s  ·  %d msgs", age, i.s.Model, i.s.MessageCount)
	if i.s.Agent != "" {
		parts += "  ·  " + i.s.Agent
	}
	return parts
}

type sessionDelegate struct {
	innerW int
	th     theme.Theme
}

// Height implements list.ItemDelegate.
func (sessionDelegate) Height() int { return 2 }

// Spacing implements list.ItemDelegate.
func (sessionDelegate) Spacing() int { return 1 }

// Update implements list.ItemDelegate.
func (sessionDelegate) Update(_ tea.Msg, _ *list.Model) tea.Cmd { return nil }

// Render implements list.ItemDelegate.
func (d sessionDelegate) Render(w io.Writer, m list.Model, index int, item list.Item) {
	th := d.th
	si, ok := item.(sessionItem)
	if !ok {
		return
	}
	kit.WritePickerRow(th, w, si.Title(), si.Description(), index == m.Index(), d.innerW)
}

// SessionsModel is a full-screen overlay that lets the user browse and resume
// past sessions.
type SessionsModel struct {
	list     list.Model
	delegate *sessionDelegate
	width    int
	height   int
}

// NewSessionsModel creates the sessions picker populated with the given
// sessions (ordered by recency — most recent first).
func NewSessionsModel(sessions []SessionItem) SessionsModel {
	items := make([]list.Item, len(sessions))
	for i, s := range sessions {
		items[i] = sessionItem{s: s}
	}

	frame := kit.ComputePickerFrame(80, 24)
	delegate := &sessionDelegate{innerW: frame.InnerW}
	return SessionsModel{
		list:     kit.NewPickerList(items, delegate, "Sessions"),
		delegate: delegate,
	}
}

// SetSize updates the picker dimensions.
func (m *SessionsModel) SetSize(w, h int) {
	m.width = w
	m.height = h
	frame := kit.ComputePickerFrame(w, h)
	m.delegate.innerW = frame.InnerW
	kit.ApplyPickerListSize(&m.list, w, h)
}

// Init satisfies tea.Model.
func (m SessionsModel) Init() tea.Cmd { return nil }

// Update handles navigation and selection.
func (m SessionsModel) Update(msg tea.Msg) (SessionsModel, tea.Cmd) {
	if kp, ok := msg.(tea.KeyPressMsg); ok {
		switch kp.String() {
		case "enter":
			if sel := m.list.SelectedItem(); sel != nil {
				si, ok := sel.(sessionItem)
				if !ok {
					break
				}
				return m, func() tea.Msg { return SessionSelectedMsg{SessionID: si.s.ID} }
			}
		case "esc", "ctrl+c":
			return m, func() tea.Msg { return SessionPickerClosedMsg{} }
		case "q":
			if m.list.FilterState() != list.Filtering {
				return m, func() tea.Msg { return SessionPickerClosedMsg{} }
			}
		}
	}
	var cmd tea.Cmd
	m.list, cmd = m.list.Update(msg)
	return m, cmd
}

// View renders the sessions picker as a bordered overlay.
func (m SessionsModel) View(th theme.Theme) string {
	m.delegate.th = th
	kit.ApplyPickerListChrome(&m.list, th)
	if len(m.list.Items()) == 0 {
		return kit.PickerEmptyPanel(th, "Sessions", "No sessions.", "q close", m.width, m.height)
	}
	return kit.RenderPickerOverlay(th, m.list.View(), m.width, m.height)
}

// sessionAge returns a human-friendly relative age label.
func sessionAge(t time.Time) string {
	d := time.Since(t)
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return fmt.Sprintf("%dm ago", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh ago", int(d.Hours()))
	case d < 7*24*time.Hour:
		return fmt.Sprintf("%dd ago", int(d.Hours()/24))
	default:
		return t.Format("Jan 2, 2006")
	}
}
