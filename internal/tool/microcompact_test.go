package tool_test

import (
	"strings"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/llm"
	"github.com/daniilperestoronin/ulmi/internal/tool"
)

func TestMicroCompact_ClearsResultsBeforeLookback(t *testing.T) {
	t.Parallel()
	hist := []llm.Message{
		{Role: llm.RoleSystem, Content: "sys"},
		{Role: llm.RoleUser, Content: "do it"},
		{Role: llm.RoleAssistant, Content: "ok", ToolCalls: []llm.ToolCall{{ID: "1", Name: "read"}}},
		{Role: llm.RoleTool, Content: strings.Repeat("a", 4096), ToolCallID: "1"},
		{Role: llm.RoleAssistant, Content: "next", ToolCalls: []llm.ToolCall{{ID: "2", Name: "grep"}}},
		{Role: llm.RoleTool, Content: strings.Repeat("b", 4096), ToolCallID: "2"},
		{Role: llm.RoleUser, Content: "current"},
	}
	got := tool.MicroCompact(hist, tool.MicroCompactOptions{Lookback: 2, MinBytes: 100})
	if got[3].Content == hist[3].Content {
		t.Fatal("old read result should be cleared")
	}
	if !strings.Contains(got[3].Content, "read") || !strings.Contains(got[3].Content, "cleared") {
		t.Fatalf("stub: %q", got[3].Content)
	}
	if got[3].ToolCallID != "1" {
		t.Fatal("tool_call_id must be preserved")
	}
	if got[5].Content != hist[5].Content {
		t.Fatal("tool result inside lookback window must be kept")
	}
	if got[0].Content != "sys" || got[6].Content != "current" {
		t.Fatal("system and current turn must be untouched")
	}
}

func TestMicroCompact_SkipsSmallResults(t *testing.T) {
	t.Parallel()
	hist := []llm.Message{
		{Role: llm.RoleTool, Content: "tiny", ToolCallID: "1"},
		{Role: llm.RoleUser, Content: "now"},
		{Role: llm.RoleUser, Content: "later"},
	}
	got := tool.MicroCompact(hist, tool.MicroCompactOptions{Lookback: 1, MinBytes: 100})
	if got[0].Content != "tiny" {
		t.Fatalf("small result cleared: %q", got[0].Content)
	}
}

func TestMicroCompact_ProtectsLookbackWindow(t *testing.T) {
	t.Parallel()
	big := strings.Repeat("x", 4096)
	hist := []llm.Message{
		{Role: llm.RoleTool, Content: big, ToolCallID: "1"},
		{Role: llm.RoleTool, Content: big, ToolCallID: "2"},
		{Role: llm.RoleTool, Content: big, ToolCallID: "3"},
	}
	// Lookback covers the whole slice, so nothing is eligible.
	got := tool.MicroCompact(hist, tool.MicroCompactOptions{Lookback: 3, MinBytes: 100})
	for i := range got {
		if got[i].Content != big {
			t.Fatalf("message %d cleared inside lookback window", i)
		}
	}
}

// TestMicroCompact_Monotonic verifies the cleared set only grows as history
// grows, so consecutive turns keep an identical cacheable prefix.
func TestMicroCompact_Monotonic(t *testing.T) {
	t.Parallel()
	big := strings.Repeat("y", 4096)
	build := func(n int) []llm.Message {
		msgs := make([]llm.Message, 0, n)
		for i := range n {
			msgs = append(msgs, llm.Message{
				Role:       llm.RoleTool,
				Content:    big,
				ToolCallID: strconvI(i),
			})
		}
		return msgs
	}

	opts := tool.MicroCompactOptions{Lookback: 2, MinBytes: 100}
	turn1 := tool.MicroCompact(build(4), opts)
	turn2 := tool.MicroCompact(build(6), opts)

	// Every block cleared on turn 1 must still be cleared on turn 2.
	for i := range turn1 {
		if !strings.HasPrefix(turn1[i].Content, "[tool result cleared:") {
			continue
		}
		if !strings.HasPrefix(turn2[i].Content, "[tool result cleared:") {
			t.Fatalf("block %d cleared on turn 1 but restored on turn 2", i)
		}
	}
}

func strconvI(i int) string {
	return string(rune('0' + i))
}
