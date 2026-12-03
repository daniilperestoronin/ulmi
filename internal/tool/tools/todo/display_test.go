package todo_test

import (
	"encoding/json"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/tool/tools/todo"
)

func TestParseWriteArgs_Valid(t *testing.T) {
	t.Parallel()

	raw := json.RawMessage(`{"todos":[{"id":"1","content":"alpha","status":"pending"}]}`)
	items, err := todo.ParseWriteArgs(raw)
	if err != nil {
		t.Fatalf("ParseWriteArgs: %v", err)
	}
	if len(items) != 1 || items[0].ID != "1" || items[0].Content != "alpha" {
		t.Fatalf("unexpected items: %+v", items)
	}
}

func TestParseWriteArgs_InvalidJSON(t *testing.T) {
	t.Parallel()

	_, err := todo.ParseWriteArgs(json.RawMessage(`{bad`))
	if err == nil {
		t.Fatal("expected error for invalid JSON")
	}
}

func TestParseWriteArgs_StringEncodedTodos(t *testing.T) {
	t.Parallel()

	raw := json.RawMessage(`{"todos":"[{\"id\":\"1\",\"content\":\"alpha\",\"status\":\"pending\"}]"}`)
	items, err := todo.ParseWriteArgs(raw)
	if err != nil {
		t.Fatalf("ParseWriteArgs: %v", err)
	}
	if len(items) != 1 || items[0].ID != "1" || items[0].Content != "alpha" {
		t.Fatalf("unexpected items: %+v", items)
	}
}

func TestParseReadOutput_Array(t *testing.T) {
	t.Parallel()

	items, err := todo.ParseReadOutput(`[
  {"id":"a","content":"one","status":"completed"},
  {"id":"b","content":"two","status":"in_progress"}
]`)
	if err != nil {
		t.Fatalf("ParseReadOutput: %v", err)
	}
	if len(items) != 2 {
		t.Fatalf("want 2 items, got %d", len(items))
	}
	if items[1].Status != todo.StatusInProgress {
		t.Errorf("items[1].Status = %q", items[1].Status)
	}
}

func TestParseReadOutput_Empty(t *testing.T) {
	t.Parallel()

	for _, input := range []string{"", "[]", "  []  "} {
		items, err := todo.ParseReadOutput(input)
		if err != nil {
			t.Fatalf("ParseReadOutput(%q): %v", input, err)
		}
		if len(items) != 0 {
			t.Fatalf("want empty list for %q, got %d items", input, len(items))
		}
	}
}

func TestFormatDisplayBody_RoundTrip(t *testing.T) {
	t.Parallel()

	orig := []todo.Item{
		{ID: "1", Content: "task", Status: todo.StatusPending},
	}
	body := todo.FormatDisplayBody(orig)
	items, err := todo.ParseReadOutput(body)
	if err != nil {
		t.Fatalf("ParseReadOutput: %v", err)
	}
	if len(items) != 1 || items[0].ID != orig[0].ID {
		t.Fatalf("round-trip mismatch: %+v", items)
	}
}
