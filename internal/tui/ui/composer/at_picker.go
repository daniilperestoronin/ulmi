// Package composer is the prompt editor, slash/@/$ pickers, and history search.
package composer

import (
	"strings"

	"github.com/daniilperestoronin/ulmi/internal/mention/index"
	"github.com/daniilperestoronin/ulmi/internal/theme"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/kit"
)

// AtPickerModel is the inline autocomplete dropdown shown when the user types
// "@" in the input box.
type AtPickerModel struct {
	picker  kit.InlinePicker
	matches []index.Entry
}

// NewAtPickerModel creates an empty picker.
func NewAtPickerModel() AtPickerModel {
	return AtPickerModel{picker: kit.NewInlinePicker()}
}

// SetSize updates the available width.
func (m *AtPickerModel) SetSize(w int) { m.picker.SetSize(w) }

// SetMatches updates the filtered entry list and resets the cursor.
func (m *AtPickerModel) SetMatches(matches []index.Entry) {
	m.matches = matches
	items := make([]kit.InlinePickerItem, len(matches))
	for i, e := range matches {
		items[i] = kit.InlinePickerItem{Label: atPickerLabel(e)}
	}
	m.picker.SetItems(items)
}

// IsEmpty reports whether there are no entries to display.
func (m AtPickerModel) IsEmpty() bool { return m.picker.IsEmpty() }

// MoveUp moves the selection one row up (wraps around).
func (m *AtPickerModel) MoveUp() { m.picker.MoveUp() }

// MoveDown moves the selection one row down (wraps around).
func (m *AtPickerModel) MoveDown() { m.picker.MoveDown() }

// Selected returns the currently highlighted entry and true.
func (m AtPickerModel) Selected() (index.Entry, bool) {
	if m.picker.IsEmpty() {
		return index.Entry{}, false
	}
	return m.matches[m.picker.Cursor()], true
}

// Height returns the number of terminal rows occupied by the picker.
func (m AtPickerModel) Height() int { return m.picker.Height() }

// View renders the picker as a bordered list of file/directory entries.
func (m AtPickerModel) View(th theme.Theme) string { _ = th; return m.picker.View(th) }

func atPickerLabel(e index.Entry) string {
	return "  " + fileIcon(e) + " " + e.Path
}

// fileIcon returns a short display icon for an entry based on its type/extension.
func fileIcon(e index.Entry) string {
	if e.IsDir {
		return "📁"
	}
	path := e.Path
	dot := strings.LastIndex(path, ".")
	if dot < 0 {
		return "📄"
	}
	switch strings.ToLower(path[dot:]) {
	case ".go":
		return "Go"
	case ".md", ".markdown":
		return "MD"
	case ".yaml", ".yml":
		return "YM"
	case ".toml":
		return "TM"
	case ".json":
		return "JS"
	case ".sh", ".bash", ".zsh":
		return "SH"
	case ".ts", ".tsx":
		return "TS"
	case ".js", ".jsx":
		return "JS"
	case ".py":
		return "PY"
	case ".rs":
		return "RS"
	default:
		return "  "
	}
}
