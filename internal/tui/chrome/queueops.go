package chrome

import (
	"github.com/daniilperestoronin/ulmi/internal/tui/turn"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/composer"
)

// PopEditLast starts editing the last queued prompt in the composer.
func PopEditLast(q *turn.Queue, input *composer.InputModel) bool {
	if q == nil || input == nil {
		return false
	}
	text, ok := q.BeginEditLast()
	if !ok {
		return false
	}
	input.SetValue(text)
	return true
}

// BeginEditAt starts editing a queued prompt at index, or an orphan row.
func BeginEditAt(q *turn.Queue, input *composer.InputModel, index int, fallback string) bool {
	if q == nil || input == nil {
		return false
	}
	text, ok := q.BeginEditAt(index)
	if !ok {
		text = fallback
		if !q.BeginEditOrphan(text) {
			return false
		}
	}
	input.SetValue(text)
	return true
}

// DeleteAt removes a queued prompt and clears the composer when that slot was editing.
func DeleteAt(q *turn.Queue, input *composer.InputModel, index int) (ok, emptied bool) {
	if q == nil {
		return false, false
	}
	editIdx, editing := q.EditSlot()
	if _, ok := q.RemoveAt(index); !ok {
		return false, false
	}
	if input != nil && editing && index == editIdx {
		input.SetValue("")
	}
	return true, q.Len() == 0
}

// CancelEdit drops an in-progress queue edit and clears the composer.
func CancelEdit(q *turn.Queue, input *composer.InputModel) bool {
	if q == nil || !q.IsEditing() {
		return false
	}
	q.CancelEdit()
	if input != nil {
		input.SetValue("")
	}
	return true
}
