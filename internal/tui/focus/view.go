package focus

import (
	"charm.land/lipgloss/v2"

	"github.com/daniilperestoronin/ulmi/internal/theme"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/status"
)

// LayoutFlags is job-derived session chrome LayoutView needs besides the frame.
type LayoutFlags struct {
	Hints          status.HintsState
	Running        bool
	Resumable      bool
	ComposerActive bool
}

// LayoutView paints the full-screen Session frame. statusView is already
// rendered; running/resumable/composerActive come from the resolved job.
func (f *State) LayoutView(th theme.Theme, width int, statusView string, flags LayoutFlags) string {
	if f == nil {
		return statusView
	}
	hints := flags.Hints
	hints.SessionFocus = true
	hints.SessionRunning = flags.Running
	hints.SessionResumable = flags.Resumable
	hints.ChatAtBottom = f.Chat.AtBottom()
	hints.ShowTaskPanel = false
	hints.QueuedMessages = 0
	parts := []string{statusView, f.Chat.View(th)}
	switch {
	case f.Interrupt != InterruptNone:
		parts = append(parts, InterruptView(th, width, f.Interrupt, f.Reason))
	case flags.ComposerActive:
		parts = append(parts, f.Input.View(th))
	}
	parts = append(parts, status.HintsView(hints, th))
	return lipgloss.JoinVertical(lipgloss.Top, parts...)
}

// InterruptView paints the Steer / Cancel / Abort box.
func InterruptView(th theme.Theme, width int, interrupt Interrupt, reason string) string {
	box := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color(th.Warning)).
		Padding(0, 1).
		Width(width)
	switch interrupt {
	case InterruptMenu:
		return box.Render("[s] Steer   [c] Cancel (graceful)   [a] Abort (hard)   esc: back to main")
	case InterruptReasonSteer:
		return box.Render("Steer reason: " + reason + "█")
	case InterruptReasonCancel:
		return box.Render("Cancel reason: " + reason + "█")
	case InterruptReasonAbort:
		return box.Render("Abort confirm — Enter to kill, esc back")
	default:
		return ""
	}
}
