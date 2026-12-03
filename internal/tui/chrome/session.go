package chrome

import (
	"fmt"
	"os"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/daniilperestoronin/ulmi/internal/tui/ui/status"
)

const (
	defaultToastDur = 3 * time.Second
	queueFullToast  = "Queue full — wait for the current turn"
	newSessionLine  = "✦ New session started"
)

// ResetSession is chrome for /new before the system prompt is rebuilt.
func ResetSession() Outcome {
	return Outcome{
		ClearChat: true,
		ZeroUsage: true,
		ClosePs:   true,
	}
}

// NewSession is chrome for /new: clear transcript, zero usage, close /ps.
func NewSession() Outcome {
	out := ResetSession()
	out.ChatNotice = newSessionLine
	return out
}

// QueueFull toasts when the send queue rejects another prompt.
func QueueFull() Outcome {
	return Outcome{
		ToastText: queueFullToast,
		ToastKind: status.ToastError,
		ToastDur:  defaultToastDur,
		Relayout:  true,
	}
}

// SoftTimeoutNotice is the chat line when a foreground tool or PTY overruns.
func SoftTimeoutNotice(bashRunning bool) string {
	if bashRunning {
		return "ℹ Command still running — follow-ups stay in the queue strip; /ps to manage shells"
	}
	return "ℹ Task still running — follow-ups stay in the queue strip; /tasks to monitor"
}

// SnapshotError toasts a snapshot-manager open failure.
func SnapshotError(err error) Outcome {
	return Outcome{
		ToastText: "snapshot: " + err.Error(),
		ToastKind: status.ToastError,
		ToastDur:  4 * time.Second,
	}
}

// ClearToastMsg hides the live toast after its timeout.
type ClearToastMsg struct{}

// DesktopNotifyMsg is the no-op result of a desktop-notification cmd.
type DesktopNotifyMsg struct{}

// ClearToastCmd fires ClearToastMsg after d.
func ClearToastCmd(d time.Duration) tea.Cmd {
	return tea.Tick(d, func(time.Time) tea.Msg { return ClearToastMsg{} })
}

// DesktopNotifyCmd writes an OSC 9 desktop notification.
func DesktopNotifyCmd(text string) tea.Cmd {
	return func() tea.Msg {
		_, _ = fmt.Fprintf(os.Stdout, "\033]9;%s\a", SanitizeOSC(text))
		return DesktopNotifyMsg{}
	}
}

// SetToast paints the toast strip without a desktop notification.
func (c *State) SetToast(text string, kind status.ToastKind, d time.Duration, width int) {
	if c == nil {
		return
	}
	c.Toast = status.NewToast(text, kind, d)
	c.Toast.SetWidth(width)
}

// UndoUnavailable is the chat line when /undo or /redo has no snapshot manager.
const UndoUnavailable = "⚠  undo unavailable: snapshot manager not configured"

// CustomCommandNotices are startup chat lines for custom-command load issues.
func CustomCommandNotices(warnings, conflicts []string) []string {
	out := make([]string, 0, len(warnings)+len(conflicts))
	for _, w := range warnings {
		out = append(out, "⚠  "+w)
	}
	for _, name := range conflicts {
		out = append(out, fmt.Sprintf(
			"⚠  Custom command /%s skipped: conflicts with built-in", name))
	}
	return out
}

// TaskListenCmd reads the next bridged task-manager event.
func TaskListenCmd(events <-chan tea.Msg) tea.Cmd {
	if events == nil {
		return nil
	}
	return func() tea.Msg {
		msg, ok := <-events
		if !ok {
			return nil
		}
		return msg
	}
}

// FollowupCmds are toast-timeout and desktop-notify cmds after a task event.
func (c *State) FollowupCmds() []tea.Cmd {
	if c == nil {
		return nil
	}
	var cmds []tea.Cmd
	if c.Toast.Alive() {
		cmds = append(cmds, ClearToastCmd(4*time.Second))
	}
	if c.PendingDesktopNotify != "" {
		text := c.PendingDesktopNotify
		c.PendingDesktopNotify = ""
		cmds = append(cmds, DesktopNotifyCmd(text))
	}
	return cmds
}

// SnapshotSID is the snapshot journal id, or ephemeral when the session has none.
func SnapshotSID(id string) string {
	if id == "" {
		return "ephemeral"
	}
	return id
}
