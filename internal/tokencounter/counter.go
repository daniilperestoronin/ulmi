// Package tokencounter provides token estimation, cost calculation, and
// context-window management for LLM conversations.
//
// # Token estimation
//
// Exact token counting requires the model's BPE vocabulary, which changes per
// model family and involves large lookup tables.  For the purposes of a status
// bar and auto-compact trigger, a fast character-based heuristic is sufficient
// (accurate to within ±15 % of exact counts for typical English/code text).
//
// Heuristics used:
//   - OpenAI (cl100k_base, tiktoken): ~4 chars/token
//   - Anthropic (claude tokenizer):  ~3.8 chars/token
//   - Google (Gemini):                ~4 chars/token
//   - Local / unknown:               ~4 chars/token (safe default)
//
// Each Message carries a fixed overhead of 4 tokens for role metadata.
//
// # Cost calculation
//
// Costs are denominated in USD and computed from per-million-token prices
// stored in llm.ModelInfo.  Local models (Ollama) have zero prices, so the
// cost display is suppressed for them automatically.
//
// # History compaction
//
// CompactHistory trims a conversation history when it approaches the context
// window limit.  It preserves the system prompt and the most recent N messages,
// replacing the removed middle section with a single synthetic summary message
// so the model is aware that earlier context was truncated.
package tokencounter

import (
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/daniilperestoronin/ulmi/internal/llm"
)

// tokensPerChar is the estimated number of characters per token for each model
// family.  These ratios are empirically derived from public benchmark data.
//
// Lower ratio → more tokens per character (code-heavy models).
// Higher ratio → fewer tokens per character (natural-language-heavy models).
const (
	charsPerTokenDefault   = 4.0 // safe fallback
	charsPerTokenOpenAI    = 4.0 // cl100k_base (GPT-4, GPT-4.1, o-series)
	charsPerTokenAnthropic = 3.8 // claude tokenizer
	charsPerTokenGoogle    = 4.0 // Gemini tokenizer
	charsPerTokenOllama    = 4.0 // varies; 4.0 is a safe default
)

// messageOverhead is the fixed number of extra tokens per message that the
// provider adds for role delimiters, sequence boundaries, etc.
const messageOverhead = 4

// DefaultAutoCompactFraction is the share of the model context window that
// triggers automatic history compaction.
const DefaultAutoCompactFraction = 0.80

// AutoCompactThreshold returns the token count that should trigger compact.
// When window is known it uses DefaultAutoCompactFraction of that window;
// otherwise it falls back to the configured absolute threshold.
func AutoCompactThreshold(window, fallback int) int {
	if window > 0 {
		return int(float64(window) * DefaultAutoCompactFraction)
	}
	return fallback
}

// ── Counter ───────────────────────────────────────────────────────────────────

// Counter estimates token counts for a given model family.
// All methods are safe to call concurrently.
type Counter struct {
	charsPerToken float64
}

// New returns a Counter tuned for modelID.
// The model ID should be in "provider/model" format (e.g. "openai/gpt-4.1").
// Unknown models fall back to the default 4-chars/token heuristic.
func New(modelID string) *Counter {
	return &Counter{charsPerToken: charsPerTokenFor(modelID)}
}

// Default returns a Counter using the default heuristic (4 chars/token).
// Use this when no model information is available.
func Default() *Counter {
	return &Counter{charsPerToken: charsPerTokenDefault}
}

// Estimate returns the estimated token count for a single text string.
func (c *Counter) Estimate(text string) int {
	if text == "" {
		return 0
	}
	runes := utf8.RuneCountInString(text)
	return max(1, int(float64(runes)/c.charsPerToken))
}

// EstimateMessages estimates the total token count for a slice of messages.
// Each message incurs a fixed overhead of messageOverhead tokens for metadata.
func (c *Counter) EstimateMessages(msgs []llm.Message) int {
	total := 0
	for _, msg := range msgs {
		total += messageOverhead + c.Estimate(msg.Content)
		for _, tc := range msg.ToolCalls {
			total += c.Estimate(tc.Name) + c.Estimate(tc.Arguments)
		}
		if msg.ToolCallID != "" {
			total += 2 // small overhead for the tool call ID itself
		}
	}
	return total
}

// ── Cost calculation ──────────────────────────────────────────────────────────

// CalculateCost returns the estimated cost in USD for input/output token counts.
// Returns 0 when the model has no pricing information (e.g. local Ollama models).
// Prefer CalculateUsageCost when cache or reasoning tokens are available.
func CalculateCost(info llm.ModelInfo, inputTokens, outputTokens int) float64 {
	return CalculateUsageCost(info, llm.Usage{
		InputTokens:  inputTokens,
		OutputTokens: outputTokens,
	})
}

// CalculateUsageCost returns the estimated USD cost for a Usage record,
// including cache read/write when priced (or using Anthropic-style defaults).
// Returns 0 when the model has no pricing information.
func CalculateUsageCost(info llm.ModelInfo, u llm.Usage) float64 {
	if info.InputPrice == 0 && info.OutputPrice == 0 &&
		info.CacheReadPrice == 0 && info.CacheWritePrice == 0 {
		return 0
	}
	cacheReadPrice := info.CacheReadPrice
	if cacheReadPrice == 0 && info.InputPrice > 0 {
		cacheReadPrice = info.InputPrice * 0.1
	}
	cacheWritePrice := info.CacheWritePrice
	if cacheWritePrice == 0 && info.InputPrice > 0 {
		cacheWritePrice = info.InputPrice * 1.25
	}
	return float64(u.InputTokens)*info.InputPrice/1e6 +
		float64(u.OutputTokens)*info.OutputPrice/1e6 +
		float64(u.CacheReadTokens)*cacheReadPrice/1e6 +
		float64(u.CacheWriteTokens)*cacheWritePrice/1e6
}

// FormatCost returns a human-readable cost string (e.g. "$0.0042" or "$2.15").
// Returns an empty string when cost is zero.
func FormatCost(cost float64) string {
	if cost == 0 {
		return ""
	}
	if cost < 0.01 {
		return fmt.Sprintf("$%.4f", cost)
	}
	return fmt.Sprintf("$%.2f", cost)
}

// FormatTokenCount returns a compact token count (e.g. "1.2k", "45").
func FormatTokenCount(n int) string {
	if n < 0 {
		n = 0
	}
	switch {
	case n >= 1_000_000:
		return fmt.Sprintf("%.1fM", float64(n)/1_000_000)
	case n >= 10_000:
		return fmt.Sprintf("%.0fk", float64(n)/1000)
	case n >= 1000:
		return fmt.Sprintf("%.1fk", float64(n)/1000)
	default:
		return strconv.Itoa(n)
	}
}

// FormatUsageLine returns a compact per-turn usage footer, e.g.
// "tokens: 1.2k↑ 300↓ · $0.0042". Returns "" when usage is empty.
func FormatUsageLine(u llm.Usage, cost float64) string {
	if u.IsZero() && cost == 0 {
		return ""
	}
	counts := make([]string, 0, 2)
	if in := u.InputTokens + u.CacheReadTokens; in > 0 {
		counts = append(counts, FormatTokenCount(in)+"↑")
	}
	if u.OutputTokens > 0 {
		counts = append(counts, FormatTokenCount(u.OutputTokens)+"↓")
	}
	extras := make([]string, 0, 2)
	if extra := formatCacheExtra(u); extra != "" {
		extras = append(extras, extra)
	}
	if c := FormatCost(cost); c != "" {
		extras = append(extras, c)
	}
	body := strings.Join(counts, " ")
	if len(extras) > 0 {
		extra := strings.Join(extras, " · ")
		if body != "" {
			body += " · " + extra
		} else {
			body = extra
		}
	}
	return "tokens: " + body
}

func formatCacheExtra(u llm.Usage) string {
	if u.CacheReadTokens <= 0 {
		return ""
	}
	s := FormatTokenCount(u.CacheReadTokens) + " cache"
	if pct := int(u.CacheHitRate()*100 + 0.5); pct > 0 {
		s += fmt.Sprintf(" (%d%%)", pct)
	}
	return s
}

// ── History compaction ────────────────────────────────────────────────────────

// CompactResult is the outcome of a CompactHistory operation.
type CompactResult struct {
	// History is the trimmed message slice.
	History []llm.Message
	// RemovedCount is the number of messages that were replaced.
	RemovedCount int
	// EstimatedTokens is the token count of the compacted history.
	EstimatedTokens int
}

// CompactHistory trims msgs to fit within a smaller context, keeping:
//  1. The system prompt (first message if role == system).
//  2. The last keepLast messages (preserving complete request/response turns).
//
// Removed messages are replaced with a single synthetic assistant message
// that informs the model that context was compacted.
//
// keepLast must be ≥ 2.  Values < 2 are silently raised to 2.
// Returns the original slice unchanged if no compaction is needed
// (i.e. total messages ≤ keepLast + 1 system).
func (c *Counter) CompactHistory(msgs []llm.Message, keepLast int) CompactResult {
	if keepLast < 2 {
		keepLast = 2
	}

	// Determine the system-prompt boundary (all leading system messages).
	sysCount := leadingSystemCount(msgs)

	// Nothing to compact.
	if len(msgs) <= sysCount+keepLast {
		return CompactResult{
			History:         msgs,
			RemovedCount:    0,
			EstimatedTokens: c.EstimateMessages(msgs),
		}
	}

	cutFrom := sysCount
	cutTo := alignKeepStart(msgs, len(msgs)-keepLast, sysCount)
	if cutTo <= cutFrom {
		return CompactResult{
			History:         msgs,
			RemovedCount:    0,
			EstimatedTokens: c.EstimateMessages(msgs),
		}
	}
	removed := cutTo - cutFrom

	summary := buildSummaryMessage(msgs[cutFrom:cutTo])

	compacted := make([]llm.Message, 0, sysCount+1+keepLast)
	compacted = append(compacted, msgs[:sysCount]...)
	compacted = append(compacted, summary)
	compacted = append(compacted, msgs[cutTo:]...)

	return CompactResult{
		History:         compacted,
		RemovedCount:    removed,
		EstimatedTokens: c.EstimateMessages(compacted),
	}
}

func leadingSystemCount(msgs []llm.Message) int {
	n := 0
	for n < len(msgs) && msgs[n].Role == llm.RoleSystem {
		n++
	}
	return n
}

func alignKeepStart(msgs []llm.Message, cutTo, sysCount int) int {
	if cutTo < 0 {
		cutTo = 0
	}
	for cutTo > sysCount && cutTo < len(msgs) && msgs[cutTo].Role == llm.RoleTool {
		cutTo--
	}
	return cutTo
}

// buildSummaryMessage constructs a synthetic assistant turn that informs the
// model of the compaction.
func buildSummaryMessage(removed []llm.Message) llm.Message {
	// Build a lightweight summary of the removed turns.
	var sb strings.Builder
	fmt.Fprintf(&sb,
		"[Context compacted: %d earlier messages were removed to stay within the context window. "+
			"Topics covered: ",
		len(removed),
	)

	// Collect the first few words of each user turn to give the model a hint
	// about what was discussed.
	topics := make([]string, 0, len(removed))
	for _, msg := range removed {
		if msg.Role == llm.RoleUser && msg.Content != "" {
			preview := firstWords(msg.Content, 8)
			if preview != "" {
				topics = append(topics, preview)
			}
		}
	}
	if len(topics) == 0 {
		sb.WriteString("(no user messages in removed context)")
	} else {
		sb.WriteString(strings.Join(topics, "; "))
	}
	sb.WriteString("]")

	return llm.Message{
		Role:    llm.RoleAssistant,
		Content: sb.String(),
	}
}

// firstWords returns at most n whitespace-separated words from s.
func firstWords(s string, n int) string {
	words := strings.Fields(s)
	if len(words) > n {
		words = words[:n]
	}
	return strings.Join(words, " ")
}

// ── Helpers ───────────────────────────────────────────────────────────────────

// charsPerTokenFor returns the chars-per-token ratio for the given model ID.
func charsPerTokenFor(modelID string) float64 {
	providerID, _, ok := splitModelID(modelID)
	if !ok {
		return charsPerTokenDefault
	}
	switch providerID {
	case "openai":
		return charsPerTokenOpenAI
	case "anthropic":
		return charsPerTokenAnthropic
	case "gemini":
		return charsPerTokenGoogle
	case "ollama":
		return charsPerTokenOllama
	default:
		return charsPerTokenDefault
	}
}

// splitModelID extracts the provider portion from "provider/model".
func splitModelID(id string) (providerID, modelName string, ok bool) {
	idx := strings.IndexByte(id, '/')
	if idx < 0 {
		return id, id, false
	}
	return id[:idx], id[idx+1:], true
}
