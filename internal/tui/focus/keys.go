package focus

import (
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/daniilperestoronin/ulmi/internal/tui/ui/chat"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/ops"
)

// KeyResult is Session-view key policy. Close means return to the main chat.
type KeyResult struct {
	Close bool
	Cmd   tea.Cmd
}

// JobRunning reports whether a resolved job is still executing.
func JobRunning(job ops.TaskItem, ok bool) bool {
	return ok && job.Status == ops.TaskRunning
}

// JobResumable reports whether a resolved job can be continued.
func JobResumable(job ops.TaskItem, ok bool) bool {
	if !ok {
		return false
	}
	switch job.Status {
	case ops.TaskDone, ops.TaskFailed, ops.TaskCancelled:
		return true
	default:
		return false
	}
}

// ComposerActive reports whether the Session composer should be shown.
func ComposerActive(job ops.TaskItem, ok bool) bool {
	return JobRunning(job, ok) || JobResumable(job, ok)
}

// Relayout sizes the Session chat and optional composer.
func (f *State) Relayout(w, h, composerH int) {
	if f == nil {
		return
	}
	chatH := h - 1 - composerH - 1
	if chatH < 2 {
		chatH = 2
	}
	f.Chat.SetSize(w, chatH)
	if composerH > 0 {
		f.Input.SetSize(w, composerH)
	}
}

// HandleKey routes a key while the Session view is focused and the interrupt
// menu is closed.
func (f *State) HandleKey(msg tea.KeyPressMsg, running, composerActive bool) KeyResult {
	if f == nil {
		return KeyResult{}
	}
	if f.Interrupt != InterruptNone {
		return f.HandleInterrupt(msg)
	}
	key := msg.String()
	switch key {
	case "esc", "escape":
		if running {
			f.OpenInterruptMenu()
			return KeyResult{}
		}
		return KeyResult{Close: true}
	case "ctrl+c":
		if running {
			id := f.JobID
			return KeyResult{Cmd: func() tea.Msg { return ops.TaskAbortMsg{ID: id} }}
		}
		return KeyResult{Close: true}
	}
	if msg.Code == tea.KeyPgUp || msg.Code == tea.KeyPgDown {
		newChat, cmd := f.Chat.Update(msg)
		f.Chat = newChat
		return KeyResult{Cmd: cmd}
	}
	if !composerActive {
		switch key {
		case "up", "k", "down", "j":
			newChat, cmd := f.Chat.Update(msg)
			f.Chat = newChat
			return KeyResult{Cmd: cmd}
		}
		return KeyResult{}
	}
	newInput, cmd := f.Input.Update(msg)
	f.Input = newInput
	return KeyResult{Cmd: cmd}
}

// HandleInterrupt routes keys while Steer / Cancel / Abort is open.
func (f *State) HandleInterrupt(msg tea.KeyPressMsg) KeyResult {
	if f == nil {
		return KeyResult{}
	}
	key := msg.String()
	id := f.InterruptID
	if id == "" {
		id = f.JobID
	}

	switch f.Interrupt {
	case InterruptMenu:
		switch key {
		case "s":
			f.Interrupt = InterruptReasonSteer
			f.Reason = ""
		case "c":
			f.Interrupt = InterruptReasonCancel
			f.Reason = ""
		case "a":
			f.Interrupt = InterruptReasonAbort
			f.Reason = ""
		case "esc", "escape", "q":
			f.Interrupt = InterruptNone
			f.Reason = ""
			return KeyResult{Close: true}
		}
		return KeyResult{}
	case InterruptReasonSteer, InterruptReasonCancel, InterruptReasonAbort:
		switch key {
		case "esc", "escape":
			f.Interrupt = InterruptMenu
			f.Reason = ""
			return KeyResult{}
		case "enter":
			reason := strings.TrimSpace(f.Reason)
			mode := f.Interrupt
			f.Interrupt = InterruptNone
			f.Reason = ""
			switch mode {
			case InterruptReasonSteer:
				if reason == "" {
					return KeyResult{}
				}
				return KeyResult{Cmd: func() tea.Msg { return ops.TaskSteerMsg{ID: id, Text: reason} }}
			case InterruptReasonCancel:
				return KeyResult{Cmd: func() tea.Msg { return ops.TaskCancelMsg{ID: id, Reason: reason} }}
			case InterruptReasonAbort:
				return KeyResult{Cmd: func() tea.Msg { return ops.TaskAbortMsg{ID: id} }}
			}
			return KeyResult{}
		case "backspace", "ctrl+h":
			if len(f.Reason) > 0 {
				f.Reason = f.Reason[:len(f.Reason)-1]
			}
			return KeyResult{}
		default:
			if msg.Text != "" {
				f.Reason += msg.Text
			}
			return KeyResult{}
		}
	}
	return KeyResult{}
}

// Send steers a running job or resumes a finished one. Notice is a chat
// line when the job cannot accept input.
func (f *State) Send(text string, running, resumable bool) (tea.Cmd, string) {
	text = strings.TrimSpace(text)
	if f == nil || text == "" || !f.Active() {
		return nil, ""
	}
	id := f.JobID
	if running {
		return func() tea.Msg { return ops.TaskSteerMsg{ID: id, Text: text} }, ""
	}
	if resumable {
		f.Input.SetValue("")
		return func() tea.Msg { return ops.TaskResumeMsg{ID: id, Prompt: text} }, ""
	}
	return nil, "⚠ Job is not running or resumable"
}

// NoticeChat is the transcript that should receive a job-scoped tool notice.
func (f *State) NoticeChat(jobID string, main *chat.ChatModel) *chat.ChatModel {
	if f != nil && f.Active() && f.JobID == jobID {
		return &f.Chat
	}
	return main
}

// NoticeAny is the transcript that should receive a session-wide tool notice.
func (f *State) NoticeAny(main *chat.ChatModel) *chat.ChatModel {
	if f != nil && f.Active() {
		return &f.Chat
	}
	return main
}
