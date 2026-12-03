package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	tuichrome "github.com/daniilperestoronin/ulmi/internal/tui/chrome"
	tuioverlay "github.com/daniilperestoronin/ulmi/internal/tui/overlay"
	tuiops "github.com/daniilperestoronin/ulmi/internal/tui/ui/ops"
	tuistatus "github.com/daniilperestoronin/ulmi/internal/tui/ui/status"
)

func TestApp_Tab_CyclesChromeFocus(t *testing.T) {
	app := newQueueTestApp()
	app.turn.Queue.Enqueue("queued")
	app.chrome.ShowTaskPanel = true
	refreshQueuePanel(app)
	app.chrome.SetTaskJobs([]tuiops.TaskItem{{
		Agent:  "bash-runner",
		Status: tuiops.TaskRunning,
	}}, app.width, 0)
	app.chrome.SyncPanelFocus(app.turn.Queue.Len())
	app = app.relayout()

	if app.chrome.Focus != tuichrome.FocusComposer {
		t.Fatal("default focus should be composer")
	}

	m, _ := app.Update(tea.KeyPressMsg{Code: tea.KeyTab, Text: "tab"})
	app = m.(App)
	if app.chrome.Focus != tuichrome.FocusQueue {
		t.Fatalf("tab from composer → queue, got %v", app.chrome.Focus)
	}
	if !app.chrome.QueuePanel.Focused() || app.chrome.TaskPanel.Focused() {
		t.Fatal("only queue should be focused")
	}

	m, _ = app.Update(tea.KeyPressMsg{Code: tea.KeyTab, Text: "tab"})
	app = m.(App)
	if app.chrome.Focus != tuichrome.FocusTasks {
		t.Fatalf("tab from queue → tasks, got %v", app.chrome.Focus)
	}
	if app.chrome.QueuePanel.Focused() || !app.chrome.TaskPanel.Focused() {
		t.Fatal("only tasks should be focused")
	}

	m, _ = app.Update(tea.KeyPressMsg{Code: tea.KeyTab, Text: "tab"})
	app = m.(App)
	if app.chrome.Focus != tuichrome.FocusComposer {
		t.Fatalf("tab from tasks → composer, got %v", app.chrome.Focus)
	}
	if app.chrome.QueuePanel.Focused() || app.chrome.TaskPanel.Focused() {
		t.Fatal("composer focus should clear strip focus")
	}
}

func TestApp_TaskPanelVisible_DoesNotStealArrows(t *testing.T) {
	app := newQueueTestApp()
	app.chrome.ShowTaskPanel = true
	app.chrome.SetTaskJobs([]tuiops.TaskItem{
		{Agent: "a", Status: tuiops.TaskRunning},
		{Agent: "b", Status: tuiops.TaskPending},
	}, app.width, 0)
	app.chrome.SyncPanelFocus(app.turn.Queue.Len())
	app.input.SetValue("draft")
	app = app.relayout()

	before := app.chrome.TaskPanel.Cursor()
	m, _ := app.Update(tea.KeyPressMsg{Code: tea.KeyDown, Text: "down"})
	app = m.(App)
	if app.chrome.TaskPanel.Cursor() != before {
		t.Fatal("↓ must not move task cursor while composer has focus")
	}
	if app.chrome.Focus != tuichrome.FocusComposer {
		t.Fatal("↓ must not steal chrome focus from composer with draft text")
	}
	if app.input.Value() != "draft" {
		t.Fatalf("draft should remain, got %q", app.input.Value())
	}
}

func TestApp_FocusedTasks_ArrowsNavigate(t *testing.T) {
	app := newQueueTestApp()
	app.chrome.ShowTaskPanel = true
	app.chrome.SetTaskJobs([]tuiops.TaskItem{
		{Agent: "a", Status: tuiops.TaskRunning},
		{Agent: "b", Status: tuiops.TaskPending},
	}, app.width, 0)
	app, _ = setChromeFocus(app, tuichrome.FocusTasks)
	app = app.relayout()

	m, _ := app.Update(tea.KeyPressMsg{Code: tea.KeyDown, Text: "down"})
	app = m.(App)
	if app.chrome.TaskPanel.Cursor() != 1 {
		t.Fatalf("cursor = %d, want 1", app.chrome.TaskPanel.Cursor())
	}
}

func TestApp_Esc_FromTasksReturnsComposer(t *testing.T) {
	app := newQueueTestApp()
	app.chrome.ShowTaskPanel = true
	app.chrome.SetTaskJobs([]tuiops.TaskItem{{
		Agent:  "explore",
		Status: tuiops.TaskRunning,
	}}, app.width, 0)
	app, _ = setChromeFocus(app, tuichrome.FocusTasks)

	m, cmd := app.Update(tea.KeyPressMsg{Code: tea.KeyEscape, Text: "esc"})
	app = m.(App)
	if cmd == nil {
		t.Fatal("expected dismiss cmd")
	}
	m, _ = app.Update(cmd())
	app = m.(App)
	if app.chrome.Focus != tuichrome.FocusComposer {
		t.Fatal("esc should return focus to composer")
	}
	if !app.chrome.ShowTaskPanel {
		t.Fatal("esc must not close the task panel")
	}
}

func TestApp_TaskPanel_SurvivesOpenOverlayAndClose(t *testing.T) {
	app := newQueueTestApp()
	app.chrome.ShowTaskPanel = true
	app.chrome.SetTaskJobs([]tuiops.TaskItem{{
		ID:     "job-1",
		Agent:  "implementer",
		Status: tuiops.TaskRunning,
	}}, app.width, 0)
	app.chrome.SyncPanelFocus(app.turn.Queue.Len())
	app = app.relayout()
	panelH := pinnedPanelHeight(app)
	if panelH == 0 {
		t.Fatal("expected pinned task panel height before opening overlay")
	}

	m, _ := app.Update(tuistatus.TaskPanelOpenOverlayMsg{})
	app = m.(App)
	if !app.overlay.Showing(tuioverlay.Tasks) {
		t.Fatal("overlay should open")
	}
	if !app.chrome.ShowTaskPanel {
		t.Fatal("pinned task panel must stay pending while /tasks is open")
	}
	if got := pinnedPanelHeight(app); got != 0 {
		t.Fatalf("pinnedPanelHeight = %d, want 0 while a window is open", got)
	}

	m, _ = app.Update(tuiops.TasksClosedMsg{})
	app = m.(App)
	if app.overlay.Showing(tuioverlay.Tasks) {
		t.Fatal("overlay should close")
	}
	// refreshTaskPanel reloads from taskMgr; with no active jobs the strip auto-hides.
	if app.chrome.ShowTaskPanel {
		t.Fatal("expected auto-hide after /tasks close when no active jobs remain")
	}
	if got := pinnedPanelHeight(app); got != 0 {
		t.Fatalf("pinnedPanelHeight = %d, want 0 after idle auto-hide", got)
	}
}

func TestApp_TaskPanel_EnterOpensSessionFocus(t *testing.T) {
	app := newQueueTestApp()
	app.chrome.ShowTaskPanel = true
	app.chrome.SetTaskJobs([]tuiops.TaskItem{{
		ID:     "job-1",
		Agent:  "implementer",
		Status: tuiops.TaskRunning,
		Prompt: "fix it",
	}}, app.width, 0)
	app, _ = setChromeFocus(app, tuichrome.FocusTasks)
	app = app.relayout()

	m, cmd := app.Update(tea.KeyPressMsg{Code: tea.KeyEnter, Text: "enter"})
	app = m.(App)
	if cmd == nil {
		t.Fatal("expected open-session cmd")
	}
	m, _ = app.Update(cmd())
	app = m.(App)
	if app.focus.JobID != "job-1" {
		t.Fatalf("focusedJobID = %q, want job-1", app.focus.JobID)
	}
	content := app.View().Content
	if !strings.Contains(content, "main › implementer") {
		t.Fatalf("session view missing breadcrumb:\n%s", content)
	}
	if !strings.Contains(content, "fix it") {
		t.Fatalf("session view missing prompt:\n%s", content)
	}
}

func TestApp_ChromeFocus_TypingSwallowedWhenStripFocused(t *testing.T) {
	app := newQueueTestApp()
	app.turn.Queue.Enqueue("item")
	app, _ = setChromeFocus(app, tuichrome.FocusQueue)
	refreshQueuePanel(app)
	app = app.relayout()

	m, _ := app.Update(tea.KeyPressMsg{Code: 'z', Text: "z"})
	app = m.(App)
	if strings.Contains(app.input.Value(), "z") {
		t.Fatal("typing while queue focused must not reach composer")
	}
}
