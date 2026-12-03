package tui

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	tuifocus "github.com/daniilperestoronin/ulmi/internal/tui/focus"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/composer"
	tuiops "github.com/daniilperestoronin/ulmi/internal/tui/ui/ops"
	tuistatus "github.com/daniilperestoronin/ulmi/internal/tui/ui/status"
)

func TestApp_SessionFocus_OpenSteerAndEsc(t *testing.T) {
	app := newQueueTestApp()
	app.width = 100
	app.height = 30
	app.chrome.ShowTaskPanel = true
	app.chrome.SetTaskJobs([]tuiops.TaskItem{{
		ID: "sess-job-1", Agent: "explore", Status: tuiops.TaskRunning,
		Prompt: "scan repo", StartedAt: time.Now(),
		Transcript: []tuiops.TaskTranscriptEntry{
			{Kind: tuiops.TaskEntryUser, Text: "scan repo"},
			{Kind: tuiops.TaskEntryToolInvoke, Text: "read"},
		},
	}}, app.width, 0)

	m, _ := app.Update(tuistatus.TaskOpenSessionMsg{ID: "sess-job-1"})
	app = m.(App)
	if app.focus.JobID != "sess-job-1" {
		t.Fatalf("focusedJobID = %q", app.focus.JobID)
	}

	content := app.View().Content
	if !strings.Contains(content, "main › explore") {
		t.Fatalf("missing breadcrumb:\n%s", content)
	}
	if !strings.Contains(content, "scan repo") {
		t.Fatalf("missing prompt:\n%s", content)
	}
	if !strings.Contains(content, "enter: steer") {
		t.Fatalf("missing session hints:\n%s", content)
	}

	m, cmd := app.Update(composer.SendMsg{Text: "keep going"})
	app = m.(App)
	if cmd == nil {
		t.Fatal("expected steer cmd")
	}
	msg := cmd()
	steer, ok := msg.(tuiops.TaskSteerMsg)
	if !ok || steer.Text != "keep going" || steer.ID != "sess-job-1" {
		t.Fatalf("steer = %#v", msg)
	}

	// Esc on a running job opens Steer/Cancel/Abort menu; Esc again leaves.
	m, _ = app.Update(tea.KeyPressMsg{Code: tea.KeyEscape, Text: "esc"})
	app = m.(App)
	if app.focus.Interrupt != tuifocus.InterruptMenu {
		t.Fatalf("interrupt mode = %v, want menu", app.focus.Interrupt)
	}
	m, _ = app.Update(tea.KeyPressMsg{Code: tea.KeyEscape, Text: "esc"})
	app = m.(App)
	if app.focus.JobID != "" {
		t.Fatal("second esc should clear focusedJobID")
	}
	if app.status.FocusBreadcrumb != "" {
		t.Fatal("esc should clear focus breadcrumb")
	}
}

func TestApp_SessionFocus_TerminalShowsResumeComposer(t *testing.T) {
	app := newQueueTestApp()
	app.width = 100
	app.height = 30
	app.chrome.SetTaskJobs([]tuiops.TaskItem{{
		ID: "done-1", Agent: "explore", Status: tuiops.TaskDone,
		Prompt: "done work", Result: "all good",
	}}, app.width, 0)

	m, _ := app.Update(tuistatus.TaskOpenSessionMsg{ID: "done-1"})
	app = m.(App)
	content := app.View().Content
	if !strings.Contains(content, "enter: resume in foreground") {
		t.Fatalf("expected resume hint:\n%s", content)
	}
	found := false
	for _, msg := range app.focus.Chat.Messages() {
		if msg.Role == "assistant" && msg.Content == "all good" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected result in focused chat messages: %+v", app.focus.Chat.Messages())
	}

	m, cmd := app.Update(composer.SendMsg{Text: "keep going from here"})
	app = m.(App)
	if cmd == nil {
		t.Fatal("expected resume cmd")
	}
	msg := cmd()
	resume, ok := msg.(tuiops.TaskResumeMsg)
	if !ok || resume.Prompt != "keep going from here" || resume.ID != "done-1" {
		t.Fatalf("resume = %#v", msg)
	}
}

func TestApp_SessionFocus_UpdateAliasesFocusState(t *testing.T) {
	app := newQueueTestApp()
	app.width = 100
	app.height = 30
	app.chrome.SetTaskJobs([]tuiops.TaskItem{{
		ID: "sess-job-1", Agent: "explore", Status: tuiops.TaskRunning,
		Prompt: "scan repo",
	}}, app.width, 0)
	focus := app.focus
	m, _ := app.Update(tuistatus.TaskOpenSessionMsg{ID: "sess-job-1"})
	next := m.(App)
	if next.focus != focus {
		t.Fatal("Update must alias sessionFocusState, not clone it")
	}
	if next.focus.JobID != "sess-job-1" {
		t.Fatalf("jobID = %q", next.focus.JobID)
	}
	m, _ = next.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	after := m.(App)
	if after.focus != focus {
		t.Fatal("second Update must still alias the same sessionFocusState")
	}
	if after.focus.JobID != "sess-job-1" {
		t.Fatalf("jobID after Update = %q, want sess-job-1", after.focus.JobID)
	}
}

func TestRelayoutSessionFocus_SizesChatWithoutComposer(t *testing.T) {
	app := New(streamBufMockProvider{}, "ollama/qwen3", nil)
	app.width = 80
	app.height = 24
	app.focus.JobID = "job-1"
	got := app.relayout()
	if got.focus.JobID != "job-1" {
		t.Fatalf("jobID = %q", got.focus.JobID)
	}
	view := got.focus.Chat.View(got.Theme())
	if view == "" {
		t.Fatal("focus chat View must be non-empty after relayout")
	}
}

func TestRelayoutSessionFocus_ReservesComposerWhenRunning(t *testing.T) {
	app := newQueueTestApp()
	app.width = 80
	app.height = 24
	app.chrome.SetTaskJobs([]tuiops.TaskItem{{
		ID: "run-1", Agent: "explore", Status: tuiops.TaskRunning, Prompt: "p",
	}}, app.width, 0)
	app.focus.Enter(tuiops.TaskItem{ID: "run-1", Status: tuiops.TaskRunning}, "", false)
	got := app.relayout()
	job, ok := lookupFocusJob(got, got.focus.JobID)
	if !tuifocus.ComposerActive(job, ok) {
		t.Fatal("running focused job must show composer")
	}
	if got.focus.Input.View(got.Theme()) == "" {
		t.Fatal("composer must be sized when the focused job is running")
	}
}
