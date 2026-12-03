package taskmgr_test

import (
	"encoding/json"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/llm"
	"github.com/daniilperestoronin/ulmi/internal/taskmgr"
)

func TestEncodeDecodeHistory_RoundTrip(t *testing.T) {
	t.Parallel()
	msgs := []llm.Message{
		{Role: llm.RoleUser, Content: "hello"},
		{Role: llm.RoleAssistant, Content: "hi", ToolCalls: []llm.ToolCall{{
			ID: "c1", Name: "bash", Arguments: `{"command":"ls"}`,
		}}},
		{Role: llm.RoleTool, Content: "a.go", ToolCallID: "c1"},
	}
	raw, err := taskmgr.EncodeHistory(msgs)
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	got, err := taskmgr.DecodeHistory(raw)
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(got) != len(msgs) {
		t.Fatalf("len = %d, want %d", len(got), len(msgs))
	}
	if got[2].ToolCallID != "c1" || got[2].Content != "a.go" {
		t.Fatalf("tool msg = %+v", got[2])
	}
}

func TestDecodeHistory_Empty(t *testing.T) {
	t.Parallel()
	for _, raw := range []string{"", "[]"} {
		got, err := taskmgr.DecodeHistory(raw)
		if err != nil {
			t.Fatalf("decode %q: %v", raw, err)
		}
		if got != nil {
			t.Fatalf("decode %q = %#v, want nil", raw, got)
		}
	}
}

func TestHistoryFromTranscript_ToolRound(t *testing.T) {
	t.Parallel()
	hist := taskmgr.HistoryFromTranscript([]taskmgr.TranscriptEntry{
		{Kind: taskmgr.EntryUser, Text: "find files"},
		{Kind: taskmgr.EntryToolInvoke, Text: "glob"},
		{Kind: taskmgr.EntryToolResult, Text: "✓ glob", Body: "*.go"},
		{Kind: taskmgr.EntryAssistant, Text: "found go files"},
	})
	if len(hist) != 4 {
		t.Fatalf("len = %d, want 4: %+v", len(hist), hist)
	}
	if hist[0].Role != llm.RoleUser || hist[0].Content != "find files" {
		t.Fatalf("user = %+v", hist[0])
	}
	if len(hist[1].ToolCalls) != 1 || hist[1].ToolCalls[0].Name != "glob" {
		t.Fatalf("invoke = %+v", hist[1])
	}
	if hist[2].Role != llm.RoleTool || hist[2].Content != "*.go" {
		t.Fatalf("result = %+v", hist[2])
	}
	if hist[1].ToolCalls[0].ID != hist[2].ToolCallID {
		t.Fatalf("tool call id mismatch: %q vs %q", hist[1].ToolCalls[0].ID, hist[2].ToolCallID)
	}
}

func TestEncodeHistory_ValidJSON(t *testing.T) {
	t.Parallel()
	raw, err := taskmgr.EncodeHistory(nil)
	if err != nil {
		t.Fatal(err)
	}
	if !json.Valid([]byte(raw)) {
		t.Fatalf("not json: %q", raw)
	}
}
