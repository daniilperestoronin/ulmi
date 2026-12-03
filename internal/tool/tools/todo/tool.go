// Package todo implements the "todo_read" and "todo_write" tools.
//
// These tools give the agent a persistent, in-memory todo list scoped to a
// single session.  The list is shared between both tools via a *List pointer,
// so the agent can create items with todo_write and retrieve them with
// todo_read within the same conversation.
//
// Item statuses follow the same conventions as the Cursor todo list:
// "pending", "in_progress", "completed", "cancelled".
package todo

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
)

//go:embed read.md
var readDescription string

//go:embed write.md
var writeDescription string

// ── Data model ────────────────────────────────────────────────────────────────

// Status represents the lifecycle state of a todo item.
type Status string

// Todo item lifecycle states.
const (
	StatusPending    Status = "pending"
	StatusInProgress Status = "in_progress"
	StatusCompleted  Status = "completed"
	StatusCancelled  Status = "cancelled"
)

// validStatuses is the set of allowed status values.
var validStatuses = map[Status]bool{
	StatusPending:    true,
	StatusInProgress: true,
	StatusCompleted:  true,
	StatusCancelled:  true,
}

// Item is a single todo entry.
type Item struct {
	ID      string `json:"id"`
	Content string `json:"content"`
	Status  Status `json:"status"`
}

// List is a concurrency-safe in-memory todo list shared by ReadTool and WriteTool.
type List struct {
	mu    sync.RWMutex
	items []Item
}

// NewList creates an empty todo list.
func NewList() *List { return &List{} }

// Read returns a snapshot of the current items.
func (l *List) Read() []Item {
	l.mu.RLock()
	defer l.mu.RUnlock()
	out := make([]Item, len(l.items))
	copy(out, l.items)
	return out
}

// Write replaces the entire list with items after validating each one.
func (l *List) Write(items []Item) error {
	for i, item := range items {
		if item.ID == "" {
			return fmt.Errorf("todo item[%d]: id is required", i)
		}
		if item.Content == "" {
			return fmt.Errorf("todo item[%d] %q: content is required", i, item.ID)
		}
		if !validStatuses[item.Status] {
			return fmt.Errorf(
				"todo item[%d] %q: invalid status %q (want one of: pending, in_progress, completed, cancelled)",
				i, item.ID, item.Status,
			)
		}
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.items = make([]Item, len(items))
	copy(l.items, items)
	return nil
}

// ── ReadTool ──────────────────────────────────────────────────────────────────

// ReadTool implements the "todo_read" capability.
type ReadTool struct{ list *List }

// NewReadTool returns a ReadTool backed by list.
func NewReadTool(list *List) *ReadTool { return &ReadTool{list: list} }

// Name returns the tool identifier.
func (ReadTool) Name() string { return "todo_read" }

// Schema returns the JSON schema for the todo_read arguments.
func (ReadTool) Schema() json.RawMessage {
	return json.RawMessage(`{"type":"object","additionalProperties":false,"properties":{}}`)
}

// Description returns the tool description shown to the model.
func (ReadTool) Description() string { return readDescription }

// Run returns the current todo list as JSON.
func (t ReadTool) Run(_ context.Context, _ json.RawMessage) (string, error) {
	items := t.list.Read()
	if len(items) == 0 {
		return "[]", nil
	}
	data, err := json.MarshalIndent(items, "", "  ")
	if err != nil {
		return "", fmt.Errorf("todo_read: marshal: %w", err)
	}
	return string(data), nil
}

// ── WriteTool ─────────────────────────────────────────────────────────────────

// WriteTool implements the "todo_write" capability.
type WriteTool struct{ list *List }

// NewWriteTool returns a WriteTool backed by list.
func NewWriteTool(list *List) *WriteTool { return &WriteTool{list: list} }

// Name returns the tool identifier.
func (WriteTool) Name() string { return "todo_write" }

// Schema returns the JSON schema for the todo_write arguments.
func (WriteTool) Schema() json.RawMessage {
	return json.RawMessage(`{
		"type": "object",
		"additionalProperties": false,
		"properties": {
			"todos": {
				"type": "array",
				"description": "Complete replacement for the todo list. Every call overwrites all items.",
				"items": {
					"type": "object",
					"additionalProperties": false,
					"properties": {
						"id":      {"type":"string","minLength":1,"description":"Stable unique identifier (e.g. \"task-1\")."},
						"content":{"type":"string","minLength":1,"description":"Human-readable task description."},
						"status": {"type":"string","enum":["pending","in_progress","completed","cancelled"],"description":"Item lifecycle state."}
					},
					"required":["id","content","status"]
				}
			}
		},
		"required":["todos"]
	}`)
}

// Description returns the tool description shown to the model.
func (WriteTool) Description() string { return writeDescription }

type writeParams struct {
	// Todos accepts either a JSON array of Item or a string containing that array
	// (models sometimes string-encode nested JSON).
	Todos json.RawMessage `json:"todos"`
}

// parseTodos decodes a todos value that is either []Item or a JSON string of []Item.
func parseTodos(raw json.RawMessage) ([]Item, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	var items []Item
	if err := json.Unmarshal(raw, &items); err == nil {
		return items, nil
	}
	var encoded string
	if err := json.Unmarshal(raw, &encoded); err != nil {
		return nil, fmt.Errorf("todos must be an array or a JSON string of an array")
	}
	if err := json.Unmarshal([]byte(encoded), &items); err != nil {
		return nil, fmt.Errorf("todos string is not a valid JSON array: %w", err)
	}
	return items, nil
}

// Run replaces the todo list with the items in raw.
func (t WriteTool) Run(_ context.Context, raw json.RawMessage) (string, error) {
	var p writeParams
	if err := json.Unmarshal(raw, &p); err != nil {
		return "", fmt.Errorf("todo_write: invalid params: %w", err)
	}
	items, err := parseTodos(p.Todos)
	if err != nil {
		return "", fmt.Errorf("todo_write: invalid params: %w", err)
	}
	if err := t.list.Write(items); err != nil {
		return "", fmt.Errorf("todo_write: %w", err)
	}
	return summarise(items), nil
}

// summarise returns a human-readable summary of the todo list state.
func summarise(items []Item) string {
	if len(items) == 0 {
		return "Todo list cleared."
	}
	counts := make(map[Status]int)
	for _, item := range items {
		counts[item.Status]++
	}
	parts := []string{fmt.Sprintf("Todo list updated (%d items):", len(items))}
	order := []Status{StatusPending, StatusInProgress, StatusCompleted, StatusCancelled}
	labels := map[Status]string{
		StatusPending:    "pending",
		StatusInProgress: "in_progress",
		StatusCompleted:  "completed",
		StatusCancelled:  "cancelled",
	}
	for _, s := range order {
		if n := counts[s]; n > 0 {
			parts = append(parts, fmt.Sprintf("  %s: %d", labels[s], n))
		}
	}
	return strings.Join(parts, "\n")
}

// ── Pair factory ──────────────────────────────────────────────────────────────

// NewPair creates a shared List and returns the matching ReadTool + WriteTool.
// Register both in the tool registry to give the agent full todo management.
func NewPair() (*ReadTool, *WriteTool) {
	l := NewList()
	return NewReadTool(l), NewWriteTool(l)
}
