package tui

import (
	"testing"
	"time"

	"github.com/daniilperestoronin/ulmi/internal/taskmgr"
	"github.com/daniilperestoronin/ulmi/internal/tui/proj"
	tuiops "github.com/daniilperestoronin/ulmi/internal/tui/ui/ops"
)

func TestTaskStatusFrom_Table(t *testing.T) {
	t.Parallel()
	tests := []struct {
		in   taskmgr.Status
		want tuiops.TaskStatus
	}{
		{taskmgr.StatusPending, tuiops.TaskPending},
		{taskmgr.StatusRunning, tuiops.TaskRunning},
		{taskmgr.StatusDone, tuiops.TaskDone},
		{taskmgr.StatusFailed, tuiops.TaskFailed},
		{taskmgr.StatusCancelled, tuiops.TaskCancelled},
	}
	for _, tc := range tests {
		t.Run(string(tc.in), func(t *testing.T) {
			t.Parallel()
			if got := proj.TaskStatusFrom(tc.in); got != tc.want {
				t.Fatalf("got %q want %q", got, tc.want)
			}
		})
	}
}

func TestTaskItemFromJob_CopiesDisplayFields(t *testing.T) {
	t.Parallel()
	start := time.Date(2026, 8, 1, 12, 0, 0, 0, time.UTC)
	end := start.Add(5 * time.Second)
	j := taskmgr.Job{
		ID:             "job-1",
		ParentJobID:    "parent-job",
		ParentID:       "sess-1",
		Description:    "scan",
		Agent:          "explore",
		Model:          "mock/model",
		Prompt:         "find bugs",
		Status:         taskmgr.StatusRunning,
		Background:     true,
		WorktreePath:   "/tmp/wt",
		Depth:          2,
		StartedAt:      start,
		FinishedAt:     end,
		Result:         "ok",
		Error:          "boom",
		InputTokens:    10,
		OutputTokens:   3,
		ProgressPhase:  "searching",
		ProgressDetail: "round 1/2",
		Transcript: []taskmgr.TranscriptEntry{
			{Kind: taskmgr.EntryToolInvoke, Text: "rg", Body: "hits", IsError: false},
		},
		HistoryJSON: `[{"role":"user"}]`,
	}
	got := proj.TaskItemFromJob(j)
	if got.ID != j.ID || got.ParentJobID != j.ParentJobID || got.ParentID != j.ParentID {
		t.Fatalf("ids = %+v", got)
	}
	if got.Status != tuiops.TaskRunning {
		t.Fatalf("status = %q", got.Status)
	}
	if got.Description != j.Description || got.Agent != j.Agent || got.Model != j.Model {
		t.Fatalf("labels = %+v", got)
	}
	if got.Prompt != j.Prompt || got.Result != j.Result || got.Error != j.Error {
		t.Fatalf("text fields = %+v", got)
	}
	if !got.Background || got.WorktreePath != j.WorktreePath || got.Depth != 2 {
		t.Fatalf("flags = %+v", got)
	}
	if !got.StartedAt.Equal(start) || !got.FinishedAt.Equal(end) {
		t.Fatalf("times = %+v", got)
	}
	if got.InputTokens != 10 || got.OutputTokens != 3 {
		t.Fatalf("tokens = %+v", got)
	}
	if got.ProgressPhase != "searching" || got.ProgressDetail != "round 1/2" {
		t.Fatalf("progress = %+v", got)
	}
	if len(got.Transcript) != 1 || got.Transcript[0].Kind != tuiops.TaskEntryToolInvoke {
		t.Fatalf("transcript = %+v", got.Transcript)
	}
	if got.Transcript[0].Text != "rg" || got.Transcript[0].Body != "hits" {
		t.Fatalf("transcript line = %+v", got.Transcript[0])
	}
}

func TestTaskTranscriptFrom_MapsKinds(t *testing.T) {
	t.Parallel()
	tests := []struct {
		in   taskmgr.EntryKind
		want tuiops.TaskTranscriptKind
	}{
		{taskmgr.EntryProgress, tuiops.TaskEntryProgress},
		{taskmgr.EntryUser, tuiops.TaskEntryUser},
		{taskmgr.EntryAssistant, tuiops.TaskEntryAssistant},
		{taskmgr.EntryToolInvoke, tuiops.TaskEntryToolInvoke},
		{taskmgr.EntryToolResult, tuiops.TaskEntryToolResult},
	}
	for _, tc := range tests {
		t.Run(string(tc.in), func(t *testing.T) {
			t.Parallel()
			got := proj.TaskTranscriptFrom(taskmgr.TranscriptEntry{
				Kind: tc.in, Text: "t", Body: "b", IsError: true,
			})
			if got.Kind != tc.want || got.Text != "t" || got.Body != "b" || !got.IsError {
				t.Fatalf("got %+v", got)
			}
		})
	}
}

func TestTaskEventFrom_MapsKindAndJob(t *testing.T) {
	t.Parallel()
	ev := taskmgr.Event{
		Kind:   "progress",
		Phase:  "verifying",
		Detail: "round 2/2",
		Result: "done",
		Error:  "nope",
		Job:    taskmgr.Job{ID: "abc", Agent: "verifier", Status: taskmgr.StatusFailed},
		Entry:  taskmgr.TranscriptEntry{Kind: taskmgr.EntryProgress, Text: "checking"},
	}
	got := proj.TaskEventFrom(ev)
	if got.Kind != "progress" || got.Phase != "verifying" || got.Detail != "round 2/2" {
		t.Fatalf("event meta = %+v", got)
	}
	if got.Result != "done" || got.Error != "nope" {
		t.Fatalf("event result = %+v", got)
	}
	if got.Job.ID != "abc" || got.Job.Status != tuiops.TaskFailed {
		t.Fatalf("job = %+v", got.Job)
	}
	if got.Entry.Kind != tuiops.TaskEntryProgress || got.Entry.Text != "checking" {
		t.Fatalf("entry = %+v", got.Entry)
	}
}

func TestLiveEntryFromJob_UsesTranscriptStep(t *testing.T) {
	t.Parallel()
	got := proj.LiveEntryFromJob(taskmgr.Job{
		ID: "job-1", Agent: "explore", Status: taskmgr.StatusRunning,
		ProgressPhase: "searching",
		Transcript: []taskmgr.TranscriptEntry{
			{Kind: taskmgr.EntryToolInvoke, Text: "rg foo"},
		},
		StartedAt: time.Date(2026, 8, 1, 12, 0, 0, 0, time.UTC),
	})
	if got.ID != "job-1" || got.Status != string(tuiops.TaskRunning) || got.Step != "rg foo" {
		t.Fatalf("got %+v", got)
	}
	if got.Phase != "searching" {
		t.Fatalf("phase = %q", got.Phase)
	}
}

func TestLiveEntryFromEvent_OverlaysPhase(t *testing.T) {
	t.Parallel()
	got := proj.LiveEntryFromEvent(taskmgr.Event{
		Kind:  "progress",
		Phase: "verifying",
		Job:   taskmgr.Job{ID: "x", Agent: "explore", Status: taskmgr.StatusRunning},
	})
	if got.Phase != "verifying" || got.ID != "x" {
		t.Fatalf("got %+v", got)
	}
}

func TestTaskItemsFromJobs_Empty(t *testing.T) {
	t.Parallel()
	if proj.TaskItemsFromJobs(nil) != nil {
		t.Fatal("nil jobs must map to nil")
	}
	if proj.TaskItemsFromJobs([]taskmgr.Job{}) != nil {
		t.Fatal("empty jobs must map to nil")
	}
}
