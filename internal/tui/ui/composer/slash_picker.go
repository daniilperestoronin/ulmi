package composer

import (
	"github.com/daniilperestoronin/ulmi/internal/slash"
	"github.com/daniilperestoronin/ulmi/internal/theme"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/kit"
)

// SlashPickerModel is the inline autocomplete dropdown shown when the user
// types a "/" in the input box.
type SlashPickerModel struct {
	picker  kit.InlinePicker
	matches []slash.Command
}

// NewSlashPickerModel creates an empty picker.
func NewSlashPickerModel() SlashPickerModel {
	return SlashPickerModel{picker: kit.NewInlinePicker()}
}

// SetSize updates the available width.
func (m *SlashPickerModel) SetSize(w int) { m.picker.SetSize(w) }

// SetMatches updates the filtered command list and resets the cursor.
func (m *SlashPickerModel) SetMatches(matches []slash.Command) {
	m.matches = matches
	items := make([]kit.InlinePickerItem, len(matches))
	for i, cmd := range matches {
		label := "/" + cmd.Name
		if cmd.Custom {
			label += " [custom]"
		}
		desc := cmd.Description
		if cmd.Custom && cmd.ArgumentHint != "" {
			desc += " " + cmd.ArgumentHint
		}
		items[i] = kit.InlinePickerItem{
			Label:       label,
			Description: desc,
		}
	}
	m.picker.SetItems(items)
}

// IsEmpty reports whether there are no commands to display.
func (m SlashPickerModel) IsEmpty() bool { return m.picker.IsEmpty() }

// MoveUp moves the selection one row up (wraps around).
func (m *SlashPickerModel) MoveUp() { m.picker.MoveUp() }

// MoveDown moves the selection one row down (wraps around).
func (m *SlashPickerModel) MoveDown() { m.picker.MoveDown() }

// Selected returns the currently highlighted command and true.
func (m SlashPickerModel) Selected() (slash.Command, bool) {
	if m.picker.IsEmpty() {
		return slash.Command{}, false
	}
	return m.matches[m.picker.Cursor()], true
}

// Height returns the number of terminal rows occupied by the picker.
func (m SlashPickerModel) Height() int { return m.picker.Height() }

// View renders the picker as a bordered list of commands.
func (m SlashPickerModel) View(th theme.Theme) string { _ = th; return m.picker.View(th) }
