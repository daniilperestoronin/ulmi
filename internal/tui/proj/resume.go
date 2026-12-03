package proj

import (
	"context"
	"fmt"
	"strings"

	"github.com/daniilperestoronin/ulmi/internal/taskmgr"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/ops"
)

// ResumeHistoryJSON encodes a terminal job's transcript for /resume.
func ResumeHistoryJSON(mgr *taskmgr.Manager, src ops.TaskItem, transcript []taskmgr.TranscriptEntry) string {
	if mgr != nil {
		if live, ok := mgr.Get(src.ID); ok {
			if live.HistoryJSON != "" {
				return live.HistoryJSON
			}
			if raw, err := taskmgr.EncodeHistory(taskmgr.HistoryFromTranscript(live.Transcript)); err == nil {
				return raw
			}
		}
	}
	raw, err := taskmgr.EncodeHistory(taskmgr.HistoryFromTranscript(transcript))
	if err != nil {
		return ""
	}
	return raw
}

// DefaultResumePrompt is used when /resume has an empty composer.
const DefaultResumePrompt = "Continue from where you left off."

// CanResume reports whether a terminal job status can be continued.
func CanResume(status ops.TaskStatus) bool {
	switch status {
	case ops.TaskDone, ops.TaskFailed, ops.TaskCancelled:
		return true
	default:
		return false
	}
}

// ResumeRequest builds a background enqueue for /resume of src.
func ResumeRequest(src ops.TaskItem, prompt, parentID, historyJSON string) taskmgr.RunRequest {
	return taskmgr.RunRequest{
		Description: fmt.Sprintf("resume %s", ShortID(src.ID)),
		Agent:       src.Agent,
		Model:       src.Model,
		Prompt:      prompt,
		Background:  true,
		ParentID:    parentID,
		ParentJobID: src.ParentJobID,
		Depth:       src.Depth,
		HistoryJSON: historyJSON,
		ResumeFrom:  src.ID,
	}
}

// ResumeEnqueue queues a foreground continuation of a terminal job.
func ResumeEnqueue(ctx context.Context, mgr *taskmgr.Manager, src ops.TaskItem, prompt, parentID string) (*taskmgr.Job, error) {
	prompt = strings.TrimSpace(prompt)
	if prompt == "" {
		prompt = DefaultResumePrompt
	}
	req := ResumeRequest(src, prompt, parentID, ResumeHistoryJSON(mgr, src, TranscriptEntriesFrom(src.Transcript)))
	return mgr.Enqueue(ctx, req)
}
