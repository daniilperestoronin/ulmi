// Package focus owns the full-screen sub-agent Session view. App holds
// *State and applies chrome from Outcome; this package must not import
// parent tui. ChatModel and InputModel are values here; after the ui/*
// split they come from ui/chat and ui/composer. Views imports are
// allowed until then.
package focus

import (
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/chat"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/composer"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/ops"
)

// Interrupt is the Esc-menu mode while a focused job is running.
type Interrupt int

const (
	// InterruptNone means the Session view is not prompting.
	InterruptNone Interrupt = iota
	// InterruptMenu is Steer / Cancel / Abort.
	InterruptMenu
	// InterruptReasonCancel collects a graceful-cancel reason.
	InterruptReasonCancel
	// InterruptReasonAbort confirms a hard abort.
	InterruptReasonAbort
	// InterruptReasonSteer collects a steer prompt.
	InterruptReasonSteer
)

// State holds the Session-view job, chat, composer, and interrupt menu
// so App copies share one object. App holds *State (never nil after New).
// Mutate fields through the pointer; do not replace a.focus.
type State struct {
	JobID       string
	Chat        chat.ChatModel
	Input       composer.InputModel
	Interrupt   Interrupt
	InterruptID string
	Reason      string
}

// New allocates empty Session-view state. New always uses this so
// App.focus is never nil after construction.
func New() *State {
	return &State{}
}

// Active reports whether a job is focused.
func (f *State) Active() bool {
	return f != nil && f.JobID != ""
}

// Reset clears the Session view (job, chat, composer, interrupt).
func (f *State) Reset() {
	if f == nil {
		return
	}
	f.JobID = ""
	f.Chat = chat.ChatModel{}
	f.Input = composer.InputModel{}
	f.Interrupt = InterruptNone
	f.InterruptID = ""
	f.Reason = ""
}

// Enter starts the Session view for job. Main chat/composer stay intact.
func (f *State) Enter(job ops.TaskItem, dir string, compact bool) {
	f.JobID = job.ID
	f.Chat = chat.NewChatModel()
	f.Chat.SetCwd(dir)
	f.Chat.SetToolOutputCompact(compact)
	f.Input = composer.NewInputModel()
	f.Interrupt = InterruptNone
	f.InterruptID = ""
	f.Reason = ""
}

// SyncChat replaces focused transcript from the job DTO.
func (f *State) SyncChat(job ops.TaskItem) {
	f.Chat.SetMessages(chat.JobTranscriptToChatMsgs(jobChat(job)))
}

// OpenInterruptMenu shows Steer / Cancel / Abort for the focused job.
func (f *State) OpenInterruptMenu() {
	f.Interrupt = InterruptMenu
	f.InterruptID = f.JobID
	f.Reason = ""
}

func jobChat(job ops.TaskItem) chat.JobChat {
	lines := make([]chat.TranscriptEntry, len(job.Transcript))
	for i, e := range job.Transcript {
		lines[i] = chat.TranscriptEntry{
			Kind:    string(e.Kind),
			Text:    e.Text,
			Body:    e.Body,
			IsError: e.IsError,
		}
	}
	return chat.JobChat{
		Prompt:     job.Prompt,
		Status:     string(job.Status),
		Result:     job.Result,
		Error:      job.Error,
		Transcript: lines,
	}
}
