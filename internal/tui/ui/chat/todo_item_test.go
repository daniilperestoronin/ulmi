package chat_test

import (
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/tui/ui/chat"
)

func TestParseTodoItems_MapsContentAndStatus(t *testing.T) {
	t.Parallel()
	got, err := chat.ParseTodoItems(`[{"id":"1","content":"Fix login","status":"completed"}]`)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Text != "Fix login" || got[0].Status != chat.TodoCompleted {
		t.Fatalf("got %+v", got)
	}
}

func TestParseTodoItems_EmptyAndInvalid(t *testing.T) {
	t.Parallel()
	items, err := chat.ParseTodoItems("")
	if err != nil || items != nil {
		t.Fatalf("empty: %v %#v", err, items)
	}
	if _, err := chat.ParseTodoItems("not-json"); err == nil {
		t.Fatal("expected parse error")
	}
}
