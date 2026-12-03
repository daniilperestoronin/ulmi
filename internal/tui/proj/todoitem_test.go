package proj_test

import (
	"testing"

	todotool "github.com/daniilperestoronin/ulmi/internal/tool/tools/todo"
	"github.com/daniilperestoronin/ulmi/internal/tui/proj"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/chat"
)

func TestTodoItemsFromTool_MapsStatusAndText(t *testing.T) {
	t.Parallel()
	got := proj.TodoItemsFromTool([]todotool.Item{
		{Content: "ship it", Status: todotool.StatusCompleted},
		{Content: "wip", Status: todotool.StatusInProgress},
	})
	if len(got) != 2 {
		t.Fatalf("len = %d", len(got))
	}
	if got[0] != (chat.TodoItem{Status: chat.TodoCompleted, Text: "ship it"}) {
		t.Fatalf("got %+v", got[0])
	}
	if got[1].Status != chat.TodoInProgress || got[1].Text != "wip" {
		t.Fatalf("got %+v", got[1])
	}
}

func TestTodoItemsFromTool_AllStatusesAndEmpty(t *testing.T) {
	t.Parallel()
	got := proj.TodoItemsFromTool([]todotool.Item{
		{Content: "a", Status: todotool.StatusPending},
		{Content: "b", Status: todotool.StatusCancelled},
	})
	if got[0].Status != chat.TodoPending || got[1].Status != chat.TodoCancelled {
		t.Fatalf("got %+v", got)
	}
	if proj.TodoItemsFromTool(nil) != nil {
		t.Fatal("nil must map to nil")
	}
	if proj.TodoItemsFromTool([]todotool.Item{}) != nil {
		t.Fatal("empty must map to nil")
	}
}
