package sess

import (
	"fmt"

	"github.com/daniilperestoronin/ulmi/internal/agent"
	"github.com/daniilperestoronin/ulmi/internal/llm"
	"github.com/daniilperestoronin/ulmi/internal/session"
)

// PersistEvent is chrome after a session list/load/save/compact/export message.
type PersistEvent struct {
	OpenPicker bool
	Sessions   []*session.Session
	Load       *session.Session
	LoadErr    string
	SaveErr    string
	ExportErr  string
	ExportOK   string
	Compact    bool
	CompactErr string
	History    []llm.Message
	Summary    string
	Failures   int
}

// ApplyPersistMsg classifies session-store results. Compact failure accounting
// is applied here so App only writes history and chat.
func ApplyPersistMsg(msg any, compactFailures int) (PersistEvent, bool) {
	switch msg := msg.(type) {
	case ListMsg:
		return PersistEvent{OpenPicker: true, Sessions: msg.Sessions}, true
	case LoadedMsg:
		if msg.Err != nil {
			return PersistEvent{LoadErr: fmt.Sprintf("⚠  Load session: %v", msg.Err)}, true
		}
		return PersistEvent{Load: msg.Session}, true
	case SavedMsg:
		if msg.Err != nil {
			return PersistEvent{SaveErr: fmt.Sprintf("⚠  Auto-save failed: %v", msg.Err)}, true
		}
		return PersistEvent{}, true
	case CompactDoneMsg:
		return compactEvent(msg, compactFailures), true
	case ExportDoneMsg:
		if msg.Err != nil {
			return PersistEvent{ExportErr: fmt.Sprintf("⚠  Export failed: %v", msg.Err)}, true
		}
		return PersistEvent{ExportOK: fmt.Sprintf("✓ Exported to %s", msg.Path)}, true
	}
	return PersistEvent{}, false
}

func compactEvent(msg CompactDoneMsg, failures int) PersistEvent {
	breaker := agent.CompactBreaker{Failures: failures}
	if msg.Err != nil {
		breaker.Record(0)
		return PersistEvent{
			Compact:    true,
			CompactErr: fmt.Sprintf("⚠  Compact failed: %v", msg.Err),
			Failures:   breaker.Failures,
		}
	}
	breaker.Record(1)
	return PersistEvent{
		Compact:  true,
		History:  msg.History,
		Summary:  msg.Summary,
		Failures: breaker.Failures,
	}
}
