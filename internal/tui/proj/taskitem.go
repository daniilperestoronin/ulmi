// Package proj maps engine types onto widget DTOs. It must not
// import parent tui.
package proj

import (
	"github.com/daniilperestoronin/ulmi/internal/taskmgr"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/chat"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/ops"
)

// TaskStatusFrom maps engine data to a widget DTO.
func TaskStatusFrom(s taskmgr.Status) ops.TaskStatus {
	return ops.TaskStatus(s)
}

// TaskItemFromJob maps engine data to a widget DTO.
func TaskItemFromJob(j taskmgr.Job) ops.TaskItem {
	return ops.TaskItem{
		ID:             j.ID,
		Description:    j.Description,
		Agent:          j.Agent,
		Model:          j.Model,
		Prompt:         j.Prompt,
		Status:         TaskStatusFrom(j.Status),
		Result:         j.Result,
		Error:          j.Error,
		ParentID:       j.ParentID,
		ParentJobID:    j.ParentJobID,
		WorktreePath:   j.WorktreePath,
		Background:     j.Background,
		Depth:          j.Depth,
		StartedAt:      j.StartedAt,
		FinishedAt:     j.FinishedAt,
		InputTokens:    j.InputTokens,
		OutputTokens:   j.OutputTokens,
		ProgressPhase:  j.ProgressPhase,
		ProgressDetail: j.ProgressDetail,
		Transcript:     TaskTranscriptsFrom(j.Transcript),
	}
}

// TaskItemsFromJobs maps engine data to a widget DTO.
func TaskItemsFromJobs(jobs []taskmgr.Job) []ops.TaskItem {
	if len(jobs) == 0 {
		return nil
	}
	out := make([]ops.TaskItem, len(jobs))
	for i, j := range jobs {
		out[i] = TaskItemFromJob(j)
	}
	return out
}

// TaskEventFrom maps engine data to a widget DTO.
func TaskEventFrom(ev taskmgr.Event) ops.TaskEvent {
	return ops.TaskEvent{
		Job:    TaskItemFromJob(ev.Job),
		Kind:   ev.Kind,
		Result: ev.Result,
		Error:  ev.Error,
		Phase:  ev.Phase,
		Detail: ev.Detail,
		Entry:  TaskTranscriptFrom(ev.Entry),
	}
}

// TaskTranscriptFrom maps engine data to a widget DTO.
func TaskTranscriptFrom(e taskmgr.TranscriptEntry) ops.TaskTranscriptEntry {
	return ops.TaskTranscriptEntry{
		Kind:    ops.TaskTranscriptKind(e.Kind),
		Text:    e.Text,
		Body:    e.Body,
		IsError: e.IsError,
	}
}

// TaskTranscriptsFrom maps engine data to a widget DTO.
func TaskTranscriptsFrom(entries []taskmgr.TranscriptEntry) []ops.TaskTranscriptEntry {
	if len(entries) == 0 {
		return nil
	}
	out := make([]ops.TaskTranscriptEntry, len(entries))
	for i, e := range entries {
		out[i] = TaskTranscriptFrom(e)
	}
	return out
}

// LiveEntryFromItem maps engine data to a widget DTO.
func LiveEntryFromItem(j ops.TaskItem) chat.SubagentLiveEntry {
	step := ops.LastTranscriptStep(j.Transcript)
	if step == "" {
		step = LiveProgressFromItem(j)
	}
	return chat.SubagentLiveEntry{
		ID:           j.ID,
		Agent:        j.Agent,
		Status:       string(j.Status),
		Phase:        j.ProgressPhase,
		Detail:       j.ProgressDetail,
		Step:         step,
		Error:        j.Error,
		Result:       j.Result,
		Description:  j.Description,
		InputTokens:  j.InputTokens,
		OutputTokens: j.OutputTokens,
		StartedAt:    j.StartedAt,
		FinishedAt:   j.FinishedAt,
	}
}

// LiveProgressFromItem maps engine data to a widget DTO.
func LiveProgressFromItem(j ops.TaskItem) string {
	if j.Status != ops.TaskRunning && j.Status != ops.TaskPending {
		return ""
	}
	switch {
	case j.ProgressPhase != "" && j.ProgressDetail != "":
		return j.ProgressPhase + " · " + j.ProgressDetail
	case j.ProgressPhase != "":
		return j.ProgressPhase
	case j.ProgressDetail != "":
		return j.ProgressDetail
	default:
		return ""
	}
}

// LiveEntryFromJob maps engine data to a widget DTO.
func LiveEntryFromJob(j taskmgr.Job) chat.SubagentLiveEntry {
	return LiveEntryFromItem(TaskItemFromJob(j))
}

// LiveEntryFromEvent maps engine data to a widget DTO.
func LiveEntryFromEvent(ev taskmgr.Event) chat.SubagentLiveEntry {
	return LiveEntryFromTaskEvent(TaskEventFrom(ev))
}

// LiveEntryFromTaskEvent maps engine data to a widget DTO.
func LiveEntryFromTaskEvent(ev ops.TaskEvent) chat.SubagentLiveEntry {
	entry := LiveEntryFromItem(ev.Job)
	if ev.Phase != "" {
		entry.Phase = ev.Phase
	}
	if ev.Detail != "" {
		entry.Detail = ev.Detail
	}
	if ev.Error != "" {
		entry.Error = ev.Error
	}
	if ev.Result != "" {
		entry.Result = ev.Result
	}
	return entry
}

// TranscriptEntriesFrom maps engine data to a widget DTO.
func TranscriptEntriesFrom(lines []ops.TaskTranscriptEntry) []taskmgr.TranscriptEntry {
	if len(lines) == 0 {
		return nil
	}
	out := make([]taskmgr.TranscriptEntry, len(lines))
	for i, e := range lines {
		out[i] = taskmgr.TranscriptEntry{
			Kind:    taskmgr.EntryKind(e.Kind),
			Text:    e.Text,
			Body:    e.Body,
			IsError: e.IsError,
		}
	}
	return out
}
