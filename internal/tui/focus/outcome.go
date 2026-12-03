package focus

import (
	tea "charm.land/bubbletea/v2"
)

// Outcome is Session-view chrome. State never takes App;
// App.applyFocusOutcome writes notices, status breadcrumb, and layout.
type Outcome struct {
	ParentNotice     string
	StatusBreadcrumb string
	ClearBreadcrumb  bool
	Relayout         bool
	RestoreComposer  bool
	Cmd              tea.Cmd
}

// NotFound is chrome when the job id is missing.
func NotFound(notice string) Outcome {
	return Outcome{ParentNotice: notice}
}

// Closed is chrome when leaving the Session view.
func Closed() Outcome {
	return Outcome{ClearBreadcrumb: true, Relayout: true, RestoreComposer: true}
}

// Breadcrumb is chrome to paint the status focus bar.
func Breadcrumb(text string) Outcome {
	return Outcome{StatusBreadcrumb: text}
}

// NeedRelayout is chrome to recompute sizes after enter.
func NeedRelayout() Outcome {
	return Outcome{Relayout: true}
}
