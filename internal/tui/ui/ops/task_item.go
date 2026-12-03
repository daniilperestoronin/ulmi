package ops

import (
	"fmt"
	"time"

	"github.com/daniilperestoronin/ulmi/internal/theme"
)

// TaskStatus is the lifecycle state of a displayed sub-agent job.
type TaskStatus string

// Task statuses matching taskmgr engine strings.
const (
	TaskPending   TaskStatus = "pending"
	TaskRunning   TaskStatus = "running"
	TaskDone      TaskStatus = "done"
	TaskFailed    TaskStatus = "failed"
	TaskCancelled TaskStatus = "cancelled"
)

// TaskTranscriptKind classifies a live transcript line for attach/peek views.
type TaskTranscriptKind string

// Transcript line kinds for attach/peek/session cards.
const (
	TaskEntryProgress   TaskTranscriptKind = "progress"
	TaskEntryUser       TaskTranscriptKind = "user"
	TaskEntryAssistant  TaskTranscriptKind = "assistant"
	TaskEntryToolInvoke TaskTranscriptKind = "tool_invoke"
	TaskEntryToolResult TaskTranscriptKind = "tool_result"
)

// TaskTranscriptEntry is one append-only line in a sub-agent live transcript.
type TaskTranscriptEntry struct {
	Kind    TaskTranscriptKind
	Text    string
	Body    string
	IsError bool
}

// TaskItem is a view projection of a sub-agent job for overlays and panels.
type TaskItem struct {
	ID             string
	Description    string
	Agent          string
	Model          string
	Prompt         string
	Status         TaskStatus
	Detail         string
	Result         string
	Error          string
	ParentID       string
	ParentJobID    string
	WorktreePath   string
	Background     bool
	Depth          int
	StartedAt      time.Time
	FinishedAt     time.Time
	InputTokens    int
	OutputTokens   int
	ProgressPhase  string
	ProgressDetail string
	Transcript     []TaskTranscriptEntry
}

// TaskEvent is a lifecycle update for the tasks overlay.
type TaskEvent struct {
	Job    TaskItem
	Kind   string
	Result string
	Error  string
	Phase  string
	Detail string
	Entry  TaskTranscriptEntry
}

// TaskDisplayLines returns formatted transcript lines for peek rendering.
func TaskDisplayLines(entries []TaskTranscriptEntry) []string {
	if len(entries) == 0 {
		return nil
	}
	out := make([]string, 0, len(entries))
	for _, e := range entries {
		line := formatTranscriptLine(e)
		if line != "" {
			out = append(out, line)
		}
	}
	return out
}
func formatTranscriptLine(e TaskTranscriptEntry) string {
	switch e.Kind {
	case TaskEntryToolInvoke:
		return "⚒ " + e.Text
	case TaskEntryToolResult:
		if e.Body == "" {
			return e.Text
		}
		preview := e.Body
		if len(preview) > 80 {
			preview = preview[:80] + "…"
		}
		return e.Text + " · " + compactOneLine(preview)
	case TaskEntryUser:
		return "> " + e.Text
	case TaskEntryAssistant:
		return e.Text
	case TaskEntryProgress:
		return "… " + e.Text
	default:
		return e.Text
	}
}
func compactOneLine(s string) string {
	out := make([]byte, 0, len(s))
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch c {
		case '\n', '\r', '\t':
			out = append(out, ' ')
		default:
			out = append(out, c)
		}
	}
	return string(out)
}

// FormatTaskToolResultChatContent builds a ChatModel tool-card string from a
// transcript tool_result entry ("✓ tool:\nbody").
func FormatTaskToolResultChatContent(e TaskTranscriptEntry) string {
	header := e.Text
	if header == "" {
		prefix := "✓"
		if e.IsError {
			prefix = "⚠"
		}
		header = prefix + " tool"
	}
	if e.Body == "" {
		return header
	}
	return header + ":\n" + e.Body
}

// LastTranscriptStep returns the latest tool invoke or progress text for UI.
func LastTranscriptStep(entries []TaskTranscriptEntry) string {
	for i := len(entries) - 1; i >= 0; i-- {
		e := entries[i]
		switch e.Kind {
		case TaskEntryToolInvoke:
			if e.Text != "" {
				return e.Text
			}
		case TaskEntryProgress:
			if e.Text != "" {
				return e.Text
			}
		}
	}
	return ""
}

func taskStatusColor(th theme.Theme, status TaskStatus) string {
	t := th
	switch status {
	case TaskDone:
		return t.Success
	case TaskRunning:
		return t.Warning
	case TaskFailed:
		return t.Error
	case TaskCancelled:
		return t.Muted
	default:
		return t.Muted
	}
}
func formatElapsed(j TaskItem) string {
	if j.StartedAt.IsZero() {
		return ""
	}
	end := j.FinishedAt
	if end.IsZero() {
		end = time.Now()
	}
	d := end.Sub(j.StartedAt)
	if d < time.Second {
		return fmt.Sprintf("%dms", d.Milliseconds())
	}
	return d.Round(time.Second).String()
}
