package chat_test

import (
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/tui/ui/chat"
)

func TestTranscriptToChatMsgs_MapsKinds(t *testing.T) {
	t.Parallel()
	entries := []chat.TranscriptEntry{
		{Kind: "user", Text: "find bugs"},
		{Kind: "tool_invoke", Text: "rg"},
		{Kind: "tool_result", Text: "✓ rg", Body: "match.go:1"},
		{Kind: "assistant", Text: "done"},
		{Kind: "progress", Text: "scanning"},
		{Kind: "user", Text: ""}, // skipped
	}
	msgs := chat.TranscriptToChatMsgs(entries)
	if len(msgs) != 5 {
		t.Fatalf("len = %d, want 5", len(msgs))
	}
	want := []struct {
		role, content string
	}{
		{"user", "find bugs"},
		{"tool", "⚒ rg"},
		{"tool", "✓ rg:\nmatch.go:1"},
		{"assistant", "done"},
		{"tool", "… scanning"},
	}
	for i, w := range want {
		if msgs[i].Role != w.role || msgs[i].Content != w.content {
			t.Errorf("[%d] = {%q,%q}, want {%q,%q}", i, msgs[i].Role, msgs[i].Content, w.role, w.content)
		}
	}
}

func TestJobTranscriptToChatMsgs_PrependsPromptAndTerminalResult(t *testing.T) {
	t.Parallel()
	job := chat.JobChat{
		Prompt: "do work",
		Status: "done",
		Result: "final answer",
		Transcript: []chat.TranscriptEntry{
			{Kind: "tool_invoke", Text: "bash"},
			{Kind: "assistant", Text: "working"},
		},
		Error: "boom",
	}
	msgs := chat.JobTranscriptToChatMsgs(job)
	if len(msgs) < 4 {
		t.Fatalf("len = %d, want >= 4", len(msgs))
	}
	if msgs[0].Role != "user" || msgs[0].Content != "do work" {
		t.Fatalf("first = %+v", msgs[0])
	}
	last := msgs[len(msgs)-1]
	if last.Role != "tool" || last.Content != "⚠ boom" {
		t.Fatalf("last = %+v", last)
	}
	foundResult := false
	for _, m := range msgs {
		if m.Role == "assistant" && m.Content == "final answer" {
			foundResult = true
		}
	}
	if !foundResult {
		t.Fatal("expected distinct result assistant message")
	}
}

func TestJobTranscriptToChatMsgs_RunningSkipsTerminalExtras(t *testing.T) {
	t.Parallel()
	job := chat.JobChat{
		Prompt: "go",
		Status: "running",
		Result: "should not show yet",
		Transcript: []chat.TranscriptEntry{
			{Kind: "user", Text: "go"},
		},
	}
	msgs := chat.JobTranscriptToChatMsgs(job)
	if len(msgs) != 1 {
		t.Fatalf("len = %d, want 1", len(msgs))
	}
	if msgs[0].Content != "go" {
		t.Fatalf("content = %q", msgs[0].Content)
	}
}
