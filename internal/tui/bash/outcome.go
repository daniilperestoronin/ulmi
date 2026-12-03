package bash

import "github.com/daniilperestoronin/ulmi/internal/theme"

// Outcome is PTY chrome. State never takes App or chat; App.applyBashOutcome
// writes the inline confirm string.
type Outcome struct {
	InlineConfirm string
	ClearInline   bool
}

// InlinePaint is chrome to show the current terminal view.
func (b *State) InlinePaint(th theme.Theme) Outcome {
	return Outcome{InlineConfirm: b.Paint(th)}
}

// ClearInlineConfirm is chrome to drop the PTY strip.
func ClearInlineConfirm() Outcome {
	return Outcome{ClearInline: true}
}
