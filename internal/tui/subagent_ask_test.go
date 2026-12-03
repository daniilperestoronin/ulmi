package tui

import (
	"context"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/daniilperestoronin/ulmi/internal/llm"
	"github.com/daniilperestoronin/ulmi/internal/mention/index"
	"github.com/daniilperestoronin/ulmi/internal/permission"
	"github.com/daniilperestoronin/ulmi/internal/taskmgr"
	tuichrome "github.com/daniilperestoronin/ulmi/internal/tui/chrome"
	tuioverlay "github.com/daniilperestoronin/ulmi/internal/tui/overlay"
	"github.com/daniilperestoronin/ulmi/internal/tui/proj"
	tuiops "github.com/daniilperestoronin/ulmi/internal/tui/ui/ops"
	tuistatus "github.com/daniilperestoronin/ulmi/internal/tui/ui/status"
)

type subagentAskMockProvider struct{}

func (subagentAskMockProvider) ID() string          { return "mock" }
func (subagentAskMockProvider) SupportsTools() bool { return false }
func (subagentAskMockProvider) Send(_ context.Context, _ *llm.Request) (*llm.Response, error) {
	return &llm.Response{Content: "ok"}, nil
}
func (subagentAskMockProvider) Stream(_ context.Context, _ *llm.Request) (llm.StreamIterator, error) {
	return nil, nil
}

func TestMatchRunningAgents_FiltersByQuery(t *testing.T) {
	jobs := []taskmgr.Job{
		{ID: "abcdefghij", Agent: "explore", Status: taskmgr.StatusRunning, Description: "map auth"},
		{ID: "zzzzzzzzzz", Agent: "verifier", Status: taskmgr.StatusDone},
		{ID: "pending001", Agent: "implementer", Status: taskmgr.StatusPending},
	}
	got := proj.MatchRunningAgents(jobs, "expl", 5)
	if len(got) != 1 || !strings.HasPrefix(got[0].Path, "agent:explore:") {
		t.Fatalf("got %#v", got)
	}
}

func TestMergeAtMatches_AgentsFirst(t *testing.T) {
	agents := []index.Entry{{Path: "agent:explore:abc"}}
	files := []index.Entry{{Path: "foo.go"}, {Path: "bar.go"}}
	got := proj.MergeAtMatches(agents, files, 2)
	if len(got) != 2 || got[0].Path != "agent:explore:abc" {
		t.Fatalf("got %#v", got)
	}
}

func TestSanitizeOSC_StripsControl(t *testing.T) {
	got := tuichrome.SanitizeOSC("hi\a\033there\nworld")
	if strings.ContainsAny(got, "\a\033\n") {
		t.Fatalf("control chars remain: %q", got)
	}
}

func TestFormatSubagentToast_Completed(t *testing.T) {
	got := tuistatus.FormatSubagentToast("explore", "abcdef12", "completed", "")
	if !strings.Contains(got, "explore") || !strings.Contains(got, "completed") {
		t.Fatalf("toast = %q", got)
	}
}

func TestIsBackgroundTaskStart(t *testing.T) {
	if !proj.IsBackgroundTaskStart("Background sub-agent started (id: abc, agent: explore)") {
		t.Fatal("expected true for bg start ack")
	}
	if proj.IsBackgroundTaskStart("final answer from explore") {
		t.Fatal("expected false for final answer")
	}
}

func TestParseBackgroundJobID(t *testing.T) {
	t.Parallel()
	id, ok := proj.ParseBackgroundJobID("Background sub-agent started (id: 64cfc885-aaaa-bbbb, agent: explore)")
	if !ok || id != "64cfc885-aaaa-bbbb" {
		t.Fatalf("got %q ok=%v", id, ok)
	}
	if _, ok := proj.ParseBackgroundJobID("not a bg start"); ok {
		t.Fatal("expected false")
	}
}

func TestFilterPanelJobs_ActiveOnly(t *testing.T) {
	jobs := []tuiops.TaskItem{
		{ID: "1", Agent: "a", Status: tuiops.TaskDone},
		{ID: "2", Agent: "b", Status: tuiops.TaskRunning},
		{ID: "3", Agent: "c", Status: tuiops.TaskCancelled},
		{ID: "4", Agent: "d", Status: tuiops.TaskPending},
		{ID: "5", Agent: "e", Status: tuiops.TaskFailed},
	}
	got := proj.FilterPanelJobs(jobs, 8)
	if len(got) != 2 {
		t.Fatalf("len = %d, want 2 active; got %#v", len(got), got)
	}
	if got[0].ID != "2" || got[1].ID != "4" {
		t.Fatalf("want running then pending, got %#v", got)
	}
}

func TestApp_ReplyPendingSubAsk_ClearsSharedPerm(t *testing.T) {
	t.Parallel()
	app := New(subagentAskMockProvider{}, "mock/model", nil)
	app.perm.PendingSubAsk = &permission.AskRequest{ToolName: "bash"}

	next := replyPendingSubAsk(app, true)
	if next.perm != app.perm {
		t.Fatal("replyPendingSubAsk must not replace the perm pointer")
	}
	if app.perm.PendingSubAsk != nil || next.perm.PendingSubAsk != nil {
		t.Fatal("pendingSubAsk lives on perm and must clear on every App copy")
	}
}

func TestApp_SlashThenB_DoesNotToggleTaskPanel(t *testing.T) {
	app := New(subagentAskMockProvider{}, "mock/model", nil)
	m, _ := app.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	app = m.(App)

	for _, r := range []rune{'/', 'b'} {
		m, _ = app.Update(tea.KeyPressMsg{Code: r, Text: string(r)})
		app = m.(App)
	}

	if app.input.Value() != "/b" {
		t.Fatalf("input = %q; want /b", app.input.Value())
	}
	if app.chrome.ShowTaskPanel {
		t.Fatal("bare b after / must not open the task panel")
	}
	if !app.overlay.ShowSlashPicker {
		t.Fatal("slash picker should stay open while filtering")
	}
}

func TestApp_BareB_InsertsIntoInput(t *testing.T) {
	app := New(subagentAskMockProvider{}, "mock/model", nil)
	m, _ := app.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	app = m.(App)

	m, _ = app.Update(tea.KeyPressMsg{Code: 'b', Text: "b"})
	app = m.(App)

	if app.input.Value() != "b" {
		t.Fatalf("input = %q; want b", app.input.Value())
	}
	if app.chrome.ShowTaskPanel {
		t.Fatal("bare b must not open the task panel")
	}
}

func TestApp_LeaderB_OpensTasksWhenIdle(t *testing.T) {
	app := New(subagentAskMockProvider{}, "mock/model", nil)
	m, _ := app.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	app = m.(App)

	m, _ = app.Update(tea.KeyPressMsg{Code: 'x', Mod: tea.ModCtrl})
	app = m.(App)
	if !app.leaderMode {
		t.Fatal("ctrl+x should enter leader mode")
	}

	m, _ = app.Update(tea.KeyPressMsg{Code: 'b', Text: "b"})
	app = m.(App)
	if app.chrome.ShowTaskPanel {
		t.Fatal("idle toggle must not pin an empty Running tasks strip")
	}
	if !app.overlay.Showing(tuioverlay.Tasks) {
		t.Fatal("ctrl+x then b with no active jobs should open /tasks")
	}
	if app.leaderMode {
		t.Fatal("leader mode should clear after the sub-key")
	}
}

func TestApp_CtrlDown_OpensTasksWhenIdle(t *testing.T) {
	app := New(subagentAskMockProvider{}, "mock/model", nil)
	m, _ := app.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	app = m.(App)

	m, _ = app.Update(tea.KeyPressMsg{Code: tea.KeyDown, Mod: tea.ModCtrl})
	app = m.(App)
	if app.chrome.ShowTaskPanel {
		t.Fatal("idle toggle must not pin an empty Running tasks strip")
	}
	if !app.overlay.Showing(tuioverlay.Tasks) {
		t.Fatal("ctrl+down with no active jobs should open /tasks")
	}
}

func TestApp_TaskPanel_AutoHidesWhenIdle(t *testing.T) {
	app := New(subagentAskMockProvider{}, "mock/model", nil)
	m, _ := app.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	app = m.(App)

	app.chrome.ShowTaskPanel = true
	app.chrome.SetTaskJobs([]tuiops.TaskItem{{
		ID: "job-1", Agent: "explore", Status: tuiops.TaskRunning,
	}}, app.width, 0)
	app, _ = setChromeFocus(app, tuichrome.FocusTasks)
	app = app.relayout()

	refreshTaskPanel(app) // nil taskMgr → no active jobs
	if app.chrome.ShowTaskPanel {
		t.Fatal("pinned strip should auto-hide when no running/pending jobs remain")
	}
	if app.chrome.Focus != tuichrome.FocusComposer {
		t.Fatal("auto-hide should return chrome focus to composer")
	}
}
