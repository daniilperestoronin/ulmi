package llm

import "context"

// Provider is the common interface that every LLM backend must implement.
type Provider interface {
	// ID returns the unique provider identifier (e.g. "ollama", "openai").
	ID() string

	// Send sends a complete request and waits for the full response.
	Send(ctx context.Context, req *Request) (*Response, error)

	// Stream sends a request and returns an iterator over streaming events.
	// The caller must call Close on the iterator when done.
	Stream(ctx context.Context, req *Request) (StreamIterator, error)

	// SupportsTools reports whether this provider supports tool calling.
	SupportsTools() bool
}

// ModelInfo contains metadata about a model.
type ModelInfo struct {
	// ID is the fully-qualified model identifier: "provider/name" (e.g. "ollama/qwen3").
	ID string
	// Provider is the provider portion of the ID (e.g. "ollama").
	Provider string
	// Name is the model-only portion of the ID (e.g. "qwen3").
	Name string
	// ContextWindow is the maximum number of tokens in the context.
	ContextWindow int
	// MaxOutput is the maximum number of tokens the model can generate.
	MaxOutput int
	// Temperature overrides the default sampling temperature for this model.
	Temperature float64
	// ThinkingBudget enables extended thinking when > 0 (Anthropic, Gemini).
	ThinkingBudget int
	// SupportsTools reports whether the model supports function calling.
	SupportsTools bool
	// InputPrice is the cost per 1M input tokens in USD (0 for local models).
	InputPrice float64
	// OutputPrice is the cost per 1M output tokens in USD (0 for local models).
	OutputPrice float64
	// CacheReadPrice is the cost per 1M cache-read tokens in USD.
	// When 0 and InputPrice > 0, CalculateUsageCost uses 10% of InputPrice.
	CacheReadPrice float64
	// CacheWritePrice is the cost per 1M cache-write tokens in USD.
	// When 0 and InputPrice > 0, CalculateUsageCost uses 125% of InputPrice.
	CacheWritePrice float64
}
