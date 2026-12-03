package proj

import (
	"github.com/daniilperestoronin/ulmi/internal/session"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/list"
)

// SessionItemFrom maps engine data to a widget DTO.
func SessionItemFrom(s *session.Session) list.SessionItem {
	if s == nil {
		return list.SessionItem{}
	}
	return list.SessionItem{
		ID:           s.ID,
		Title:        s.Title,
		Model:        s.Model,
		Agent:        s.Agent,
		UpdatedAt:    s.UpdatedAt,
		MessageCount: s.MessageCount(),
	}
}

// SessionItemsFrom maps engine data to a widget DTO.
func SessionItemsFrom(sessions []*session.Session) []list.SessionItem {
	if len(sessions) == 0 {
		return nil
	}
	out := make([]list.SessionItem, 0, len(sessions))
	for _, s := range sessions {
		if s == nil {
			continue
		}
		out = append(out, SessionItemFrom(s))
	}
	if len(out) == 0 {
		return nil
	}
	return out
}
