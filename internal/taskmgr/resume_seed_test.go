package taskmgr_test

import (
	"context"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/taskmgr"
)

type instantRunner struct{}

func (instantRunner) Run(_ context.Context, _ taskmgr.RunRequest) (string, error) {
	return "done", nil
}

func TestManager_Enqueue_SeedsTranscriptOnResume(t *testing.T) {
	mgr := taskmgr.New(instantRunner{})
	src, err := mgr.Enqueue(context.Background(), taskmgr.RunRequest{
		ID:         "src-1",
		Agent:      "explore",
		Prompt:     "original",
		Background: false,
	})
	if err != nil {
		t.Fatalf("src: %v", err)
	}
	// Inject transcript as if tools ran.
	src.Transcript = []taskmgr.TranscriptEntry{
		{Kind: taskmgr.EntryUser, Text: "original"},
		{Kind: taskmgr.EntryAssistant, Text: "partial"},
	}
	// Re-store via Get mutation is live pointer — Get returns copy. Patch via List?
	// Manager.Get returns value copy; mutate stored job through Abort path.
	// Use ResumeFrom with HistoryJSON and manually set source transcript via
	// second Enqueue after putting transcript on the in-memory job.
	if j, ok := mgr.Get("src-1"); ok {
		_ = j
	}
	// Access through Enqueue seed: put transcript by re-getting from manager's
	// List and using a custom approach — Manager has no SetTranscript.
	// Seed by creating source with Background false; executeSync appends user
	// prompt to transcript. So src already has EntryUser "original".
	srcJob, ok := mgr.Get("src-1")
	if !ok {
		t.Fatal("missing src")
	}
	if len(srcJob.Transcript) == 0 {
		t.Fatal("expected transcript from initial run")
	}

	resumed, err := mgr.Enqueue(context.Background(), taskmgr.RunRequest{
		ID:          "new-1",
		Agent:       "explore",
		Prompt:      "continue",
		Background:  false,
		ResumeFrom:  "src-1",
		HistoryJSON: `[{"role":"user","content":"original"}]`,
	})
	if err != nil {
		t.Fatalf("resume enqueue: %v", err)
	}
	got, ok := mgr.Get(resumed.ID)
	if !ok {
		t.Fatal("missing resumed job")
	}
	// Seeded transcript + new user prompt from executeSync.
	if len(got.Transcript) < len(srcJob.Transcript) {
		t.Fatalf("transcript len = %d, want >= %d", len(got.Transcript), len(srcJob.Transcript))
	}
	if got.Transcript[0].Text != srcJob.Transcript[0].Text {
		t.Fatalf("first entry = %+v, want %+v", got.Transcript[0], srcJob.Transcript[0])
	}
}
