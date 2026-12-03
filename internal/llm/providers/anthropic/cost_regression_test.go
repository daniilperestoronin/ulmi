package anthropic_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/llm"
	"github.com/daniilperestoronin/ulmi/internal/tokencounter"
)

// TestAnthropic_PerTurnCostDropsWithCache is the Phase 6 end-to-end guard: over
// a three-turn session with a stable cached prefix, the provider emits
// cache_control breakpoints, parses the returned cache-read tokens, and the
// resulting per-turn cost is lower than the same turn would cost with no cache.
func TestAnthropic_PerTurnCostDropsWithCache(t *testing.T) {
	const (
		stablePrefixTokens = 8000 // system + tools + settled history
		freshTurnTokens    = 300  // the new user/assistant exchange
		outputTokens       = 120
	)

	turn := 0
	sawCacheControl := make([]bool, 0, 3)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode body: %v", err)
		}
		raw, _ := json.Marshal(body)
		sawCacheControl = append(sawCacheControl, strings.Contains(string(raw), "cache_control"))

		// Turn 0 writes the stable prefix to the cache (billed as input); later
		// turns read it back (cache_read) and only pay for the fresh exchange.
		input, cacheRead := stablePrefixTokens+freshTurnTokens, 0
		if turn > 0 {
			input, cacheRead = freshTurnTokens, stablePrefixTokens
		}
		turn++

		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprintf(w, `{
			"id":"msg","type":"message","role":"assistant","model":"claude-sonnet-4-5",
			"content":[{"type":"text","text":"ok"}],
			"stop_reason":"end_turn",
			"usage":{"input_tokens":%d,"output_tokens":%d,"cache_read_input_tokens":%d,"cache_creation_input_tokens":0}
		}`, input, outputTokens, cacheRead)
	}))
	defer srv.Close()

	provider := newProvider(srv)
	info := llm.ModelInfo{InputPrice: 3, OutputPrice: 15, CacheReadPrice: 0.3}

	history := []llm.Message{
		{Role: llm.RoleSystem, Content: strings.Repeat("stable system prompt ", 500)},
		{Role: llm.RoleUser, Content: "start the task"},
	}

	for turnIdx := range 3 {
		req := &llm.Request{
			Model:    "anthropic/claude-sonnet-4-5",
			Cache:    llm.CacheConfig{Enabled: true},
			Messages: history,
			Tools:    []llm.ToolDefinition{{Name: "read", Description: "d", Parameters: json.RawMessage(`{"type":"object"}`)}},
		}
		resp, err := provider.Send(context.Background(), req)
		if err != nil {
			t.Fatalf("turn %d: Send: %v", turnIdx, err)
		}

		withCache := tokencounter.CalculateUsageCost(info, resp.Usage)
		// The no-cache counterfactual pays full input price for the tokens that
		// were served from cache.
		noCache := tokencounter.CalculateUsageCost(info, llm.Usage{
			InputTokens:  resp.Usage.InputTokens + resp.Usage.CacheReadTokens,
			OutputTokens: resp.Usage.OutputTokens,
		})

		if turnIdx == 0 {
			if resp.Usage.CacheReadTokens != 0 {
				t.Fatalf("turn 0 should have no cache reads, got %d", resp.Usage.CacheReadTokens)
			}
		} else {
			if resp.Usage.CacheReadTokens == 0 {
				t.Fatalf("turn %d expected cache reads", turnIdx)
			}
			if withCache >= noCache {
				t.Fatalf("turn %d cost did not drop with cache: with=%.6f no-cache=%.6f",
					turnIdx, withCache, noCache)
			}
		}

		history = append(history,
			llm.Message{Role: llm.RoleAssistant, Content: "done"},
			llm.Message{Role: llm.RoleUser, Content: fmt.Sprintf("next step %d", turnIdx)},
		)
	}

	for i, ok := range sawCacheControl {
		if !ok {
			t.Fatalf("turn %d request carried no cache_control breakpoint", i)
		}
	}
}
