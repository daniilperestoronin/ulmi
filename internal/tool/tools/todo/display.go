package todo

import (
	"encoding/json"
	"fmt"
	"strings"
)

// ParseWriteArgs extracts the todos array from todo_write call arguments.
// Accepts either a JSON array or a string containing a JSON array.
func ParseWriteArgs(raw json.RawMessage) ([]Item, error) {
	var p writeParams
	if err := json.Unmarshal(raw, &p); err != nil {
		return nil, fmt.Errorf("parse write args: %w", err)
	}
	items, err := parseTodos(p.Todos)
	if err != nil {
		return nil, fmt.Errorf("parse write args: %w", err)
	}
	return items, nil
}

// ParseReadOutput parses the JSON array returned by todo_read.
func ParseReadOutput(output string) ([]Item, error) {
	trimmed := strings.TrimSpace(output)
	if trimmed == "" {
		return nil, nil
	}
	var items []Item
	if err := json.Unmarshal([]byte(trimmed), &items); err != nil {
		return nil, fmt.Errorf("parse read output: %w", err)
	}
	return items, nil
}

// FormatDisplayBody returns a compact JSON array for TUI rendering.
func FormatDisplayBody(items []Item) string {
	if len(items) == 0 {
		return "[]"
	}
	data, err := json.Marshal(items)
	if err != nil {
		return "[]"
	}
	return string(data)
}

// countCompleted returns how many items have status completed.
func countCompleted(items []Item) int {
	n := 0
	for _, item := range items {
		if item.Status == StatusCompleted {
			n++
		}
	}
	return n
}
