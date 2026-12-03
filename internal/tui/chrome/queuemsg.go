package chrome

import (
	tea "charm.land/bubbletea/v2"

	"github.com/daniilperestoronin/ulmi/internal/tui/ui/status"
)

// QueueMsg is chrome after a pinned-strip or toast message.
type QueueMsg struct {
	ClearToast    bool
	DesktopNotify bool
	ToggleTasks   bool
	OpenOverlay   bool
	Edit          *status.QueueEditMsg
	DeleteIndex   int
	Delete        bool
	DismissFocus  bool
}

// ApplyQueueMsg classifies toast/queue/task-strip messages. Overlay open and
// queue mutations stay on App.
func ApplyQueueMsg(msg tea.Msg) (QueueMsg, bool) {
	switch msg := msg.(type) {
	case ClearToastMsg:
		return QueueMsg{ClearToast: true}, true
	case DesktopNotifyMsg:
		return QueueMsg{DesktopNotify: true}, true
	case status.TaskPanelToggleMsg:
		return QueueMsg{ToggleTasks: true}, true
	case status.TaskPanelOpenOverlayMsg:
		return QueueMsg{OpenOverlay: true}, true
	case status.QueueEditMsg:
		m := msg
		return QueueMsg{Edit: &m}, true
	case status.QueueDeleteMsg:
		return QueueMsg{Delete: true, DeleteIndex: msg.Index}, true
	case status.ChromeFocusDismissMsg:
		return QueueMsg{DismissFocus: true}, true
	}
	return QueueMsg{}, false
}

// ClearToast drops the toast model so layout can close the toast row.
func (c *State) ClearToast() {
	if c != nil {
		c.Toast = status.ToastModel{}
	}
}
