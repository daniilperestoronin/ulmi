package composer

import (
	"github.com/daniilperestoronin/ulmi/internal/skill"
	"github.com/daniilperestoronin/ulmi/internal/theme"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/kit"
)

// DollarPickerModel is the inline autocomplete dropdown shown when the user
// types "$" in the input box.
type DollarPickerModel struct {
	picker  kit.InlinePicker
	matches []skill.Skill
}

// NewDollarPickerModel creates an empty dollar picker.
func NewDollarPickerModel() DollarPickerModel {
	return DollarPickerModel{picker: kit.NewInlinePicker()}
}

// SetSize updates the available width.
func (m *DollarPickerModel) SetSize(w int) { m.picker.SetSize(w) }

// SetMatches updates the filtered skill list and resets the cursor.
// An empty list still shows the picker chrome with a non-selectable placeholder.
func (m *DollarPickerModel) SetMatches(matches []skill.Skill) {
	m.matches = matches
	if len(matches) == 0 {
		m.picker.SetEmptyMessage("No active skills")
		m.picker.SetItems(nil)
		return
	}
	m.picker.SetEmptyMessage("")
	items := make([]kit.InlinePickerItem, len(matches))
	for i, s := range matches {
		desc := s.Description
		if desc == "" {
			desc = "No description"
		}
		items[i] = kit.InlinePickerItem{
			Label:       "$" + s.Name,
			Description: desc,
		}
	}
	m.picker.SetItems(items)
}

// Clear resets the picker fully (no empty-state placeholder). Use when hiding.
func (m *DollarPickerModel) Clear() {
	m.matches = nil
	m.picker.SetEmptyMessage("")
	m.picker.SetItems(nil)
}

// IsEmpty reports whether there are no entries to display.
func (m DollarPickerModel) IsEmpty() bool { return m.picker.IsEmpty() }

// MoveUp moves the selection one row up (wraps around).
func (m *DollarPickerModel) MoveUp() { m.picker.MoveUp() }

// MoveDown moves the selection one row down (wraps around).
func (m *DollarPickerModel) MoveDown() { m.picker.MoveDown() }

// Selected returns the currently highlighted skill and true.
func (m DollarPickerModel) Selected() (skill.Skill, bool) {
	if m.picker.IsEmpty() {
		return skill.Skill{}, false
	}
	return m.matches[m.picker.Cursor()], true
}

// Height returns the number of terminal rows occupied by the picker.
func (m DollarPickerModel) Height() int { return m.picker.Height() }

// View renders the picker as a bordered list of skills.
func (m DollarPickerModel) View(th theme.Theme) string { _ = th; return m.picker.View(th) }
