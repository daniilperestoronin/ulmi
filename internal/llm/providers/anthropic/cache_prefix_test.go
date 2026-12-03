package anthropic_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/llm"
	"github.com/daniilperestoronin/ulmi/internal/tool"
)

// cacheReq wraps a history in a cache-enabled Anthropic request with a tool set.
func cacheReq(history []llm.Message) *llm.Request {
	return &llm.Request{
		Model: "anthropic/claude-sonnet-4-5",
		Cache: llm.CacheConfig{Enabled: true},
		Tools: []llm.ToolDefinition{
			{Name: "grep", Description: "search", Parameters: json.RawMessage(`{"type":"object"}`)},
			{Name: "read", Description: "read a file", Parameters: json.RawMessage(`{"type":"object"}`)},
		},
		Messages: history,
	}
}

// toolRounds appends n assistant tool_use / large tool_result pairs.
func toolRounds(base []llm.Message, n int) []llm.Message {
	out := append([]llm.Message(nil), base...)
	for i := range n {
		id := fmt.Sprintf("call-%d", i)
		out = append(out,
			llm.Message{Role: llm.RoleAssistant, ToolCalls: []llm.ToolCall{{ID: id, Name: "read", Arguments: `{}`}}},
			llm.Message{Role: llm.RoleTool, Content: strings.Repeat("x", 8192), ToolCallID: id},
		)
	}
	return out
}

// firstCacheControlIndex returns the smallest message index whose content
// carries a cache_control marker — the furthest-back rolling breakpoint.
func firstCacheControlIndex(t *testing.T, body map[string]any) int {
	t.Helper()
	msgs, _ := body["messages"].([]any)
	for i, m := range msgs {
		if messageHasCacheControl(m) {
			return i
		}
	}
	t.Fatalf("no cache_control breakpoint found in messages")
	return -1
}

func messageHasCacheControl(m any) bool {
	msg, ok := m.(map[string]any)
	if !ok {
		return false
	}
	blocks, ok := msg["content"].([]any)
	if !ok {
		return false
	}
	for _, b := range blocks {
		if cacheControlMap(b) != nil {
			return true
		}
	}
	return false
}

// mustMarshalStable serializes v with all cache_control breakpoint directives
// removed. Those markers legitimately roll forward each turn; the cached prompt
// content (tool schemas, system text, message bodies) must stay byte-stable.
func mustMarshalStable(t *testing.T, v any) string {
	t.Helper()
	raw, err := json.Marshal(stripCacheControl(v))
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return string(raw)
}

func stripCacheControl(v any) any {
	switch val := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(val))
		for k, child := range val {
			if k == "cache_control" {
				continue
			}
			out[k] = stripCacheControl(child)
		}
		return out
	case []any:
		out := make([]any, len(val))
		for i, child := range val {
			out[i] = stripCacheControl(child)
		}
		return out
	default:
		return v
	}
}

// TestProvider_CachePrefixStableAcrossTurns is the Phase 6 regression: after a
// turn with large tool results, two consecutive requests must serialize an
// identical cacheable prefix (tools + system + history up to the cache point).
// Before micro-compact was aligned to the lookback window it rewrote messages
// inside the cached prefix, invalidating cache reads every turn.
func TestProvider_CachePrefixStableAcrossTurns(t *testing.T) {
	base := []llm.Message{
		{Role: llm.RoleSystem, Content: "stable base system prompt"},
		{Role: llm.RoleUser, Content: "kick off the task"},
	}

	turnT := tool.MicroCompact(toolRounds(base, 30), tool.DefaultMicroCompactOptions())
	turnNext := tool.MicroCompact(toolRounds(base, 31), tool.DefaultMicroCompactOptions())

	body1, _ := captureAnthropicBody(t, cacheReq(turnT))
	body2, _ := captureAnthropicBody(t, cacheReq(turnNext))

	if got, want := mustMarshalStable(t, body1["tools"]), mustMarshalStable(t, body2["tools"]); got != want {
		t.Errorf("tools prefix drifted:\n turn T:   %s\n turn T+1: %s", got, want)
	}
	if got, want := mustMarshalStable(t, body1["system"]), mustMarshalStable(t, body2["system"]); got != want {
		t.Errorf("system prefix drifted:\n turn T:   %s\n turn T+1: %s", got, want)
	}

	bp := firstCacheControlIndex(t, body1)
	msgs1, _ := body1["messages"].([]any)
	msgs2, _ := body2["messages"].([]any)
	if bp >= len(msgs2) {
		t.Fatalf("cache breakpoint %d beyond turn T+1 messages (%d)", bp, len(msgs2))
	}
	for i := 0; i <= bp; i++ {
		if got, want := mustMarshalStable(t, msgs1[i]), mustMarshalStable(t, msgs2[i]); got != want {
			t.Fatalf("cacheable prefix message %d differs between turns:\n turn T:   %s\n turn T+1: %s", i, got, want)
		}
	}
}
