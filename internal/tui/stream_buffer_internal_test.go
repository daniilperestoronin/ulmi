package tui

import (
	"context"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/llm"
)

type streamBufMockProvider struct{}

func (streamBufMockProvider) ID() string          { return "mock" }
func (streamBufMockProvider) SupportsTools() bool { return false }
func (streamBufMockProvider) Send(_ context.Context, _ *llm.Request) (*llm.Response, error) {
	return &llm.Response{}, nil
}
func (streamBufMockProvider) Stream(_ context.Context, _ *llm.Request) (llm.StreamIterator, error) {
	return nil, nil
}

// TestApp_AppendStreamToken_SurvivesValueCopy guards the Bubble Tea value-receiver
// path: Update returns App by value, so stream coalescing buffers must remain
// safe after a struct copy (strings.Builder is not).
func TestApp_AppendStreamToken_SurvivesValueCopy(t *testing.T) {
	app := New(streamBufMockProvider{}, "ollama/qwen3", nil)
	app.chat.SetSize(80, 20)
	app.chat.AddMessage("assistant", "")
	app = beginStream(app)

	appendStreamToken(app, streamTokenMsg{Token: "Hel"})
	// Simulate tea.Model returned by value between stream tokens.
	copied := app
	appendStreamToken(copied, streamTokenMsg{Token: "lo"})
	appendStreamToken(copied, streamTokenMsg{Token: "!"})
	copied = flushStreamBuffers(copied)

	if got := copied.chat.LastAssistantText(); got != "Hello!" {
		t.Fatalf("assistant text = %q, want %q", got, "Hello!")
	}
	if copied.turn.Stream != app.turn.Stream {
		t.Fatal("stream pointer must be shared across App value copies")
	}
}

func TestApp_AppendStreamToken_ThinkingSurvivesValueCopy(t *testing.T) {
	app := New(streamBufMockProvider{}, "ollama/qwen3", nil)
	app.showThinking = true
	app.chat.SetSize(80, 20)
	app.chat.AddMessage("assistant", "")
	app = beginStream(app)

	appendStreamToken(app, streamTokenMsg{Token: "think", IsThinking: true})
	copied := app
	appendStreamToken(copied, streamTokenMsg{Token: "ing", IsThinking: true})
	copied = flushStreamBuffers(copied)

	if copied.turn.Stream.PendingThinking != "" || copied.turn.Stream.PendingText != "" {
		t.Fatalf("buffers should be empty after flush, got text=%q thinking=%q",
			copied.turn.Stream.PendingText, copied.turn.Stream.PendingThinking)
	}
}
