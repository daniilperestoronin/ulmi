package session_test

import (
	"context"
	"strings"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/llm"
	"github.com/daniilperestoronin/ulmi/internal/session"
)

// stubProvider is a minimal llm.Provider that returns a fixed response.
type stubProvider struct{ response string }

func (p *stubProvider) ID() string          { return "stub" }
func (p *stubProvider) SupportsTools() bool { return false }
func (p *stubProvider) Send(_ context.Context, _ *llm.Request) (*llm.Response, error) {
	return &llm.Response{Content: p.response}, nil
}
func (p *stubProvider) Stream(_ context.Context, _ *llm.Request) (llm.StreamIterator, error) {
	return nil, nil
}

// ── Compact tests ─────────────────────────────────────────────────────────────

func TestCompact_PreservesSystemMessage(t *testing.T) {
	history := []llm.Message{
		{Role: llm.RoleSystem, Content: "You are a coding assistant"},
		{Role: llm.RoleUser, Content: "Write a sort function"},
		{Role: llm.RoleAssistant, Content: "Here is a sort function…"},
	}
	result, err := session.Compact(
		context.Background(),
		&stubProvider{response: "User asked for a sort function."},
		"stub/model", history,
	)
	if err != nil {
		t.Fatalf("Compact: %v", err)
	}
	if len(result.History) == 0 || result.History[0].Role != llm.RoleSystem {
		t.Error("system message should be preserved at index 0")
	}
}

func TestCompact_ReturnsSummary(t *testing.T) {
	history := []llm.Message{
		{Role: llm.RoleUser, Content: "Fix the login bug"},
		{Role: llm.RoleAssistant, Content: "Fixed by validating the token"},
	}
	result, err := session.Compact(
		context.Background(),
		&stubProvider{response: "Fixed login token validation."},
		"stub/model", history,
	)
	if err != nil {
		t.Fatalf("Compact: %v", err)
	}
	if result.Summary == "" {
		t.Error("Summary should not be empty")
	}
}

func TestCompact_HistoryShorterThanOriginal(t *testing.T) {
	history := []llm.Message{
		{Role: llm.RoleSystem, Content: "sys"},
		{Role: llm.RoleUser, Content: "msg1"},
		{Role: llm.RoleAssistant, Content: "resp1"},
		{Role: llm.RoleUser, Content: "msg2"},
		{Role: llm.RoleAssistant, Content: "resp2"},
	}
	result, err := session.Compact(
		context.Background(),
		&stubProvider{response: "Summary"},
		"stub/model", history,
	)
	if err != nil {
		t.Fatalf("Compact: %v", err)
	}
	if len(result.History) >= len(history) {
		t.Errorf("compacted len=%d should be < original len=%d",
			len(result.History), len(history))
	}
}

func TestCompact_NoSystemMessage(t *testing.T) {
	history := []llm.Message{
		{Role: llm.RoleUser, Content: "Hello"},
		{Role: llm.RoleAssistant, Content: "Hi"},
	}
	result, err := session.Compact(
		context.Background(),
		&stubProvider{response: "User greeted."},
		"stub/model", history,
	)
	if err != nil {
		t.Fatalf("Compact: %v", err)
	}
	if len(result.History) > 0 && result.History[0].Role == llm.RoleSystem {
		t.Error("should not inject a system message when none existed")
	}
}

func TestCompact_EmptyHistory(t *testing.T) {
	result, err := session.Compact(
		context.Background(),
		&stubProvider{response: ""},
		"stub/model", nil,
	)
	if err != nil {
		t.Fatalf("Compact: %v", err)
	}
	if len(result.History) != 0 {
		t.Errorf("empty history should produce empty result, got %d messages", len(result.History))
	}
}

func TestCompact_IncludesToolActivity(t *testing.T) {
	p := &captureStub{response: "Used read on main.go."}
	history := []llm.Message{
		{Role: llm.RoleSystem, Content: "base"},
		{Role: llm.RoleSystem, Content: "goal"},
		{Role: llm.RoleUser, Content: "inspect"},
		{Role: llm.RoleAssistant, Content: "reading", ToolCalls: []llm.ToolCall{{ID: "1", Name: "read"}}},
		{Role: llm.RoleTool, Content: "package main", ToolCallID: "1"},
	}
	result, err := session.Compact(context.Background(), p, "stub/model", history)
	if err != nil {
		t.Fatalf("Compact: %v", err)
	}
	if p.last == nil || !strings.Contains(p.last.Messages[0].Content, "read") {
		t.Fatalf("summary prompt missing tool activity: %#v", p.last)
	}
	if !strings.Contains(p.last.Messages[0].Content, "package main") {
		t.Fatal("summary prompt missing tool result")
	}
	if len(result.History) < 2 || result.History[0].Content != "base" || result.History[1].Content != "goal" {
		t.Fatalf("leading system lost: %+v", result.History)
	}
}

func TestCompact_WithKeepRecent_PreservesTailToolPairs(t *testing.T) {
	p := &captureStub{response: "summary of the old middle"}
	history := []llm.Message{
		{Role: llm.RoleSystem, Content: "base"},
		{Role: llm.RoleUser, Content: "old task"},
		{Role: llm.RoleAssistant, Content: "old", ToolCalls: []llm.ToolCall{{ID: "old", Name: "read"}}},
		{Role: llm.RoleTool, Content: "old file body", ToolCallID: "old"},
		{Role: llm.RoleUser, Content: "recent task"},
		{Role: llm.RoleAssistant, Content: "recent", ToolCalls: []llm.ToolCall{{ID: "new", Name: "grep"}}},
		{Role: llm.RoleTool, Content: "recent match", ToolCallID: "new"},
	}
	result, err := session.Compact(context.Background(), p, "stub/model", history, session.WithKeepRecent(3))
	if err != nil {
		t.Fatalf("Compact: %v", err)
	}

	// The recent tail (assistant tool_use + its tool_result) must survive verbatim.
	tail := result.History[len(result.History)-3:]
	if tail[0].Role != llm.RoleUser || tail[0].Content != "recent task" {
		t.Fatalf("recent user turn dropped: %+v", tail[0])
	}
	if len(tail[1].ToolCalls) != 1 || tail[1].ToolCalls[0].ID != "new" {
		t.Fatalf("recent tool_use dropped: %+v", tail[1])
	}
	if tail[2].Role != llm.RoleTool || tail[2].ToolCallID != "new" {
		t.Fatalf("recent tool_result dropped: %+v", tail[2])
	}

	// The old middle should be summarised, and its tool activity fed to the LLM.
	if !strings.Contains(p.last.Messages[0].Content, "old file body") {
		t.Fatal("summary prompt should include the summarised middle's tool activity")
	}
	if strings.Contains(p.last.Messages[0].Content, "recent match") {
		t.Fatal("kept tail must not be sent to the summariser")
	}
}

func TestCompact_WithKeepRecent_AlignsTailOffToolResult(t *testing.T) {
	p := &captureStub{response: "s"}
	history := []llm.Message{
		{Role: llm.RoleUser, Content: "u"},
		{Role: llm.RoleAssistant, Content: "a", ToolCalls: []llm.ToolCall{{ID: "1", Name: "read"}}},
		{Role: llm.RoleTool, Content: "body", ToolCallID: "1"},
	}
	// keepRecent=1 would start the tail on the tool_result; alignment must pull
	// the boundary back so its assistant tool_use is kept with it.
	result, err := session.Compact(context.Background(), p, "stub/model", history, session.WithKeepRecent(1))
	if err != nil {
		t.Fatalf("Compact: %v", err)
	}
	last := result.History[len(result.History)-2:]
	if len(last[0].ToolCalls) != 1 || last[1].Role != llm.RoleTool {
		t.Fatalf("tail must keep the tool_use/tool_result pair together: %+v", last)
	}
}

type captureStub struct {
	response string
	last     *llm.Request
}

func (p *captureStub) ID() string          { return "stub" }
func (p *captureStub) SupportsTools() bool { return false }
func (p *captureStub) Send(_ context.Context, req *llm.Request) (*llm.Response, error) {
	p.last = req
	return &llm.Response{Content: p.response}, nil
}
func (p *captureStub) Stream(_ context.Context, _ *llm.Request) (llm.StreamIterator, error) {
	return nil, nil
}
