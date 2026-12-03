package tui

import (
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/llm"
	"github.com/daniilperestoronin/ulmi/internal/snapshot"
	"github.com/daniilperestoronin/ulmi/internal/tui/proj"
)

func TestBuildTurns_groupsByToolCall(t *testing.T) {
	t.Parallel()

	history := []llm.Message{
		{Role: llm.RoleUser, Content: "fix auth"},
		{Role: llm.RoleAssistant, ToolCalls: []llm.ToolCall{{ID: "call_1", Name: "edit"}}},
		{Role: llm.RoleTool, ToolCallID: "call_1", Content: "ok"},
		{Role: llm.RoleUser, Content: "add tests"},
		{Role: llm.RoleAssistant, ToolCalls: []llm.ToolCall{{ID: "call_2", Name: "write"}}},
	}
	entries := []snapshot.Entry{
		{ID: "e1", Seq: 1, ToolMessageID: "call_1", Path: "/a.go"},
		{ID: "e2", Seq: 2, ToolMessageID: "call_2", Path: "/b.go"},
	}

	turns := proj.BuildTurns(history, entries)
	if len(turns) != 2 {
		t.Fatalf("turns = %d; want 2", len(turns))
	}
	if turns[0].Index != 1 || len(turns[0].EntryIDs) != 1 || turns[0].EntryIDs[0] != "e1" {
		t.Fatalf("turn 1 = %+v", turns[0])
	}
	if turns[1].Index != 2 || len(turns[1].EntryIDs) != 1 || turns[1].EntryIDs[0] != "e2" {
		t.Fatalf("turn 2 = %+v", turns[1])
	}
}
