package todo_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/tool/tools/todo"
)

func writeTodos(t *testing.T, tool *todo.WriteTool, items []todo.Item) string {
	t.Helper()
	raw, err := json.Marshal(map[string]any{"todos": items})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	result, err := tool.Run(context.Background(), raw)
	if err != nil {
		t.Fatalf("todo_write: %v", err)
	}
	return result
}

func readTodos(t *testing.T, tool *todo.ReadTool) []todo.Item {
	t.Helper()
	out, err := tool.Run(context.Background(), json.RawMessage(`{}`))
	if err != nil {
		t.Fatalf("todo_read: %v", err)
	}
	var items []todo.Item
	if err := json.Unmarshal([]byte(out), &items); err != nil {
		t.Fatalf("unmarshal result: %v", err)
	}
	return items
}

// ── NewPair ───────────────────────────────────────────────────────────────────

func TestNewPair_SharedList(t *testing.T) {
	r, w := todo.NewPair()

	writeTodos(t, w, []todo.Item{
		{ID: "1", Content: "task one", Status: todo.StatusPending},
	})

	items := readTodos(t, r)
	if len(items) != 1 {
		t.Fatalf("want 1 item, got %d", len(items))
	}
	if items[0].ID != "1" || items[0].Content != "task one" {
		t.Errorf("unexpected item: %+v", items[0])
	}
}

// ── ReadTool ──────────────────────────────────────────────────────────────────

func TestReadTool_EmptyList(t *testing.T) {
	r, _ := todo.NewPair()
	items := readTodos(t, r)
	if len(items) != 0 {
		t.Errorf("expected empty list, got %d items", len(items))
	}
}

func TestReadTool_MultipleItems(t *testing.T) {
	r, w := todo.NewPair()
	writeTodos(t, w, []todo.Item{
		{ID: "a", Content: "alpha", Status: todo.StatusPending},
		{ID: "b", Content: "beta", Status: todo.StatusInProgress},
		{ID: "c", Content: "gamma", Status: todo.StatusCompleted},
	})
	items := readTodos(t, r)
	if len(items) != 3 {
		t.Fatalf("want 3 items, got %d", len(items))
	}
	if items[1].Status != todo.StatusInProgress {
		t.Errorf("items[1].Status = %q, want %q", items[1].Status, todo.StatusInProgress)
	}
}

// ── WriteTool ─────────────────────────────────────────────────────────────────

func TestWriteTool_ClearsExistingItems(t *testing.T) {
	r, w := todo.NewPair()
	writeTodos(t, w, []todo.Item{
		{ID: "1", Content: "old", Status: todo.StatusPending},
	})
	writeTodos(t, w, []todo.Item{}) // clear

	items := readTodos(t, r)
	if len(items) != 0 {
		t.Errorf("expected empty list after clear, got %d", len(items))
	}
}

func TestWriteTool_ReplacesItems(t *testing.T) {
	r, w := todo.NewPair()
	writeTodos(t, w, []todo.Item{{ID: "1", Content: "old", Status: todo.StatusPending}})
	writeTodos(t, w, []todo.Item{{ID: "2", Content: "new", Status: todo.StatusCompleted}})

	items := readTodos(t, r)
	if len(items) != 1 || items[0].ID != "2" {
		t.Errorf("expected replacement, got %+v", items)
	}
}

func TestWriteTool_InvalidStatus(t *testing.T) {
	_, w := todo.NewPair()
	raw, _ := json.Marshal(map[string]any{"todos": []map[string]string{
		{"id": "1", "content": "bad", "status": "unknown"},
	}})
	_, err := w.Run(context.Background(), raw)
	if err == nil {
		t.Fatal("expected error for invalid status")
	}
}

func TestWriteTool_MissingID(t *testing.T) {
	_, w := todo.NewPair()
	raw, _ := json.Marshal(map[string]any{"todos": []map[string]string{
		{"id": "", "content": "no id", "status": "pending"},
	}})
	_, err := w.Run(context.Background(), raw)
	if err == nil {
		t.Fatal("expected error for missing id")
	}
}

func TestWriteTool_MissingContent(t *testing.T) {
	_, w := todo.NewPair()
	raw, _ := json.Marshal(map[string]any{"todos": []map[string]string{
		{"id": "1", "content": "", "status": "pending"},
	}})
	_, err := w.Run(context.Background(), raw)
	if err == nil {
		t.Fatal("expected error for missing content")
	}
}

func TestWriteTool_SummaryContainsCounts(t *testing.T) {
	_, w := todo.NewPair()
	result := writeTodos(t, w, []todo.Item{
		{ID: "1", Content: "a", Status: todo.StatusPending},
		{ID: "2", Content: "b", Status: todo.StatusCompleted},
		{ID: "3", Content: "c", Status: todo.StatusCompleted},
	})
	if !strings.Contains(result, "3 items") {
		t.Errorf("summary missing item count: %s", result)
	}
	if !strings.Contains(result, "completed: 2") {
		t.Errorf("summary missing completed count: %s", result)
	}
}

func TestWriteTool_AllStatuses(t *testing.T) {
	_, w := todo.NewPair()
	items := []todo.Item{
		{ID: "1", Content: "p", Status: todo.StatusPending},
		{ID: "2", Content: "i", Status: todo.StatusInProgress},
		{ID: "3", Content: "c", Status: todo.StatusCompleted},
		{ID: "4", Content: "x", Status: todo.StatusCancelled},
	}
	// Should not error.
	writeTodos(t, w, items)
}

func TestWriteTool_StringEncodedTodos(t *testing.T) {
	r, w := todo.NewPair()
	inner := `[{"id":"1","content":"from string","status":"pending"}]`
	raw, err := json.Marshal(map[string]any{"todos": inner})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if _, err := w.Run(context.Background(), raw); err != nil {
		t.Fatalf("todo_write with string-encoded todos: %v", err)
	}
	items := readTodos(t, r)
	if len(items) != 1 || items[0].Content != "from string" {
		t.Fatalf("unexpected items: %+v", items)
	}
}

func TestWriteTool_InvalidTodosType(t *testing.T) {
	_, w := todo.NewPair()
	_, err := w.Run(context.Background(), json.RawMessage(`{"todos":123}`))
	if err == nil {
		t.Fatal("expected error for non-array/non-string todos")
	}
}

func TestWriteTool_InvalidTodosString(t *testing.T) {
	_, w := todo.NewPair()
	raw, err := json.Marshal(map[string]any{"todos": "not-json"})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	_, err = w.Run(context.Background(), raw)
	if err == nil {
		t.Fatal("expected error for non-JSON todos string")
	}
}

func TestWriteTool_DescriptionIncludesUseSkipExamples(t *testing.T) {
	_, w := todo.NewPair()
	desc := w.Description()
	for _, want := range []string{"Use it:", "Skip it:", "Example:", "in_progress"} {
		if !strings.Contains(desc, want) {
			t.Errorf("description missing %q", want)
		}
	}
}

// ── Concurrency ───────────────────────────────────────────────────────────────

func TestConcurrentReadWrite(t *testing.T) {
	r, w := todo.NewPair()
	done := make(chan struct{})

	go func() {
		defer close(done)
		for range 50 {
			writeTodos(t, w, []todo.Item{{ID: "1", Content: "x", Status: todo.StatusPending}})
		}
	}()

	for range 50 {
		readTodos(t, r)
	}
	<-done
}
