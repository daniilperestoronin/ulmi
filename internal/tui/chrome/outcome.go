package chrome

import (
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/daniilperestoronin/ulmi/internal/tui/ui/status"
)

// Outcome is bottom-chrome apply data. State never takes App;
// App.applyChromeOutcome writes composer focus, notices, and layout.
type Outcome struct {
	RestoreComposer bool
	BlurComposer    bool
	Relayout        bool
	Cmd             tea.Cmd
	ChatNotice      string
	ChatNotices     []string
	Copied          bool
	ClearChat       bool
	ZeroUsage       bool
	ClosePs         bool
	ToastText       string
	ToastKind       status.ToastKind
	ToastDur        time.Duration
	DesktopNotify   bool
}

// ComposerFocused is chrome to return keys to the input box.
func ComposerFocused() Outcome {
	return Outcome{RestoreComposer: true}
}

// NeedRelayout is chrome to recompute sizes after a strip change.
func NeedRelayout() Outcome {
	return Outcome{Relayout: true}
}
