// Package llm defines the common interfaces and types for LLM providers.
package llm

import "encoding/json"

// Role represents the role of a conversation participant.
type Role string

// Conversation roles used in Message.Role.
const (
	RoleSystem    Role = "system"
	RoleUser      Role = "user"
	RoleAssistant Role = "assistant"
	RoleTool      Role = "tool"
)

// Message is a single turn in a conversation.
type Message struct {
	Role         Role          `json:"role"`
	Content      string        `json:"content"`
	ToolCallID   string        `json:"tool_call_id,omitempty"` // populated for tool-result messages
	ToolCalls    []ToolCall    `json:"tool_calls,omitempty"`   // populated for assistant messages that call tools
	CacheControl *CacheControl `json:"cache_control,omitempty"`
}

// CacheTTL is the desired lifetime of a prompt-cache entry.
type CacheTTL string

// Supported cache lifetimes. Providers that do not honor a given TTL ignore it.
const (
	CacheTTL5m CacheTTL = "5m"
	CacheTTL1h CacheTTL = "1h"
)

// CacheControl marks a message as a cache breakpoint. Providers with explicit
// breakpoints (Anthropic) place cache_control on this block; others ignore it.
type CacheControl struct {
	// TTL is the cache lifetime for this breakpoint. Empty uses CacheConfig.TTL.
	TTL CacheTTL `json:"ttl,omitempty"`
}

// DefaultCacheTTL is the cache lifetime used when none is configured. Long-lived
// interactive sessions often idle longer than 5m between turns, so a 1h window
// keeps the prefix a cache-read (−90%) instead of a re-written cache-write.
const DefaultCacheTTL = CacheTTL1h

// CacheConfig controls provider-side prompt caching for a request.
// The zero value is disabled so existing callers keep sending uncached requests.
type CacheConfig struct {
	// Enabled turns caching on for this request.
	Enabled bool
	// TTL is the cache lifetime. Empty means DefaultCacheTTL (1h).
	TTL CacheTTL
	// MinTokens is the minimum prefix size before a breakpoint is placed.
	// Zero lets the provider apply its own floor.
	MinTokens int
	// Key is an optional OpenAI prompt_cache_key. Empty derives a prefix hash.
	Key string
	// Resource is a Gemini cachedContent resource name.
	Resource string
}

// TTLOrDefault returns c.TTL, or DefaultCacheTTL (1h) when unset.
func (c CacheConfig) TTLOrDefault() CacheTTL {
	if c.TTL == "" {
		return DefaultCacheTTL
	}
	return c.TTL
}

// ToolCall represents a single function call requested by the model.
type ToolCall struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Arguments string `json:"arguments"` // JSON-encoded arguments
}

// ToolDefinition describes a tool available to the model.
type ToolDefinition struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Parameters  json.RawMessage `json:"parameters"` // JSON Schema object
}

// Request is the input to a provider's Send or Stream call.
type Request struct {
	Model       string
	Messages    []Message
	Tools       []ToolDefinition
	MaxTokens   int
	Temperature float64
	Stream      bool

	// ContextWindow, when > 0, is the model's context size. Ollama sends this
	// as options.num_ctx; other providers typically configure it server-side.
	ContextWindow int

	// ThinkingBudget, when > 0, enables extended thinking/reasoning:
	//  - Anthropic: enables thinking blocks (budget_tokens, min 1024)
	//  - Gemini: enables thinkingConfig (thinkingBudget)
	//  - OpenAI: maps to reasoning_effort (low/medium/high)
	ThinkingBudget int

	// Cache controls provider-side prompt caching. Zero value is disabled.
	Cache CacheConfig
}

// CacheEnabled reports whether r requests prompt caching.
func (r *Request) CacheEnabled() bool {
	return r != nil && r.Cache.Enabled
}

// Response is the complete (non-streaming) output from a provider.
type Response struct {
	Content    string
	ToolCalls  []ToolCall
	Model      string
	Usage      Usage
	StopReason string

	// ThinkingContent holds the internal reasoning text produced when
	// extended thinking is enabled (Anthropic, Gemini, OpenAI o-series).
	ThinkingContent string
}

// Usage holds token consumption counters for a single LLM call.
type Usage struct {
	InputTokens      int // non-cached prompt tokens (provider-reported)
	OutputTokens     int
	ReasoningTokens  int // subset of output for reasoning models (when reported)
	CacheReadTokens  int
	CacheWriteTokens int
	TotalTokens      int
}

// IsZero reports whether no token counts were recorded.
func (u Usage) IsZero() bool {
	return u.InputTokens == 0 && u.OutputTokens == 0 &&
		u.ReasoningTokens == 0 && u.CacheReadTokens == 0 && u.CacheWriteTokens == 0 &&
		u.TotalTokens == 0
}

// Add returns the component-wise sum of u and other.
func (u Usage) Add(other Usage) Usage {
	sum := Usage{
		InputTokens:      u.InputTokens + other.InputTokens,
		OutputTokens:     u.OutputTokens + other.OutputTokens,
		ReasoningTokens:  u.ReasoningTokens + other.ReasoningTokens,
		CacheReadTokens:  u.CacheReadTokens + other.CacheReadTokens,
		CacheWriteTokens: u.CacheWriteTokens + other.CacheWriteTokens,
		TotalTokens:      u.TotalTokens + other.TotalTokens,
	}
	if sum.TotalTokens == 0 {
		sum.TotalTokens = sum.InputTokens + sum.OutputTokens +
			sum.CacheReadTokens + sum.CacheWriteTokens
	}
	return sum
}

// ContextTokens estimates how much of the context window this call occupied
// (prompt = fresh input + cache reads).
func (u Usage) ContextTokens() int {
	n := u.InputTokens + u.CacheReadTokens
	if n > 0 {
		return n
	}
	return u.TotalTokens
}

// CacheHitRate is cache-read tokens as a fraction of the prompt
// (fresh input + cache reads). Returns 0 when the prompt is empty.
func (u Usage) CacheHitRate() float64 {
	prompt := u.InputTokens + u.CacheReadTokens
	if prompt <= 0 {
		return 0
	}
	return float64(u.CacheReadTokens) / float64(prompt)
}
