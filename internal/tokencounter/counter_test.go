package tokencounter_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/llm"
	"github.com/daniilperestoronin/ulmi/internal/tokencounter"
)

// ── Counter.Estimate ──────────────────────────────────────────────────────────

func TestEstimate_EmptyString(t *testing.T) {
	t.Parallel()
	c := tokencounter.New("openai/gpt-4.1")
	if got := c.Estimate(""); got != 0 {
		t.Errorf("empty string: got %d, want 0", got)
	}
}

func TestEstimate_ShortText(t *testing.T) {
	t.Parallel()
	c := tokencounter.Default()
	// "Hello" = 5 chars → ceil(5/4) = 2 tokens (at least 1)
	got := c.Estimate("Hello")
	if got < 1 {
		t.Errorf("short text: got %d, want ≥ 1", got)
	}
}

func TestEstimate_LongText(t *testing.T) {
	t.Parallel()
	c := tokencounter.New("anthropic/claude-sonnet-4-5")
	// 400 chars → ~105 tokens at 3.8 chars/token
	text := strings.Repeat("a", 400)
	got := c.Estimate(text)
	if got < 80 || got > 150 {
		t.Errorf("400-char text: got %d tokens, want 80–150", got)
	}
}

func TestEstimate_UnicodeText(t *testing.T) {
	t.Parallel()
	c := tokencounter.Default()
	// Japanese characters are multi-byte but single runes; counter uses rune count
	text := "こんにちは世界" // 7 runes
	got := c.Estimate(text)
	if got < 1 {
		t.Errorf("unicode text: got %d, want ≥ 1", got)
	}
}

func TestEstimate_ProviderVariants(t *testing.T) {
	t.Parallel()
	text := strings.Repeat("hello world ", 100) // 1200 chars

	tests := []struct{ model string }{
		{"openai/gpt-4.1"},
		{"anthropic/claude-sonnet-4-5"},
		{"gemini/gemini-2.5-pro"},
		{"ollama/qwen3"},
		{"unknown/model-x"},
	}
	for _, tt := range tests {
		c := tokencounter.New(tt.model)
		got := c.Estimate(text)
		if got < 200 || got > 500 {
			t.Errorf("model %q: Estimate(%d chars) = %d, want 200–500",
				tt.model, len(text), got)
		}
	}
}

// ── Counter.EstimateMessages ──────────────────────────────────────────────────

func TestEstimateMessages_Empty(t *testing.T) {
	t.Parallel()
	c := tokencounter.Default()
	if got := c.EstimateMessages(nil); got != 0 {
		t.Errorf("nil messages: got %d, want 0", got)
	}
}

func TestEstimateMessages_SingleMessage(t *testing.T) {
	t.Parallel()
	c := tokencounter.Default()
	msgs := []llm.Message{
		{Role: llm.RoleUser, Content: "What is 2+2?"},
	}
	got := c.EstimateMessages(msgs)
	if got < 5 {
		t.Errorf("single message: got %d tokens, want ≥ 5", got)
	}
}

func TestEstimateMessages_ConversationGrowsWithMessages(t *testing.T) {
	t.Parallel()
	c := tokencounter.Default()
	msgs1 := []llm.Message{
		{Role: llm.RoleUser, Content: "Hello"},
	}
	msgs2 := []llm.Message{
		{Role: llm.RoleUser, Content: "Hello"},
		{Role: llm.RoleAssistant, Content: "Hi there! How can I help?"},
	}
	t1 := c.EstimateMessages(msgs1)
	t2 := c.EstimateMessages(msgs2)
	if t2 <= t1 {
		t.Errorf("more messages should produce more tokens: t1=%d t2=%d", t1, t2)
	}
}

func TestEstimateMessages_WithToolCalls(t *testing.T) {
	t.Parallel()
	c := tokencounter.Default()
	msgs := []llm.Message{
		{
			Role:    llm.RoleAssistant,
			Content: "",
			ToolCalls: []llm.ToolCall{
				{ID: "tc1", Name: "read_file", Arguments: `{"path":"/tmp/test.go"}`},
			},
		},
	}
	got := c.EstimateMessages(msgs)
	if got < 10 {
		t.Errorf("message with tool calls: got %d tokens, want ≥ 10", got)
	}
}

// ── CalculateCost ─────────────────────────────────────────────────────────────

func TestCalculateCost_ZeroPricing(t *testing.T) {
	t.Parallel()
	info := llm.ModelInfo{Name: "ollama/qwen3", InputPrice: 0, OutputPrice: 0}
	cost := tokencounter.CalculateCost(info, 1000, 500)
	if cost != 0 {
		t.Errorf("zero-price model: got %.6f, want 0", cost)
	}
}

func TestCalculateCost_OpenAIGPT41(t *testing.T) {
	t.Parallel()
	// GPT-4.1: $2.00/M input, $8.00/M output
	info := llm.ModelInfo{InputPrice: 2.0, OutputPrice: 8.0}
	cost := tokencounter.CalculateCost(info, 1_000_000, 1_000_000)
	want := 2.0 + 8.0 // $10.00 for 1M input + 1M output
	if cost != want {
		t.Errorf("cost = %.4f, want %.4f", cost, want)
	}
}

func TestCalculateCost_AnthropicHaiku(t *testing.T) {
	t.Parallel()
	// Claude Haiku: $0.25/M input, $1.25/M output
	info := llm.ModelInfo{InputPrice: 0.25, OutputPrice: 1.25}
	cost := tokencounter.CalculateCost(info, 100_000, 10_000)
	// 100k × 0.25/1M + 10k × 1.25/1M = 0.025 + 0.0125 = 0.0375
	want := 0.025 + 0.0125
	if abs(cost-want) > 1e-9 {
		t.Errorf("cost = %.6f, want %.6f", cost, want)
	}
}

func TestCalculateUsageCost_IncludesCacheDefaults(t *testing.T) {
	t.Parallel()
	info := llm.ModelInfo{InputPrice: 3.0, OutputPrice: 15.0}
	cost := tokencounter.CalculateUsageCost(info, llm.Usage{
		InputTokens:      1_000_000,
		OutputTokens:     0,
		CacheReadTokens:  1_000_000,
		CacheWriteTokens: 1_000_000,
	})
	// input 3 + cache read 0.3 + cache write 3.75 = 7.05
	want := 3.0 + 0.3 + 3.75
	if abs(cost-want) > 1e-9 {
		t.Errorf("cost = %.6f, want %.6f", cost, want)
	}
}

func TestFormatUsageLine_Basic(t *testing.T) {
	t.Parallel()
	line := tokencounter.FormatUsageLine(llm.Usage{
		InputTokens:  1200,
		OutputTokens: 300,
	}, 0.0042)
	want := "tokens: 1.2k↑ 300↓ · $0.0042"
	if line != want {
		t.Errorf("got %q, want %q", line, want)
	}
}

func TestFormatUsageLine_Empty(t *testing.T) {
	t.Parallel()
	if got := tokencounter.FormatUsageLine(llm.Usage{}, 0); got != "" {
		t.Errorf("want empty, got %q", got)
	}
}

func TestFormatUsageLine_IncludesCache(t *testing.T) {
	t.Parallel()
	line := tokencounter.FormatUsageLine(llm.Usage{
		InputTokens:     100,
		CacheReadTokens: 900,
		OutputTokens:    10,
	}, 0)
	want := "tokens: 1.0k↑ 10↓ · 900 cache (90%)"
	if line != want {
		t.Errorf("got %q, want %q", line, want)
	}
}

func TestFormatTokenCount(t *testing.T) {
	t.Parallel()
	tests := []struct {
		n    int
		want string
	}{
		{0, "0"},
		{999, "999"},
		{1500, "1.5k"},
		{12_000, "12k"},
		{2_500_000, "2.5M"},
	}
	for _, tt := range tests {
		if got := tokencounter.FormatTokenCount(tt.n); got != tt.want {
			t.Errorf("FormatTokenCount(%d) = %q, want %q", tt.n, got, tt.want)
		}
	}
}

func TestCalculateUsageCost_ExplicitCachePrices(t *testing.T) {
	t.Parallel()
	info := llm.ModelInfo{
		InputPrice: 3, OutputPrice: 15,
		CacheReadPrice: 0.3, CacheWritePrice: 3.75,
	}
	cost := tokencounter.CalculateUsageCost(info, llm.Usage{
		InputTokens: 1_000_000, CacheReadTokens: 1_000_000, CacheWriteTokens: 1_000_000,
	})
	want := 3.0 + 0.3 + 3.75
	if abs(cost-want) > 1e-9 {
		t.Errorf("cost = %.6f, want %.6f", cost, want)
	}
}

func TestCalculateUsageCost_CachedThreeTurnsCheaper(t *testing.T) {
	t.Parallel()
	info := llm.ModelInfo{
		InputPrice: 3, OutputPrice: 15,
		CacheReadPrice: 0.3, CacheWritePrice: 3.75,
	}
	uncached := []llm.Usage{
		{InputTokens: 8500, OutputTokens: 200},
		{InputTokens: 8900, OutputTokens: 200},
		{InputTokens: 9300, OutputTokens: 200},
	}
	cached := []llm.Usage{
		{InputTokens: 8500, CacheWriteTokens: 8500, OutputTokens: 200},
		{InputTokens: 400, CacheReadTokens: 8500, OutputTokens: 200},
		{InputTokens: 400, CacheReadTokens: 8900, OutputTokens: 200},
	}
	var uncachedCost, cachedCost float64
	for _, u := range uncached {
		uncachedCost += tokencounter.CalculateUsageCost(info, u)
	}
	for _, u := range cached {
		cachedCost += tokencounter.CalculateUsageCost(info, u)
	}
	if cachedCost >= uncachedCost {
		t.Fatalf("cached session $%.6f was not cheaper than uncached $%.6f", cachedCost, uncachedCost)
	}
}

func TestFormatCost_Zero(t *testing.T) {
	t.Parallel()
	if s := tokencounter.FormatCost(0); s != "" {
		t.Errorf("FormatCost(0) = %q, want empty string", s)
	}
}

func TestFormatCost_Small(t *testing.T) {
	t.Parallel()
	s := tokencounter.FormatCost(0.00234)
	if s != "$0.0023" {
		t.Errorf("FormatCost(0.00234) = %q, want %q", s, "$0.0023")
	}
}

func TestFormatCost_Large(t *testing.T) {
	t.Parallel()
	s := tokencounter.FormatCost(3.14159)
	if s != "$3.14" {
		t.Errorf("FormatCost(3.14159) = %q, want %q", s, "$3.14")
	}
}

// ── CompactHistory ────────────────────────────────────────────────────────────

func TestCompactHistory_NoOpWhenShort(t *testing.T) {
	t.Parallel()
	c := tokencounter.Default()
	msgs := []llm.Message{
		{Role: llm.RoleSystem, Content: "You are a bot."},
		{Role: llm.RoleUser, Content: "Hello"},
		{Role: llm.RoleAssistant, Content: "Hi"},
	}
	result := c.CompactHistory(msgs, 6)
	if result.RemovedCount != 0 {
		t.Errorf("short history should not compact: removed %d", result.RemovedCount)
	}
	if len(result.History) != len(msgs) {
		t.Errorf("history length changed: got %d, want %d", len(result.History), len(msgs))
	}
}

func TestCompactHistory_RemovesMiddle(t *testing.T) {
	t.Parallel()
	c := tokencounter.Default()
	msgs := buildConversation(20) // 20 messages (no system prompt)
	result := c.CompactHistory(msgs, 4)

	if result.RemovedCount == 0 {
		t.Fatal("expected compaction for 20-message history with keepLast=4")
	}
	// Should keep: summary(1) + last 4 = 5
	if len(result.History) != 5 {
		t.Errorf("compacted history length = %d, want 5", len(result.History))
	}
}

func TestCompactHistory_PreservesSystemPrompt(t *testing.T) {
	t.Parallel()
	c := tokencounter.Default()
	sysPrompt := "You are a helpful assistant."
	msgs := append(
		[]llm.Message{{Role: llm.RoleSystem, Content: sysPrompt}},
		buildConversation(10)...,
	)
	result := c.CompactHistory(msgs, 2)

	if result.History[0].Role != llm.RoleSystem {
		t.Errorf("first message role = %q, want system", result.History[0].Role)
	}
	if result.History[0].Content != sysPrompt {
		t.Errorf("system prompt changed: got %q", result.History[0].Content)
	}
}

func TestCompactHistory_PreservesLastMessages(t *testing.T) {
	t.Parallel()
	c := tokencounter.Default()
	msgs := buildConversation(10)
	keepLast := 4
	result := c.CompactHistory(msgs, keepLast)

	// The last keepLast messages should be unchanged.
	origLast := msgs[len(msgs)-keepLast:]
	gotLast := result.History[len(result.History)-keepLast:]

	for i := range keepLast {
		if origLast[i].Content != gotLast[i].Content {
			t.Errorf("last message[%d] content changed: got %q, want %q",
				i, gotLast[i].Content, origLast[i].Content)
		}
	}
}

func TestCompactHistory_SummaryMessagePresent(t *testing.T) {
	t.Parallel()
	c := tokencounter.Default()
	msgs := buildConversation(10)
	result := c.CompactHistory(msgs, 2)

	// After sys (none here) should be a summary assistant message.
	if result.History[0].Role != llm.RoleAssistant {
		t.Errorf("expected summary assistant message, got role %q", result.History[0].Role)
	}
	if !strings.Contains(result.History[0].Content, "compacted") {
		t.Errorf("summary message does not contain 'compacted': %q", result.History[0].Content)
	}
}

func TestCompactHistory_EstimatedTokensDecreases(t *testing.T) {
	t.Parallel()
	c := tokencounter.Default()
	msgs := buildConversation(20)
	before := c.EstimateMessages(msgs)
	result := c.CompactHistory(msgs, 4)
	if result.EstimatedTokens >= before {
		t.Errorf("estimated tokens after compact (%d) should be less than before (%d)",
			result.EstimatedTokens, before)
	}
}

func TestCompactHistory_NoSystemPrompt(t *testing.T) {
	t.Parallel()
	c := tokencounter.Default()
	msgs := buildConversation(10)
	result := c.CompactHistory(msgs, 2)

	// Without a system prompt, the first message should be the summary.
	if result.History[0].Role != llm.RoleAssistant {
		t.Errorf("first message role = %q, want assistant (summary)", result.History[0].Role)
	}
}

func TestCompactHistory_KeepsAllLeadingSystem(t *testing.T) {
	t.Parallel()
	c := tokencounter.Default()
	msgs := []llm.Message{
		{Role: llm.RoleSystem, Content: "base"},
		{Role: llm.RoleSystem, Content: "dynamic"},
	}
	msgs = append(msgs, buildConversation(12)...)
	result := c.CompactHistory(msgs, 2)
	if result.History[0].Content != "base" || result.History[1].Content != "dynamic" {
		t.Fatalf("leading system lost: %+v", result.History[:2])
	}
}

func TestCompactHistory_DoesNotSplitToolPair(t *testing.T) {
	t.Parallel()
	c := tokencounter.Default()
	msgs := []llm.Message{
		{Role: llm.RoleSystem, Content: "sys"},
		{Role: llm.RoleUser, Content: "old"},
		{Role: llm.RoleAssistant, Content: "later", ToolCalls: []llm.ToolCall{{ID: "c1", Name: "read"}}},
		{Role: llm.RoleTool, Content: "file", ToolCallID: "c1"},
		{Role: llm.RoleUser, Content: "now"},
		{Role: llm.RoleAssistant, Content: "done"},
	}
	result := c.CompactHistory(msgs, 3)
	for i, m := range result.History {
		if m.Role != llm.RoleTool {
			continue
		}
		if i == 0 || result.History[i-1].Role != llm.RoleAssistant || len(result.History[i-1].ToolCalls) == 0 {
			t.Fatalf("orphan tool result at %d: %+v", i, result.History)
		}
	}
}

func TestAutoCompactThreshold(t *testing.T) {
	t.Parallel()
	if got := tokencounter.AutoCompactThreshold(100_000, 50_000); got != 80_000 {
		t.Errorf("window fraction: got %d", got)
	}
	if got := tokencounter.AutoCompactThreshold(0, 100_000); got != 100_000 {
		t.Errorf("fallback: got %d", got)
	}
}

// ── E2E: full compact cycle ───────────────────────────────────────────────────

// TestE2E_AutoCompactTrigger simulates the full token-tracking → compact cycle.
//
// Scenario:
//  1. Build a conversation that exceeds a hypothetical compact threshold.
//  2. Use EstimateMessages to measure the context size.
//  3. Trigger compact and verify the compacted history is within bounds.
func TestE2E_AutoCompactTrigger(t *testing.T) {
	t.Parallel()
	const compactThreshold = 500 // tokens
	const keepLast = 4

	c := tokencounter.New("openai/gpt-4.1")

	// Build a large conversation until it exceeds the threshold.
	var msgs []llm.Message
	msgs = append(msgs, llm.Message{Role: llm.RoleSystem, Content: "You are a helpful coding assistant."})

	iteration := 0
	for c.EstimateMessages(msgs) < compactThreshold {
		iteration++
		msgs = append(msgs,
			llm.Message{Role: llm.RoleUser, Content: "Please explain the implementation of function " + strings.Repeat("very_long_function_name", 5)},
			llm.Message{Role: llm.RoleAssistant, Content: "The function " + strings.Repeat("very_long_function_name", 5) + " works by doing X, Y, and Z in detail."},
		)
		if iteration > 200 {
			t.Fatal("test loop ran too long; threshold may not be reachable")
		}
	}

	beforeTokens := c.EstimateMessages(msgs)
	if beforeTokens < compactThreshold {
		t.Fatalf("pre-condition failed: %d tokens, want ≥ %d", beforeTokens, compactThreshold)
	}

	result := c.CompactHistory(msgs, keepLast)

	if result.RemovedCount == 0 {
		t.Error("expected at least one message to be removed")
	}
	// System prompt should still be present.
	if result.History[0].Role != llm.RoleSystem {
		t.Error("system prompt not preserved after compaction")
	}
	// Compacted history should be smaller.
	if result.EstimatedTokens >= beforeTokens {
		t.Errorf("compacted history not smaller: after=%d before=%d",
			result.EstimatedTokens, beforeTokens)
	}
	t.Logf("compact: %d msgs → %d msgs, %d → %d tokens (removed %d)",
		len(msgs), len(result.History), beforeTokens, result.EstimatedTokens, result.RemovedCount)
}

// TestE2E_CostAccumulation simulates accumulating cost across multiple turns.
func TestE2E_CostAccumulation(t *testing.T) {
	t.Parallel()
	model := llm.ModelInfo{
		ID:          "openai/gpt-4.1",
		InputPrice:  2.0,
		OutputPrice: 8.0,
	}

	// Simulate 5 turns each with 1000 input + 500 output tokens.
	turns := 5
	inputPerTurn := 1000
	outputPerTurn := 500

	totalInput := turns * inputPerTurn
	totalOutput := turns * outputPerTurn

	cost := tokencounter.CalculateCost(model, totalInput, totalOutput)

	// 5000 × $2/M + 2500 × $8/M = $0.01 + $0.02 = $0.03
	want := float64(totalInput)*model.InputPrice/1e6 + float64(totalOutput)*model.OutputPrice/1e6
	if abs(cost-want) > 1e-9 {
		t.Errorf("accumulated cost = %.6f, want %.6f", cost, want)
	}
	if cost <= 0 {
		t.Error("cost should be positive for paid model")
	}
	t.Logf("5 turns of %d in / %d out = %s", inputPerTurn, outputPerTurn, tokencounter.FormatCost(cost))
}

// ── helpers ───────────────────────────────────────────────────────────────────

// buildConversation creates n alternating user/assistant messages (no system prompt).
func buildConversation(n int) []llm.Message {
	msgs := make([]llm.Message, 0, n)
	for i := range n {
		if i%2 == 0 {
			msgs = append(msgs, llm.Message{
				Role:    llm.RoleUser,
				Content: fmt.Sprintf("User message number %d with some typical content about coding and Go.", i),
			})
		} else {
			msgs = append(msgs, llm.Message{
				Role:    llm.RoleAssistant,
				Content: fmt.Sprintf("Assistant response number %d explaining concepts and providing examples.", i),
			})
		}
	}
	return msgs
}

func abs(x float64) float64 {
	if x < 0 {
		return -x
	}
	return x
}
