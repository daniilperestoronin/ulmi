package chat

import (
	"encoding/json"
	"fmt"
	"strings"
)

// Todo item statuses matching the todo tool JSON.
const (
	TodoPending    = "pending"
	TodoInProgress = "in_progress"
	TodoCompleted  = "completed"
	TodoCancelled  = "cancelled"
)

// TodoItem is one row in a todo_read / todo_write card.
type TodoItem struct {
	Status string `json:"status"`
	Text   string `json:"content"`
}

// ParseTodoItems decodes the compact JSON array used on todo tool cards.
func ParseTodoItems(body string) ([]TodoItem, error) {
	trimmed := strings.TrimSpace(body)
	if trimmed == "" {
		return nil, nil
	}
	var items []TodoItem
	if err := json.Unmarshal([]byte(trimmed), &items); err != nil {
		return nil, fmt.Errorf("parse todo items: %w", err)
	}
	return items, nil
}

func countCompletedTodos(items []TodoItem) int {
	n := 0
	for _, item := range items {
		if item.Status == TodoCompleted {
			n++
		}
	}
	return n
}
