package tui

import (
	"context"
	"strings"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/llm"
	"github.com/daniilperestoronin/ulmi/internal/tui/proj"
)

type ctxTestProvider struct{}

func (ctxTestProvider) ID() string          { return "mock" }
func (ctxTestProvider) SupportsTools() bool { return false }
func (ctxTestProvider) Send(context.Context, *llm.Request) (*llm.Response, error) {
	return &llm.Response{}, nil
}
func (ctxTestProvider) Stream(context.Context, *llm.Request) (llm.StreamIterator, error) {
	return nil, nil
}

func TestApp_buildContextData_Breakdown(t *testing.T) {
	app := New(ctxTestProvider{}, "ollama/qwen3", nil,
		WithModelInfo(llm.ModelInfo{ID: "ollama/qwen3", ContextWindow: 32_000, MaxOutput: 4_096}),
		WithSystemPrompt("You are a helpful coding agent."),
	)
	app.sess.History = append(app.sess.History, llm.Message{
		Role:    llm.RoleUser,
		Content: "Please review the authentication package.",
	})

	data := buildContextData(app)
	if data.Model != "ollama/qwen3" {
		t.Fatalf("model = %q", data.Model)
	}
	if data.ContextWindow != 32_000 {
		t.Fatalf("window = %d", data.ContextWindow)
	}
	if data.EstimatedTotal <= 0 {
		t.Fatalf("estimated total = %d, want > 0", data.EstimatedTotal)
	}
	if data.MessageCount < 2 {
		t.Fatalf("message count = %d, want >= 2", data.MessageCount)
	}

	labels := map[string]int{}
	for _, s := range data.Sections {
		labels[s.Label] = s.Tokens
	}
	if labels["System prompt"] <= 0 {
		t.Fatalf("system tokens = %d", labels["System prompt"])
	}
	if labels["Conversation"] <= 0 {
		t.Fatalf("conversation tokens = %d", labels["Conversation"])
	}
	if data.CompactHint == "" {
		t.Fatal("expected compact hint")
	}
	if !strings.Contains(strings.ToLower(data.CompactHint), "healthy") &&
		!strings.Contains(strings.ToLower(data.CompactHint), "compact") {
		t.Fatalf("unexpected hint %q", data.CompactHint)
	}
}

func TestApp_buildContextData_IncludesCacheHitRate(t *testing.T) {
	app := New(ctxTestProvider{}, "ollama/qwen3", nil,
		WithModelInfo(llm.ModelInfo{ID: "ollama/qwen3", ContextWindow: 32_000, MaxOutput: 4_096}),
		WithSystemPrompt("You are a helpful coding agent."),
	)
	app.sess.Stats.AddUsage(llm.Usage{InputTokens: 100, CacheReadTokens: 900, CacheWriteTokens: 50})
	data := buildContextData(app)
	if data.CacheReadTokens != 900 {
		t.Errorf("CacheReadTokens = %d, want 900", data.CacheReadTokens)
	}
	if data.CacheWriteTokens != 50 {
		t.Errorf("CacheWriteTokens = %d, want 50", data.CacheWriteTokens)
	}
	if data.CacheHitRate != 0.9 {
		t.Errorf("CacheHitRate = %v, want 0.9", data.CacheHitRate)
	}
}

func TestApp_buildContextData_IncludesInFlightAssistant(t *testing.T) {
	app := New(ctxTestProvider{}, "ollama/qwen3", nil,
		WithModelInfo(llm.ModelInfo{ID: "ollama/qwen3", ContextWindow: 32_000, MaxOutput: 4_096}),
		WithSystemPrompt("You are a helpful coding agent."),
	)
	app.chat.SetSize(80, 20)
	app.sess.History = append(app.sess.History, llm.Message{Role: llm.RoleUser, Content: "hi"})
	before := buildContextData(app).EstimatedTotal

	app.turn.Stream.Streaming = true
	app.chat.AddMessage("assistant", strings.Repeat("in-flight text ", 400))
	after := buildContextData(app).EstimatedTotal
	if after <= before {
		t.Fatalf("in-flight assistant not counted: before=%d after=%d", before, after)
	}
}

func TestContextCompactHint_NearFull(t *testing.T) {
	hint := proj.ContextCompactHint(29_000, 32_000, 0, 0)
	if !strings.Contains(strings.ToLower(hint), "compact") {
		t.Fatalf("hint = %q", hint)
	}
}
