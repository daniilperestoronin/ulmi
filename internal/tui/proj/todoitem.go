package proj

import (
	todotool "github.com/daniilperestoronin/ulmi/internal/tool/tools/todo"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/chat"
)

// TodoItemsFromTool maps engine data to a widget DTO.
func TodoItemsFromTool(items []todotool.Item) []chat.TodoItem {
	if len(items) == 0 {
		return nil
	}
	out := make([]chat.TodoItem, len(items))
	for i, it := range items {
		out[i] = chat.TodoItem{Status: string(it.Status), Text: it.Content}
	}
	return out
}
