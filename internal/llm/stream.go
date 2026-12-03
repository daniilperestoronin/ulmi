package llm

import "context"

// EventType classifies a streaming event.
type EventType string

const (
	// EventTextDelta carries a partial text chunk from the model.
	EventTextDelta EventType = "text_delta"
	// EventThinkingDelta carries a partial extended-thinking/reasoning chunk
	// (Anthropic, Gemini, OpenAI o-series models).
	EventThinkingDelta EventType = "thinking_delta"
	// EventToolCallDelta carries a partial tool-call chunk.
	EventToolCallDelta EventType = "tool_call_delta"
	// EventDone signals that the stream is complete and includes final usage stats.
	EventDone EventType = "done"
)

// StreamEvent is a single event emitted by a StreamIterator.
type StreamEvent struct {
	Type      EventType
	Content   string         // set for EventTextDelta / EventThinkingDelta
	ToolCall  *ToolCallDelta // set for EventToolCallDelta
	ToolCalls []ToolCall     // set for EventDone when the model requested tool use
	Usage     *Usage         // set for EventDone
}

// ToolCallDelta is a partial tool-call update.
type ToolCallDelta struct {
	ID        string
	Name      string
	Arguments string // accumulates across deltas
}

// StreamIterator reads events from a streaming LLM response.
// Callers must call Close even if Next returned an error.
type StreamIterator interface {
	// Next returns the next event. Callers pass the stream context; if it is
	// canceled, Next returns ctx.Err() immediately. A natural end is
	// (EventDone, nil). Transport and parse failures return a non-nil error.
	Next(ctx context.Context) (StreamEvent, error)
	// Close releases underlying resources (HTTP body, etc.).
	Close() error
}
