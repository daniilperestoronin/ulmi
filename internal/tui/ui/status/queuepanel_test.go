package status_test

import (
	"strings"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/theme"

	tea "charm.land/bubbletea/v2"

	"github.com/daniilperestoronin/ulmi/internal/tui/ui/status"
)

func TestQueuePanelModel_View_Empty(t *testing.T) {
	m := status.NewQueuePanelModel()
	if m.View(theme.CatppuccinMocha) != "" {
		t.Fatalf("empty panel should render nothing, got %q", m.View(theme.CatppuccinMocha))
	}
	if m.Height() != 0 {
		t.Fatalf("Height = %d, want 0", m.Height())
	}
}

func TestQueuePanelModel_View_ShowsItemsAndHints(t *testing.T) {
	m := status.NewQueuePanelModel()
	m.SetSize(80)
	m.SetItems([]status.QueueItem{
		{Text: "first follow-up"},
		{Text: "second follow-up"},
	})
	got := m.View(theme.CatppuccinMocha)
	for _, want := range []string{"Message queue", "first follow-up", "second follow-up", "tab focus", "↑ edit last"} {
		if !strings.Contains(got, want) {
			t.Fatalf("view missing %q:\n%s", want, got)
		}
	}
}

func TestQueuePanelModel_View_EditingMarker(t *testing.T) {
	m := status.NewQueuePanelModel()
	m.SetSize(80)
	m.SetItems([]status.QueueItem{
		{Text: "first"},
		{Text: "second", Editing: true},
		{Text: "third"},
	})
	got := m.View(theme.CatppuccinMocha)
	for _, want := range []string{"editing ·", "second", "first", "third", "editing in composer"} {
		if !strings.Contains(got, want) {
			t.Fatalf("view missing %q:\n%s", want, got)
		}
	}
	if !m.HasEditing() {
		t.Fatal("HasEditing should be true")
	}
}

func TestQueuePanelModel_Update_EnterOnEditingIsNoop(t *testing.T) {
	m := status.NewQueuePanelModel()
	m.SetItems([]status.QueueItem{{Text: "a", Editing: true}})
	m.SetFocus(true)
	_, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter, Text: "enter"})
	if cmd != nil {
		t.Fatal("enter on editing slot should be a no-op")
	}
}

func TestQueuePanelModel_Height_CapsVisibleRows(t *testing.T) {
	m := status.NewQueuePanelModel()
	items := make([]status.QueueItem, 5)
	for i := range items {
		items[i] = status.QueueItem{Text: "x"}
	}
	m.SetItems(items)
	// title + 3 visible rows + hint
	if m.Height() != 5 {
		t.Fatalf("Height = %d, want 5", m.Height())
	}
}

func TestQueuePanelModel_SetItems_ClampsCursor(t *testing.T) {
	m := status.NewQueuePanelModel()
	m.SetItems([]status.QueueItem{{Text: "a"}, {Text: "b"}, {Text: "c"}})
	m, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyDown, Text: "down"})
	m, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyDown, Text: "down"})
	if m.Cursor() != 2 {
		t.Fatalf("cursor = %d, want 2", m.Cursor())
	}
	m.SetItems([]status.QueueItem{{Text: "only"}})
	if m.Cursor() != 0 {
		t.Fatalf("cursor after shrink = %d, want 0", m.Cursor())
	}
}

func TestQueuePanelModel_Update_EditAndDelete(t *testing.T) {
	m := status.NewQueuePanelModel()
	m.SetItems([]status.QueueItem{{Text: "a"}, {Text: "b"}})
	m.SetFocus(true)

	m, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyDown, Text: "down"})
	if m.Cursor() != 1 {
		t.Fatalf("cursor = %d, want 1", m.Cursor())
	}
	if cmd != nil {
		t.Fatal("expected nil cmd on navigate")
	}

	m, cmd = m.Update(tea.KeyPressMsg{Code: tea.KeyEnter, Text: "enter"})
	if cmd == nil {
		t.Fatal("expected edit cmd")
	}
	msg := cmd()
	edit, ok := msg.(status.QueueEditMsg)
	if !ok || edit.Index != 1 || edit.Text != "b" {
		t.Fatalf("edit msg = %#v", msg)
	}

	m, cmd = m.Update(tea.KeyPressMsg{Text: "d"})
	if cmd == nil {
		t.Fatal("expected delete cmd")
	}
	msg = cmd()
	del, ok := msg.(status.QueueDeleteMsg)
	if !ok || del.Index != 1 {
		t.Fatalf("delete msg = %#v", msg)
	}
}

func TestQueuePanelModel_Update_BackspaceDeletes(t *testing.T) {
	m := status.NewQueuePanelModel()
	m.SetItems([]status.QueueItem{{Text: "x"}})
	m.SetFocus(true)
	_, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyBackspace, Text: "backspace"})
	if cmd == nil {
		t.Fatal("expected delete cmd")
	}
	del, ok := cmd().(status.QueueDeleteMsg)
	if !ok || del.Index != 0 {
		t.Fatalf("delete msg = %#v", cmd())
	}
}

func TestQueuePanelModel_Update_EscDismissesFocus(t *testing.T) {
	m := status.NewQueuePanelModel()
	m.SetItems([]status.QueueItem{{Text: "x"}})
	m.SetFocus(true)
	_, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEscape, Text: "esc"})
	if cmd == nil {
		t.Fatal("expected dismiss cmd")
	}
	if _, ok := cmd().(status.ChromeFocusDismissMsg); !ok {
		t.Fatalf("want ChromeFocusDismissMsg, got %T", cmd())
	}
}

func TestQueuePanelModel_Update_EmptyIgnoresKeys(t *testing.T) {
	m := status.NewQueuePanelModel()
	m, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter, Text: "enter"})
	if cmd != nil {
		t.Fatal("empty panel should ignore keys")
	}
	_ = m
}

func TestQueuePanelModel_SetItems_ClearsFocusWhenEmpty(t *testing.T) {
	m := status.NewQueuePanelModel()
	m.SetItems([]status.QueueItem{{Text: "x"}})
	m.SetFocus(true)
	if !m.Focused() {
		t.Fatal("expected focused")
	}
	m.SetItems(nil)
	if m.Focused() {
		t.Fatal("empty items should clear focus")
	}
}
