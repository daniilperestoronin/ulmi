package sess

import (
	"github.com/daniilperestoronin/ulmi/internal/llm"
	"github.com/daniilperestoronin/ulmi/internal/session"
)

// SavedMsg confirms a background auto-save.
type SavedMsg struct {
	Err error
}

// CompactDoneMsg is emitted when /compact finishes summarising the history.
type CompactDoneMsg struct {
	History []llm.Message
	Summary string
	Err     error
}

// LoadedMsg is emitted after a session is loaded from the store.
type LoadedMsg struct {
	Session *session.Session
	Err     error
}

// ListMsg carries the session index for the picker.
type ListMsg struct {
	Sessions []*session.Session
}

// ExportDoneMsg is emitted when /export writes the file.
type ExportDoneMsg struct {
	Path string
	Err  error
}
