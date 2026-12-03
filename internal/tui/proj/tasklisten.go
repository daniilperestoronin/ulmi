package proj

import (
	"context"
	"log/slog"

	tea "charm.land/bubbletea/v2"

	"github.com/daniilperestoronin/ulmi/internal/logger"
	"github.com/daniilperestoronin/ulmi/internal/taskmgr"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/ops"
)

// BatchDoneMsg is emitted when /batch WaitAll returns.
type BatchDoneMsg struct {
	Summary string
}

// TaskLogAttrs are slog attributes mixed onto the task manager.
func TaskLogAttrs(sessionID, model string) []slog.Attr {
	var attrs []slog.Attr
	if sessionID != "" {
		attrs = append(attrs, slog.String(logger.AttrSessionID, sessionID))
	}
	if model != "" {
		attrs = append(attrs, slog.String(logger.AttrModel, model))
	}
	return attrs
}

// BindTaskMgr attaches log identity and parent session to the job manager.
func BindTaskMgr(ctx context.Context, m *taskmgr.Manager, sessionID, model string) {
	if m == nil {
		return
	}
	m.SetLogAttrs(TaskLogAttrs(sessionID, model)...)
	m.SetParentSession(sessionID)
	_ = m.SyncSession(ctx, sessionID) // hydrate jobs; error is not actionable at session bind
}

// StartTaskListen starts the task-event bridge when it is not already running.
func StartTaskListen(ctx context.Context, m *taskmgr.Manager, already bool) (events chan tea.Msg, listenOn bool) {
	if m == nil || already {
		return nil, already
	}
	events = make(chan tea.Msg, 64)
	go BridgeTaskEvents(ctx, m.Events(), events)
	return events, true
}

// BridgeTaskEvents copies taskmgr events onto a tea message channel.
func BridgeTaskEvents(ctx context.Context, src <-chan taskmgr.Event, dst chan<- tea.Msg) {
	defer close(dst)
	for {
		select {
		case <-ctx.Done():
			return
		case ev, ok := <-src:
			if !ok {
				return
			}
			select {
			case dst <- ops.TaskEventMsg{Event: TaskEventFrom(ev)}:
			case <-ctx.Done():
				return
			}
		}
	}
}
