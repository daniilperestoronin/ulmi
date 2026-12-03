package proj

import (
	"encoding/json"
	"fmt"

	"github.com/daniilperestoronin/ulmi/internal/tool/tools/todo"
)

// FormatTodoWriteMessages maps engine data to a widget DTO.
func FormatTodoWriteMessages(prefix, rawArgs string) []string {
	items, err := todo.ParseWriteArgs(json.RawMessage(rawArgs))
	if err != nil {
		return []string{fmt.Sprintf("%s todo_write:\n%s", prefix, rawArgs)}
	}
	body := todo.FormatDisplayBody(items)
	return []string{fmt.Sprintf("%s todo_write:\n%s", prefix, body)}
}

// FormatTodoReadMessages maps engine data to a widget DTO.
func FormatTodoReadMessages(prefix, output string) []string {
	items, err := todo.ParseReadOutput(output)
	if err != nil {
		return []string{fmt.Sprintf("%s todo_read:\n%s", prefix, output)}
	}
	body := todo.FormatDisplayBody(items)
	return []string{fmt.Sprintf("%s todo_read:\n%s", prefix, body)}
}
