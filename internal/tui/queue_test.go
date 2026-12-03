package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/daniilperestoronin/ulmi/internal/llm"
	tuichrome "github.com/daniilperestoronin/ulmi/internal/tui/chrome"
	tuioverlay "github.com/daniilperestoronin/ulmi/internal/tui/overlay"
	"github.com/daniilperestoronin/ulmi/internal/tui/proj"
	tueturn "github.com/daniilperestoronin/ulmi/internal/tui/turn"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/composer"
	tuiops "github.com/daniilperestoronin/ulmi/internal/tui/ui/ops"
	tuistatus "github.com/daniilperestoronin/ulmi/internal/tui/ui/status"
)

func newQueueTestApp() App {
	app := New(nil, "test/model", nil)
	app.width = 80
	app.height = 24
	app = app.relayout()
	return app
}

func TestApp_HandleSend_QueuesWhileStreaming(t *testing.T) {
	app := newQueueTestApp()
	app.turn.Stream.Streaming = true

	m, cmd := handleSend(app, "follow up later")
	app = m.(App)
	if cmd != nil {
		t.Fatal("enqueue should not start a stream cmd")
	}
	if app.turn.Queue.Len() != 1 {
		t.Fatalf("queue len = %d, want 1", app.turn.Queue.Len())
	}
	if app.turn.Queue.Items[0].Text != "follow up later" {
		t.Fatalf("queued text = %q", app.turn.Queue.Items[0].Text)
	}
	if !strings.Contains(app.chrome.QueuePanel.View(app.Theme()), "follow up later") {
		t.Fatalf("queue panel missing text:\n%s", app.chrome.QueuePanel.View(app.Theme()))
	}
	if strings.Contains(app.chat.View(app.Theme()), "Queued message") {
		t.Fatal("queue ack should not appear in chat")
	}
}

func TestApp_HandleSend_QueuesWhileToolRunning(t *testing.T) {
	app := newQueueTestApp()
	app.turn.Stream.ToolRunning = true

	m, _ := handleSend(app, "after tools")
	app = m.(App)
	if app.turn.Queue.Len() != 1 {
		t.Fatalf("queue len = %d, want 1", app.turn.Queue.Len())
	}
}

func TestApp_HandleSend_QueuesWhileToolRunningSoft(t *testing.T) {
	app := newQueueTestApp()
	app.turn.Stream.ToolRunningSoft = true

	m, _ := handleSend(app, "soft queue")
	app = m.(App)
	if app.turn.Queue.Len() != 1 {
		t.Fatalf("queue len = %d, want 1", app.turn.Queue.Len())
	}
}

func TestApp_HandleSend_IdleDoesNotQueue(t *testing.T) {
	app := newQueueTestApp()

	m, _ := handleSend(app, "normal prompt")
	app = m.(App)
	if app.turn.Queue.Len() != 0 {
		t.Fatalf("idle send must not queue, len=%d", app.turn.Queue.Len())
	}
}

func TestApp_HandleSend_WhitespaceNotQueued(t *testing.T) {
	app := newQueueTestApp()
	app.turn.Stream.Streaming = true

	m, _ := handleSend(app, "   \n\t  ")
	app = m.(App)
	if app.turn.Queue.Len() != 0 {
		t.Fatalf("whitespace must not enqueue, len=%d", app.turn.Queue.Len())
	}
}

func TestApp_HandleSend_FIFOOrder(t *testing.T) {
	app := newQueueTestApp()
	app.turn.Stream.Streaming = true

	for _, text := range []string{"first", "second", "third"} {
		m, _ := handleSend(app, text)
		app = m.(App)
	}
	if app.turn.Queue.Len() != 3 {
		t.Fatalf("len = %d, want 3", app.turn.Queue.Len())
	}
	got := make([]string, 0, 3)
	for _, item := range app.turn.Queue.Snapshot() {
		got = append(got, item.Text)
	}
	want := []string{"first", "second", "third"}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("order[%d] = %q, want %q (full=%v)", i, got[i], want[i], got)
		}
	}
}

func TestApp_HandleSend_BusySafeSlashStillRuns(t *testing.T) {
	app := newQueueTestApp()
	app.width = 100
	app.height = 30
	app = app.relayout()
	app.turn.Stream.Streaming = true

	m, _ := handleSend(app, "/help")
	app = m.(App)
	if app.turn.Queue.Len() != 0 {
		t.Fatal("/help must not be queued")
	}
	if !app.overlay.Showing(tuioverlay.Help) {
		t.Fatal("expected /help to open help overlay while busy")
	}
}

func TestApp_HandleSend_BusyUnsafeSlashRejected(t *testing.T) {
	app := newQueueTestApp()
	app.turn.Stream.Streaming = true
	app.sess.History = []llm.Message{{Role: llm.RoleUser, Content: "keep"}}
	app = app.relayout()

	m, _ := handleSend(app, "/new")
	app = m.(App)
	if app.turn.Queue.Len() != 0 {
		t.Fatal("/new must not be queued")
	}
	if len(app.sess.History) != 1 {
		t.Fatal("/new must not clear history while busy")
	}
	view := app.chat.View(app.Theme())
	if !strings.Contains(view, "unavailable while the agent is busy") {
		t.Fatalf("expected busy rejection, got:\n%s", view)
	}
}

func TestApp_HandleSend_QueueFullToast(t *testing.T) {
	app := newQueueTestApp()
	app.turn.Stream.Streaming = true
	for range tueturn.MaxSendQueue {
		m, _ := handleSend(app, "msg")
		app = m.(App)
	}
	m, cmd := handleSend(app, "overflow")
	app = m.(App)
	if app.turn.Queue.Len() != tueturn.MaxSendQueue {
		t.Fatalf("len = %d, want %d", app.turn.Queue.Len(), tueturn.MaxSendQueue)
	}
	if !app.chrome.Toast.Alive() {
		t.Fatal("expected queue-full toast")
	}
	if cmd == nil {
		t.Fatal("expected clearToast cmd")
	}
}

func TestApp_QueuePopEdit_AndDelete(t *testing.T) {
	app := newQueueTestApp()
	app.turn.Stream.Streaming = true // keep idle-dequeue from firing on cancel
	app.turn.Queue.Enqueue("one")
	app.turn.Queue.Enqueue("two")
	refreshQueuePanel(app)

	m, _ := handleQueuePopEdit(app)
	app = m.(App)
	if app.input.Value() != "two" {
		t.Fatalf("input = %q, want two", app.input.Value())
	}
	if app.turn.Queue.Len() != 2 {
		t.Fatalf("queue len = %d, want 2 (slot kept)", app.turn.Queue.Len())
	}
	if !app.turn.Queue.IsEditing() {
		t.Fatal("pop-edit should start an edit session")
	}
	if !app.chrome.QueuePanel.HasEditing() {
		t.Fatal("panel should mark the edit slot")
	}

	// Cancel edit; slot text stays, edit marker clears.
	m, _ = handleQueueEditCancel(app)
	app = m.(App)
	if app.turn.Queue.Len() != 2 {
		t.Fatalf("cancel should keep slot, len=%d", app.turn.Queue.Len())
	}
	if app.chrome.QueuePanel.HasEditing() {
		t.Fatal("panel should clear editing marker after cancel")
	}

	m, _ = handleQueueDelete(app, 0)
	app = m.(App)
	if app.turn.Queue.Len() != 1 {
		t.Fatalf("queue len = %d after delete, want 1", app.turn.Queue.Len())
	}
}

func TestApp_HandleQueueEdit_KeepsSlotMarked(t *testing.T) {
	app := newQueueTestApp()
	app.turn.Queue.Enqueue("a")
	app.turn.Queue.Enqueue("b")
	app.turn.Queue.Enqueue("c")
	refreshQueuePanel(app)

	m, _ := handleQueueEdit(app, tuistatus.QueueEditMsg{Index: 1, Text: "b"})
	app = m.(App)
	if app.input.Value() != "b" {
		t.Fatalf("input = %q, want b", app.input.Value())
	}
	if app.turn.Queue.Len() != 3 {
		t.Fatalf("len = %d, want 3 (slot kept)", app.turn.Queue.Len())
	}
	if app.turn.Queue.Items[0].Text != "a" || app.turn.Queue.Items[1].Text != "b" || app.turn.Queue.Items[2].Text != "c" {
		t.Fatalf("items = %#v", app.turn.Queue.Items)
	}
	if !app.turn.Queue.IsEditing() {
		t.Fatal("expected edit session")
	}
	if app.turn.Queue.Occupied() != 3 {
		t.Fatalf("occupied = %d, want 3", app.turn.Queue.Occupied())
	}
	if idx, ok := app.turn.Queue.EditSlot(); !ok || idx != 1 {
		t.Fatalf("editSlot = %d, %v", idx, ok)
	}
	if !app.chrome.QueuePanel.HasEditing() {
		t.Fatal("panel should mark editing slot")
	}
	if app.chrome.QueuePanel.Cursor() != 1 {
		t.Fatalf("cursor = %d, want 1", app.chrome.QueuePanel.Cursor())
	}
	if app.chrome.Focus != tuichrome.FocusComposer {
		t.Fatal("edit should return chrome focus to composer")
	}
}

func TestApp_HandleSend_EditRestoresOriginalSlot(t *testing.T) {
	app := newQueueTestApp()
	app.turn.Stream.Streaming = true
	app.turn.Queue.Enqueue("a")
	app.turn.Queue.Enqueue("b")
	app.turn.Queue.Enqueue("c")
	refreshQueuePanel(app)

	m, _ := handleQueueEdit(app, tuistatus.QueueEditMsg{Index: 0, Text: "a"})
	app = m.(App)
	m, _ = handleSend(app, "a edited")
	app = m.(App)
	if app.turn.Queue.IsEditing() {
		t.Fatal("edit should end after commit")
	}
	got := []string{
		app.turn.Queue.Items[0].Text,
		app.turn.Queue.Items[1].Text,
		app.turn.Queue.Items[2].Text,
	}
	want := []string{"a edited", "b", "c"}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("order = %v, want %v", got, want)
		}
	}
}

func TestApp_DequeueNextSend_BlockedWhileEditing(t *testing.T) {
	app := newQueueTestApp()
	app.turn.Queue.Enqueue("first")
	app.turn.Queue.Enqueue("second")
	refreshQueuePanel(app)

	m, _ := handleQueueEdit(app, tuistatus.QueueEditMsg{Index: 1, Text: "second"})
	app = m.(App)
	app, dq := dequeueNextSend(app)
	if dq != nil {
		t.Fatal("dequeue must be blocked while editing")
	}
	if app.turn.Queue.Len() != 2 || app.turn.Queue.Items[0].Text != "first" || app.turn.Queue.Items[1].Text != "second" {
		t.Fatalf("queue should keep both slots, got %#v", app.turn.Queue.Items)
	}
}

func TestApp_StreamDone_DoesNotDrainWhileEditing(t *testing.T) {
	app := newQueueTestApp()
	app.turn.Stream.Streaming = true
	app.chat.AddMessage("assistant", "done")
	app.turn.Queue.Enqueue("next turn")
	refreshQueuePanel(app)
	m, _ := handleQueuePopEdit(app)
	app = m.(App)

	m, cmd := app.Update(streamDoneMsg{})
	app = m.(App)
	if app.turn.Stream.Streaming {
		t.Fatal("streaming should end after streamDoneMsg")
	}
	if !app.turn.Queue.IsEditing() {
		t.Fatal("edit session should survive stream done")
	}
	if app.turn.Queue.Occupied() != 1 {
		t.Fatalf("occupied = %d, want 1", app.turn.Queue.Occupied())
	}
	// Batch must not include a SendMsg for the edited item.
	found := false
	var walk func(tea.Cmd)
	walk = func(c tea.Cmd) {
		if c == nil || found {
			return
		}
		msg := c()
		switch v := msg.(type) {
		case composer.SendMsg:
			found = true
		case tea.BatchMsg:
			for _, sub := range v {
				walk(sub)
			}
		}
	}
	walk(cmd)
	if found {
		t.Fatal("must not dequeue while a queue edit is in progress")
	}

	// Commit after idle → message returns to slot and is then sent.
	m, cmd = handleSend(app, "next turn edited")
	app = m.(App)
	if cmd == nil {
		t.Fatal("expected SendMsg after commit while idle")
	}
	msg := cmd()
	send, ok := msg.(composer.SendMsg)
	if !ok || send.Text != "next turn edited" {
		t.Fatalf("SendMsg = %#v", msg)
	}
}

func TestApp_DequeueNextSend_RemovesHead(t *testing.T) {
	app := newQueueTestApp()
	app.turn.Queue.Enqueue("first")
	app.turn.Queue.Enqueue("second")
	refreshQueuePanel(app)

	app, cmd := dequeueNextSend(app)
	if cmd == nil {
		t.Fatal("expected dequeue cmd")
	}
	if app.turn.Queue.Len() != 1 || app.turn.Queue.Items[0].Text != "second" {
		t.Fatalf("queue after dequeue = %#v", app.turn.Queue.Items)
	}
	if app.chrome.QueuePanel.Height() == 0 {
		t.Fatal("panel should still show remaining item")
	}
	msg := cmd()
	send, ok := msg.(composer.SendMsg)
	if !ok || send.Text != "first" {
		t.Fatalf("SendMsg = %#v", msg)
	}
}

func TestApp_StreamDone_DrainsQueuedSend(t *testing.T) {
	app := newQueueTestApp()
	app.turn.Stream.Streaming = true
	app.chat.AddMessage("assistant", "done")
	app.turn.Queue.Enqueue("next turn")
	refreshQueuePanel(app)

	m, cmd := app.Update(streamDoneMsg{})
	app = m.(App)
	if app.turn.Stream.Streaming {
		t.Fatal("streaming should end after streamDoneMsg")
	}
	if app.turn.Queue.Len() != 0 {
		t.Fatalf("queue should drain on stream done, len=%d", app.turn.Queue.Len())
	}
	if cmd == nil {
		t.Fatal("expected batch cmd with queued SendMsg")
	}
	// Batch may wrap multiple cmds; execute until we see SendMsg.
	found := false
	var walk func(tea.Cmd)
	walk = func(c tea.Cmd) {
		if c == nil || found {
			return
		}
		msg := c()
		switch v := msg.(type) {
		case composer.SendMsg:
			if v.Text == "next turn" {
				found = true
			}
		case tea.BatchMsg:
			for _, sub := range v {
				walk(sub)
			}
		}
	}
	walk(cmd)
	if !found {
		t.Fatal("expected SendMsg{Text: next turn} after stream done")
	}
}

func TestApp_KeyUp_PopsQueueWhenComposerEmpty(t *testing.T) {
	app := newQueueTestApp()
	app.turn.Queue.Enqueue("queued-prompt")
	refreshQueuePanel(app)
	app = app.relayout()

	m, _ := app.Update(tea.KeyPressMsg{Code: tea.KeyUp, Text: "up"})
	app = m.(App)
	if app.input.Value() != "queued-prompt" {
		t.Fatalf("input = %q, want queued-prompt", app.input.Value())
	}
	if app.turn.Queue.Len() != 1 {
		t.Fatalf("queue should keep slot after pop-edit, len=%d", app.turn.Queue.Len())
	}
	if !app.turn.Queue.IsEditing() {
		t.Fatal("↑ should start queue edit session")
	}
	if !app.chrome.QueuePanel.HasEditing() {
		t.Fatal("panel should show editing marker")
	}
}

func TestApp_QueueEdit_SoleItemKeepsPanel(t *testing.T) {
	app := newQueueTestApp()
	app.turn.Stream.Streaming = true
	app.turn.Queue.Enqueue("only")
	refreshQueuePanel(app)
	if app.chrome.QueuePanel.Height() == 0 {
		t.Fatal("panel should be visible before edit")
	}

	m, _ := handleQueuePopEdit(app)
	app = m.(App)
	if app.chrome.QueuePanel.Height() == 0 {
		t.Fatal("panel must stay visible while editing the sole item")
	}
	if !strings.Contains(app.chrome.QueuePanel.View(app.Theme()), "editing ·") {
		t.Fatalf("expected editing marker, got:\n%s", app.chrome.QueuePanel.View(app.Theme()))
	}
}

func TestApp_KeyEsc_CancelsQueueEdit(t *testing.T) {
	app := newQueueTestApp()
	app.turn.Stream.Streaming = true // keep idle-dequeue from firing on cancel
	app.turn.Queue.Enqueue("keep")
	refreshQueuePanel(app)
	app = app.relayout()

	m, _ := handleQueuePopEdit(app)
	app = m.(App)
	m, _ = app.Update(tea.KeyPressMsg{Code: tea.KeyEscape, Text: "esc"})
	app = m.(App)
	if app.turn.Queue.IsEditing() {
		t.Fatal("esc should cancel edit")
	}
	if app.turn.Queue.Len() != 1 || app.turn.Queue.Items[0].Text != "keep" {
		t.Fatalf("original should be restored, got %#v", app.turn.Queue.Items)
	}
	if app.input.Value() != "" {
		t.Fatalf("composer should clear on cancel, got %q", app.input.Value())
	}
}

func TestApp_KeyDown_FocusesQueueWhenComposerEmpty(t *testing.T) {
	app := newQueueTestApp()
	app.turn.Queue.Enqueue("item")
	refreshQueuePanel(app)
	app = app.relayout()

	m, _ := app.Update(tea.KeyPressMsg{Code: tea.KeyDown, Text: "down"})
	app = m.(App)
	if app.chrome.Focus != tuichrome.FocusQueue {
		t.Fatal("↓ should focus queue strip when composer empty")
	}
	if !app.chrome.QueuePanel.Focused() {
		t.Fatal("panel Focused() should be true")
	}
}

func TestApp_KeyD_DeletesLastWhenComposerEmpty(t *testing.T) {
	app := newQueueTestApp()
	app.turn.Queue.Enqueue("keep")
	app.turn.Queue.Enqueue("drop")
	refreshQueuePanel(app)
	app = app.relayout()

	m, _ := app.Update(tea.KeyPressMsg{Text: "d"})
	app = m.(App)
	if app.turn.Queue.Len() != 1 || app.turn.Queue.Items[0].Text != "keep" {
		t.Fatalf("queue after d = %#v", app.turn.Queue.Items)
	}
}

func TestApp_QueueFocus_EscUnfocuses(t *testing.T) {
	app := newQueueTestApp()
	app.turn.Queue.Enqueue("item")
	app, _ = setChromeFocus(app, tuichrome.FocusQueue)
	refreshQueuePanel(app)
	app = app.relayout()

	m, cmd := app.Update(tea.KeyPressMsg{Code: tea.KeyEscape, Text: "esc"})
	app = m.(App)
	if cmd == nil {
		t.Fatal("expected ChromeFocusDismissMsg cmd")
	}
	m, _ = app.Update(cmd())
	app = m.(App)
	if app.chrome.Focus != tuichrome.FocusComposer {
		t.Fatal("esc should dismiss queue focus to composer")
	}
	if app.turn.Queue.Len() != 1 {
		t.Fatal("esc must not delete queued items")
	}
}

func TestApp_QueueFocus_EnterEditsSelected(t *testing.T) {
	app := newQueueTestApp()
	app.turn.Queue.Enqueue("a")
	app.turn.Queue.Enqueue("b")
	app, _ = setChromeFocus(app, tuichrome.FocusQueue)
	refreshQueuePanel(app)
	// Move cursor to second item via panel, then Enter through App.Update.
	panel, _ := app.chrome.QueuePanel.Update(tea.KeyPressMsg{Code: tea.KeyDown, Text: "down"})
	app.chrome.QueuePanel = panel
	app = app.relayout()

	m, cmd := app.Update(tea.KeyPressMsg{Code: tea.KeyEnter, Text: "enter"})
	app = m.(App)
	if cmd == nil {
		t.Fatal("expected QueueEditMsg cmd")
	}
	m, _ = app.Update(cmd())
	app = m.(App)
	if app.input.Value() != "b" {
		t.Fatalf("input = %q, want b", app.input.Value())
	}
	if app.turn.Queue.Len() != 2 || app.turn.Queue.Items[0].Text != "a" || app.turn.Queue.Items[1].Text != "b" {
		t.Fatalf("queue = %#v", app.turn.Queue.Items)
	}
	if !app.turn.Queue.IsEditing() {
		t.Fatal("expected edit session")
	}
}

func TestApp_KeyUp_DoesNotPopWhenComposerHasText(t *testing.T) {
	app := newQueueTestApp()
	app.turn.Queue.Enqueue("queued")
	refreshQueuePanel(app)
	app.input.SetValue("draft")
	app = app.relayout()

	m, _ := app.Update(tea.KeyPressMsg{Code: tea.KeyUp, Text: "up"})
	app = m.(App)
	if app.turn.Queue.Len() != 1 {
		t.Fatalf("↑ with draft must not pop queue, len=%d", app.turn.Queue.Len())
	}
	if app.input.Value() != "draft" {
		// Without history navigator, ↑ may move cursor or leave draft.
		// Either way it must not replace draft with queued text.
		if app.input.Value() == "queued" {
			t.Fatal("↑ replaced draft with queued text")
		}
	}
}

func TestApp_CtrlC_PreservesQueue(t *testing.T) {
	app := newQueueTestApp()
	app.turn.Stream.Streaming = true
	app.turn.Queue.Enqueue("keep-me")
	refreshQueuePanel(app)

	m, _ := app.Update(tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})
	app = m.(App)
	if app.turn.Queue.Len() != 1 {
		t.Fatalf("queue should survive interrupt, len=%d", app.turn.Queue.Len())
	}
}

func TestApp_PinnedPanelViews_QueueAboveTasks(t *testing.T) {
	app := newQueueTestApp()
	app.turn.Queue.Enqueue("follow-up")
	refreshQueuePanel(app)
	app.chrome.ShowTaskPanel = true
	app.chrome.SetTaskJobs([]tuiops.TaskItem{{
		Agent:  "implementer",
		Status: tuiops.TaskRunning,
	}}, app.width, 0)
	app.chrome.SyncPanelFocus(app.turn.Queue.Len())

	parts := pinnedPanelViews(app)
	if len(parts) < 2 {
		t.Fatalf("want queue + tasks panels, got %d", len(parts))
	}
	if !strings.Contains(parts[0], "Message queue") {
		t.Fatalf("first pinned panel should be Message queue:\n%s", parts[0])
	}
	if !strings.Contains(parts[1], "Running tasks") {
		t.Fatalf("second pinned panel should be Running tasks:\n%s", parts[1])
	}
	if !strings.Contains(parts[1], "/tasks") {
		t.Fatalf("Running tasks strip should hint /tasks:\n%s", parts[1])
	}
}

func TestApp_View_RendersQueueStrip(t *testing.T) {
	app := newQueueTestApp()
	app.turn.Queue.Enqueue("visible in layout")
	refreshQueuePanel(app)
	app = app.relayout()

	content := app.View().Content
	if !strings.Contains(content, "Message queue") || !strings.Contains(content, "visible in layout") {
		t.Fatalf("App.View missing queue strip:\n%s", content)
	}
}

func TestAgentBusy(t *testing.T) {
	tests := []struct {
		name                        string
		streaming, tool, soft, want bool
	}{
		{"idle", false, false, false, false},
		{"streaming", true, false, false, true},
		{"tools", false, true, false, true},
		{"soft", false, false, true, true},
		{"all", true, true, true, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := proj.AgentBusy(tt.streaming, tt.tool, tt.soft); got != tt.want {
				t.Fatalf("proj.AgentBusy = %v, want %v", got, tt.want)
			}
		})
	}
}
