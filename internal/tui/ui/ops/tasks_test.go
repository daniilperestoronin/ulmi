package ops_test

import (
	"strings"
	"testing"
	"time"

	"github.com/daniilperestoronin/ulmi/internal/theme"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/daniilperestoronin/ulmi/internal/tui/ui/ops"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/status"
)

func TestTasksModel_View_EmptyStateKeepsFrame(t *testing.T) {
	m := ops.NewTasksModel(nil)
	m.SetSize(100, 30)
	out := m.View(theme.CatppuccinMocha)
	if !strings.Contains(ansi.Strip(out), "No sub-agent jobs yet") {
		t.Fatalf("expected empty message, got:\n%s", out)
	}
	assertPickerBorderIntact(t, out)
}

func TestTasksModel_View_ListShowsPersistedFailure(t *testing.T) {
	jobs := []ops.TaskItem{{
		ID: "abc-def-ghi", Agent: "explore", Description: "bg-test",
		Status: ops.TaskFailed, Error: "context canceled",
		StartedAt: time.Now(), FinishedAt: time.Now(),
	}}
	m := ops.NewTasksModel(jobs)
	m.SetSize(100, 30)
	out := m.View(theme.CatppuccinMocha)
	plain := ansi.Strip(out)
	if !containsAll(plain, "failed", "explore", "bg-test", "context canceled") {
		t.Errorf("view missing persisted failure details: %q", plain)
	}
	assertPickerBorderIntact(t, out)
}

func TestTasksModel_View_ProgressPhase(t *testing.T) {
	jobs := []ops.TaskItem{{
		ID: "abc-def", Agent: "implementer", Description: "grade-test",
		Status: ops.TaskRunning, Depth: 2,
		ProgressPhase: "verifying", ProgressDetail: "round 1/2",
		StartedAt: time.Now(),
	}}
	m := ops.NewTasksModel(jobs)
	m.SetSize(100, 30)
	out := ansi.Strip(m.View(theme.CatppuccinMocha))
	if !contains(out, "depth-2 · verifying · round 1/2") {
		t.Errorf("view missing depth-aware progress: %q", out)
	}
}

func TestTasksModel_View_List(t *testing.T) {
	jobs := []ops.TaskItem{
		{ID: "abc-def-ghi", Agent: "explore", Description: "scan", Status: ops.TaskDone},
		{ID: "xyz-123-456", Agent: "verifier", Description: "grade", Status: ops.TaskRunning, StartedAt: time.Now()},
	}
	m := ops.NewTasksModel(jobs)
	m.SetSize(100, 30)
	out := m.View(theme.CatppuccinMocha)
	plain := ansi.Strip(out)
	if !containsAll(plain, "explore", "verifier", "Sub-agent Tasks", "Space peek", "Enter session") {
		t.Errorf("view missing content: %q", plain)
	}
	assertPickerBorderIntact(t, out)
}

func TestTasksModel_View_Detail(t *testing.T) {
	jobs := []ops.TaskItem{{
		ID: "abc-def-ghi", Agent: "explore", Description: "bg-test",
		Status: ops.TaskFailed, Error: "runner failed", Prompt: "find tests",
	}}
	m := ops.NewTasksModel(jobs)
	m.SetSize(100, 30)
	m, _ = m.Update(tea.KeyPressMsg{Code: -1, Text: "i"})
	out := m.View(theme.CatppuccinMocha)
	plain := ansi.Strip(out)
	if !containsAll(plain, "bg-test", "runner failed", "Prompt") {
		t.Errorf("detail view missing content: %q", plain)
	}
	assertPickerBorderIntact(t, out)
}

func TestTasksModel_View_PeekShowsTranscript(t *testing.T) {
	jobs := []ops.TaskItem{{
		ID: "abc-def", Agent: "explore", Status: ops.TaskRunning,
		Transcript: []ops.TaskTranscriptEntry{
			{Kind: ops.TaskEntryToolInvoke, Text: "read"},
			{Kind: ops.TaskEntryAssistant, Text: "scanning"},
		},
	}}
	m := ops.NewTasksModel(jobs)
	m.SetSize(100, 30)
	m, _ = m.Update(tea.KeyPressMsg{Code: -1, Text: "space"})
	out := ansi.Strip(m.View(theme.CatppuccinMocha))
	if !containsAll(out, "Peek", "read", "scanning", "Enter session") {
		t.Errorf("peek view missing transcript: %q", out)
	}
}

func TestTasksModel_Update_EnterOpensSession(t *testing.T) {
	jobs := []ops.TaskItem{{ID: "job-1", Agent: "explore", Status: ops.TaskRunning}}
	m := ops.NewTasksModel(jobs)
	_, cmd := m.Update(tea.KeyPressMsg{Code: -1, Text: "enter"})
	if cmd == nil {
		t.Fatal("expected open-session command")
	}
	msg := cmd()
	open, ok := msg.(status.TaskOpenSessionMsg)
	if !ok {
		t.Fatalf("msg type = %T", msg)
	}
	if open.ID != "job-1" {
		t.Errorf("open ID = %q", open.ID)
	}
}

func TestTasksModel_View_AttachShowsFullResult(t *testing.T) {
	long := strings.Repeat("результат сабагента про файл transcript_test.go. ", 20)
	jobs := []ops.TaskItem{{
		ID: "ff20eebe-1234", Agent: "explore", Status: ops.TaskDone, Result: long,
		Transcript: []ops.TaskTranscriptEntry{
			{Kind: ops.TaskEntryUser, Text: "кратко опиши назначение файла"},
			{Kind: ops.TaskEntryToolInvoke, Text: "read"},
			{Kind: ops.TaskEntryToolResult, Text: "✓ read"},
			{Kind: ops.TaskEntryAssistant, Text: long},
		},
	}}
	m := ops.NewTasksModel(jobs)
	m.SetSize(100, 40)
	if !m.OpenAttach("ff20eebe-1234") {
		t.Fatal("OpenAttach failed")
	}
	out := ansi.Strip(m.View(theme.CatppuccinMocha))
	if !contains(out, "результат сабагента про файл") {
		t.Fatalf("attach missing result body: %q", out)
	}
	// Result must not be collapsed to one truncated picker line.
	if contains(out, "─── Result ───") {
		t.Fatal("duplicate Result section when transcript already has the assistant answer")
	}
	// Scroll should expose more of the long answer.
	for i := 0; i < 30; i++ {
		m, _ = m.Update(tea.KeyPressMsg{Code: -1, Text: "down"})
	}
	scrolled := ansi.Strip(m.View(theme.CatppuccinMocha))
	if !contains(scrolled, "transcript_test.go") {
		t.Fatalf("scrolled attach missing content: %q", scrolled)
	}
}

func TestTasksModel_View_AttachShowsDistinctResult(t *testing.T) {
	jobs := []ops.TaskItem{{
		ID: "abc-def", Agent: "explore", Status: ops.TaskDone,
		Result: "FINAL ANSWER LINE ONE\nFINAL ANSWER LINE TWO WITH MORE DETAIL ABOUT THE MODULE",
		Transcript: []ops.TaskTranscriptEntry{
			{Kind: ops.TaskEntryAssistant, Text: "working…"},
		},
	}}
	m := ops.NewTasksModel(jobs)
	m.SetSize(80, 30)
	if !m.OpenAttach("abc-def") {
		t.Fatal("OpenAttach failed")
	}
	out := ansi.Strip(m.View(theme.CatppuccinMocha))
	if !containsAll(out, "Result", "FINAL ANSWER LINE ONE") {
		t.Fatalf("attach should show distinct result block: %q", out)
	}
	if contains(out, "FINAL ANSWER LINE ONE FINAL ANSWER LINE TWO WITH MORE DETAIL ABOUT THE MODULE…") {
		t.Fatal("result was collapsed/truncated as a single picker line")
	}
}

func TestTasksModel_View_AttachShowsSteerPrompt(t *testing.T) {
	jobs := []ops.TaskItem{{
		ID: "abc-def", Agent: "explore", Status: ops.TaskRunning,
		Transcript: []ops.TaskTranscriptEntry{{Kind: ops.TaskEntryUser, Text: "go"}},
	}}
	m := ops.NewTasksModel(jobs)
	m.SetSize(100, 30)
	if !m.OpenAttach("abc-def") {
		t.Fatal("OpenAttach failed")
	}
	out := ansi.Strip(m.View(theme.CatppuccinMocha))
	if !containsAll(out, "Attach", "> go", "Steer") {
		t.Errorf("attach view missing steer UI: %q", out)
	}
}

func TestTasksModel_Update_AttachSteer(t *testing.T) {
	jobs := []ops.TaskItem{{ID: "job-1", Agent: "explore", Status: ops.TaskRunning}}
	m := ops.NewTasksModel(jobs)
	if !m.OpenAttach("job-1") {
		t.Fatal("OpenAttach failed")
	}
	m, _ = m.Update(tea.KeyPressMsg{Code: -1, Text: "f"})
	m, _ = m.Update(tea.KeyPressMsg{Code: -1, Text: "i"})
	m, _ = m.Update(tea.KeyPressMsg{Code: -1, Text: "x"})
	_, cmd := m.Update(tea.KeyPressMsg{Code: -1, Text: "enter"})
	if cmd == nil {
		t.Fatal("expected steer command")
	}
	msg := cmd()
	steer, ok := msg.(ops.TaskSteerMsg)
	if !ok {
		t.Fatalf("msg type = %T", msg)
	}
	if steer.ID != "job-1" || steer.Text != "fix" {
		t.Errorf("steer = %+v", steer)
	}
}

func TestTasksModel_Update_Closed(t *testing.T) {
	m := ops.NewTasksModel(nil)
	_, cmd := m.Update(tea.KeyPressMsg{Code: -1, Text: "esc"})
	if cmd == nil {
		t.Fatal("expected close command")
	}
	msg := cmd()
	if _, ok := msg.(ops.TasksClosedMsg); !ok {
		t.Fatalf("msg type = %T", msg)
	}
}

func TestTasksModel_Update_TaskEventLive(t *testing.T) {
	m := ops.NewTasksModel([]ops.TaskItem{{
		ID: "job-1", Agent: "explore", Status: ops.TaskRunning,
	}})
	m.SetSize(100, 30)
	if !m.OpenAttach("job-1") {
		t.Fatal("OpenAttach failed")
	}
	ev := ops.TaskEventMsg{Event: ops.TaskEvent{
		Kind: "live",
		Job: ops.TaskItem{
			ID: "job-1", Agent: "explore", Status: ops.TaskRunning,
			Transcript: []ops.TaskTranscriptEntry{{Kind: ops.TaskEntryToolInvoke, Text: "bash"}},
		},
		Entry: ops.TaskTranscriptEntry{Kind: ops.TaskEntryToolInvoke, Text: "bash"},
	}}
	updated, _ := m.Update(ev)
	out := ansi.Strip(updated.View(theme.CatppuccinMocha))
	if !contains(out, "bash") {
		t.Fatalf("attach view after live event = %q", out)
	}
}

func TestTasksModel_View_TreeIndentAndDescendants(t *testing.T) {
	jobs := []ops.TaskItem{
		{ID: "root", Agent: "explore", Description: "scan", Status: ops.TaskDone, Depth: 0},
		{ID: "child", Agent: "implementer", Description: "fix", ParentJobID: "root", Status: ops.TaskRunning,
			Depth: 1, ProgressPhase: "implementing", ProgressDetail: "round 1/2", StartedAt: time.Now()},
		{ID: "grand", Agent: "verifier", Description: "check", ParentJobID: "child", Status: ops.TaskPending, Depth: 2},
	}
	m := ops.NewTasksModel(jobs)
	m.SetSize(120, 30)
	out := ansi.Strip(m.View(theme.CatppuccinMocha))
	if !containsAll(out, "explore (+2)", "└─", "implementer (+1)", "verifier") {
		t.Errorf("tree view missing hierarchy markers: %q", out)
	}
	if !contains(out, "depth-1 · implementing · round 1/2") {
		t.Errorf("missing depth-aware progress: %q", out)
	}
	// Name precedes status (Claude/Codex-style row).
	exploreIdx := strings.Index(out, "explore (+2)")
	doneIdx := strings.Index(out[exploreIdx:], "done")
	if exploreIdx < 0 || doneIdx < 0 {
		t.Fatalf("expected explore then done on same row: %q", out)
	}
	assertPickerBorderIntact(t, m.View(theme.CatppuccinMocha))
}

func TestTasksModel_View_ListNameBeforeStatus(t *testing.T) {
	jobs := []ops.TaskItem{{
		ID: "abc", Agent: "explore", Description: "scan", Status: ops.TaskRunning, StartedAt: time.Now(),
	}}
	m := ops.NewTasksModel(jobs)
	m.SetSize(100, 30)
	out := ansi.Strip(m.View(theme.CatppuccinMocha))
	nameIdx := strings.Index(out, "explore")
	statusIdx := strings.Index(out, "running")
	if nameIdx < 0 || statusIdx < 0 || nameIdx > statusIdx {
		t.Fatalf("expected agent name before status, got: %q", out)
	}
}

func TestTasksModel_View_AttachBreadcrumb(t *testing.T) {
	jobs := []ops.TaskItem{
		{ID: "root", Agent: "explore", Status: ops.TaskDone},
		{ID: "child", Agent: "implementer", ParentJobID: "root", Status: ops.TaskRunning,
			Transcript: []ops.TaskTranscriptEntry{{Kind: ops.TaskEntryUser, Text: "go"}},
		},
	}
	m := ops.NewTasksModel(jobs)
	m.SetSize(100, 30)
	if !m.OpenAttach("child") {
		t.Fatal("OpenAttach failed")
	}
	out := ansi.Strip(m.View(theme.CatppuccinMocha))
	if !contains(out, "main › explore › implementer") {
		t.Errorf("attach missing breadcrumb: %q", out)
	}
}

func TestTasksModel_View_PeekDepthProgress(t *testing.T) {
	jobs := []ops.TaskItem{{
		ID: "job-1", Agent: "implementer", Status: ops.TaskRunning, Depth: 2,
		ProgressPhase: "verifying", ProgressDetail: "round 1/2",
		Transcript: []ops.TaskTranscriptEntry{{Kind: ops.TaskEntryAssistant, Text: "working"}},
	}}
	m := ops.NewTasksModel(jobs)
	m.SetSize(100, 30)
	m, _ = m.Update(tea.KeyPressMsg{Code: -1, Text: "space"})
	out := ansi.Strip(m.View(theme.CatppuccinMocha))
	if !contains(out, "depth-2 · verifying · round 1/2") {
		t.Errorf("peek missing depth progress: %q", out)
	}
}

func TestTasksModel_View_DetailShowsPathAndDepth(t *testing.T) {
	jobs := []ops.TaskItem{
		{ID: "root", Agent: "explore", Status: ops.TaskDone},
		{ID: "child", Agent: "verifier", ParentJobID: "root", Depth: 1, Status: ops.TaskDone, Prompt: "check"},
	}
	m := ops.NewTasksModel(jobs)
	m.SetSize(100, 30)
	m, _ = m.Update(tea.KeyPressMsg{Code: -1, Text: "down"})
	m, _ = m.Update(tea.KeyPressMsg{Code: -1, Text: "i"})
	out := ansi.Strip(m.View(theme.CatppuccinMocha))
	if !containsAll(out, "Path:", "main › explore › verifier", "Depth:", "1") {
		t.Errorf("detail missing path/depth: %q", out)
	}
}

func containsAll(s string, parts ...string) bool {
	for _, p := range parts {
		if !contains(s, p) {
			return false
		}
	}
	return true
}

func contains(s, sub string) bool {
	return len(sub) == 0 || strings.Contains(s, sub)
}
