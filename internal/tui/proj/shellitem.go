package proj

import (
	"github.com/daniilperestoronin/ulmi/internal/shellsessions"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/ops"
)

// ShellItemFrom maps engine data to a widget DTO.
func ShellItemFrom(s shellsessions.Session) ops.ShellItem {
	return ops.ShellItem{
		ID:         s.ID,
		Command:    s.Command,
		Shell:      s.Shell,
		PID:        s.PID,
		Status:     string(s.Status),
		Source:     string(s.Source),
		StartedAt:  s.StartedAt,
		FinishedAt: s.FinishedAt,
		ExitCode:   s.ExitCode,
		Output:     s.Output,
		Error:      s.Error,
	}
}

// ShellItemsFrom maps engine data to a widget DTO.
func ShellItemsFrom(sessions []shellsessions.Session) []ops.ShellItem {
	if len(sessions) == 0 {
		return nil
	}
	out := make([]ops.ShellItem, len(sessions))
	for i, s := range sessions {
		out[i] = ShellItemFrom(s)
	}
	return out
}
