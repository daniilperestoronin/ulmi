package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"

	tuiops "github.com/daniilperestoronin/ulmi/internal/tui/ui/ops"
)

func TestChrome_TaskListen_OnChromeState(t *testing.T) {
	t.Parallel()

	app := New(streamBufMockProvider{}, "ollama/qwen3", nil)
	if app.chrome.TaskListenOn || app.chrome.TaskEvents != nil {
		t.Fatal("new chrome must not start a task listen loop")
	}
	ch := make(chan tea.Msg)
	app.chrome.TaskEvents = ch
	app.chrome.TaskListenOn = true
	orig := app.chrome

	m, _ := app.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	next, ok := m.(App)
	if !ok {
		t.Fatal("Update must return App")
	}
	if next.chrome != orig {
		t.Fatal("Update must alias chromeState")
	}
	if !next.chrome.TaskListenOn || next.chrome.TaskEvents != ch {
		t.Fatal("task listen fields must live on chromeState")
	}
}

func TestApp_Chrome_UpdateAliasesChromeState(t *testing.T) {
	t.Parallel()

	app := newQueueTestApp()
	app.chrome.ShowTaskPanel = true
	app.chrome.SetTaskJobs([]tuiops.TaskItem{{
		ID: "job-1", Agent: "explore", Status: tuiops.TaskRunning,
	}}, app.width, 0)
	chrome := app.chrome
	cursor := app.chrome.TaskPanel.Cursor()

	m, _ := app.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	next, ok := m.(App)
	if !ok {
		t.Fatal("Update must return App")
	}
	if next.chrome != chrome {
		t.Fatal("Update must alias chromeState, not clone it")
	}
	if !next.chrome.ShowTaskPanel {
		t.Fatal("showTaskPanel must survive a subsequent Update")
	}
	if next.chrome.TaskPanel.Cursor() != cursor {
		t.Fatalf("task panel cursor = %d, want %d", next.chrome.TaskPanel.Cursor(), cursor)
	}

	m, _ = next.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	after := m.(App)
	if after.chrome != chrome {
		t.Fatal("second Update must still alias the same chromeState")
	}
	if !after.chrome.ShowTaskPanel {
		t.Fatal("showTaskPanel must survive a second Update")
	}
}
