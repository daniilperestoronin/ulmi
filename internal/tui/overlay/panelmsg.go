package overlay

import (
	tea "charm.land/bubbletea/v2"

	"github.com/daniilperestoronin/ulmi/internal/tui/ui/list"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/ops"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/status"
)

// PanelEvent is chrome after a diff/details/status/context overlay message.
type PanelEvent struct {
	DiffSource   int
	DiffSourceOK bool
	DiffRefresh  bool
	OpenPath     string
	OpenFile     bool
}

// ApplyPanelMsg consumes panel-close and diff navigation messages.
func (o *State) ApplyPanelMsg(msg tea.Msg) (PanelEvent, bool) {
	if o == nil {
		return PanelEvent{}, false
	}
	switch msg := msg.(type) {
	case ops.DiffClosedMsg:
		o.CloseDiff()
		return PanelEvent{}, true
	case ops.DiffSourceChangedMsg:
		return PanelEvent{DiffSource: msg.SourceIndex, DiffSourceOK: true}, true
	case ops.DiffRefreshTickMsg:
		return PanelEvent{DiffRefresh: true}, true
	case ops.DiffOpenFileMsg:
		return PanelEvent{OpenPath: msg.Path, OpenFile: true}, true
	case list.DetailsClosedMsg:
		o.CloseDetails()
		return PanelEvent{}, true
	case status.StatusPanelClosedMsg:
		o.CloseStatusPanel()
		return PanelEvent{}, true
	case status.ContextClosedMsg:
		o.CloseContext()
		return PanelEvent{}, true
	}
	return PanelEvent{}, false
}
