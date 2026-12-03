package tui

import (
	"strings"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/theme"

	"github.com/charmbracelet/x/ansi"

	"github.com/daniilperestoronin/ulmi/internal/llm"
	"github.com/daniilperestoronin/ulmi/internal/tui/proj"
	tuichat "github.com/daniilperestoronin/ulmi/internal/tui/ui/chat"
)

func TestRebuildChatFromHistory_AttachedFilesShownAsUserText(t *testing.T) {
	t.Parallel()

	stored := "<attached_files>\n<file path=\"server.py\">\nimport json\n</file>\n</attached_files>\n\nexplain"

	m := tuichat.NewChatModel()
	m.SetSize(120, 40)
	proj.RebuildChatFromHistory(&m, []llm.Message{
		{Role: llm.RoleUser, Content: stored},
		{Role: llm.RoleAssistant, Content: "Here is the explanation."},
	})

	plain := ansi.Strip(m.View(theme.CatppuccinMocha))
	if strings.Contains(plain, "<attached_files>") {
		t.Fatalf("chat should not show raw attached_files XML:\n%s", plain)
	}
	if !strings.Contains(plain, "explain") {
		t.Fatalf("expected user instruction in chat, got:\n%s", plain)
	}
	if strings.Contains(plain, "import json") {
		t.Fatalf("attached file content should not appear in user bubble:\n%s", plain)
	}
}

func TestRebuildChatFromHistory_ReadAndEditToolCards(t *testing.T) {
	t.Parallel()

	readOutput := "     1|package main\n     2|\n"
	editOutput := "--- main.go\n+++ main.go\n- old\n+ new\n"

	m := tuichat.NewChatModel()
	m.SetSize(120, 40)
	proj.RebuildChatFromHistory(&m, []llm.Message{
		{Role: llm.RoleUser, Content: "fix it"},
		{
			Role: llm.RoleAssistant,
			ToolCalls: []llm.ToolCall{
				{ID: "call_read", Name: "read", Arguments: `{"path":"main.go"}`},
				{ID: "call_edit", Name: "edit", Arguments: `{"path":"main.go"}`},
			},
		},
		{Role: llm.RoleTool, ToolCallID: "call_read", Content: readOutput},
		{Role: llm.RoleTool, ToolCallID: "call_edit", Content: editOutput},
		{Role: llm.RoleAssistant, Content: "Done."},
	})

	plain := ansi.Strip(m.View(theme.CatppuccinMocha))
	for _, want := range []string{"⚒ read main.go", "package main", "⚒ edit main.go", "old", "new", "Done."} {
		if !strings.Contains(plain, want) {
			t.Errorf("chat view missing %q in:\n%s", want, plain)
		}
	}
}

func TestRebuildChatFromHistory_TodoToolCards(t *testing.T) {
	t.Parallel()

	writeArgs := `{"todos":[` +
		`{"id":"1","content":"Parse todo args","status":"completed"},` +
		`{"id":"2","content":"Render todo card","status":"in_progress"}]}`
	writeOutput := "Todo list updated (2 items):\n  in_progress: 1\n  completed: 1"

	m := tuichat.NewChatModel()
	m.SetSize(120, 40)
	proj.RebuildChatFromHistory(&m, []llm.Message{
		{Role: llm.RoleUser, Content: "track tasks"},
		{
			Role: llm.RoleAssistant,
			ToolCalls: []llm.ToolCall{
				{ID: "call_todo", Name: "todo_write", Arguments: writeArgs},
			},
		},
		{Role: llm.RoleTool, ToolCallID: "call_todo", Content: writeOutput},
	})

	plain := ansi.Strip(m.View(theme.CatppuccinMocha))
	for _, want := range []string{
		"⚒ todo_write 2 items",
		"Todo · 1/2 done",
		"Parse todo args",
		"Render todo card",
		"●",
		"✓",
	} {
		if !strings.Contains(plain, want) {
			t.Errorf("chat view missing %q in:\n%s", want, plain)
		}
	}
	// Summary text is for LLM history only — must not appear in the card.
	if strings.Contains(plain, "in_progress: 1") {
		t.Errorf("chat should not show LLM summary counts:\n%s", plain)
	}
}
