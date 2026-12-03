package agent

import (
	"strings"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/llm"
	"github.com/daniilperestoronin/ulmi/internal/logger"
	"github.com/daniilperestoronin/ulmi/internal/logger/logtest"
)

// engineWithOverfullHistory builds an engine whose history exceeds the
// auto-compact threshold but cannot be shrunk below keepLast, so every
// maybeCompactHistory attempt removes nothing.
func engineWithOverfullHistory() *Engine {
	e := NewEngine(nil, "openai/gpt-4.1")
	e.contextWindow = 100
	big := strings.Repeat("token ", 200)
	e.history = []llm.Message{{Role: llm.RoleSystem, Content: big}}
	// Fewer than keepLast(6)+system messages so CompactHistory removes nothing.
	for range 3 {
		e.history = append(e.history,
			llm.Message{Role: llm.RoleUser, Content: big},
			llm.Message{Role: llm.RoleAssistant, Content: big},
		)
	}
	return e
}

func TestEngine_MaybeCompactHistory_CircuitBreaker(t *testing.T) {
	e := engineWithOverfullHistory()
	before := len(e.history)

	for i := range MaxCompactFailures {
		e.maybeCompactHistory(t.Context())
		if e.compactFailures != i+1 {
			t.Fatalf("compactFailures = %d, want %d", e.compactFailures, i+1)
		}
	}
	if len(e.history) != before {
		t.Fatalf("history changed despite unremovable content: %d -> %d", before, len(e.history))
	}

	// The breaker has tripped: further attempts are no-ops and do not keep
	// incrementing the counter.
	e.maybeCompactHistory(t.Context())
	if e.compactFailures != MaxCompactFailures {
		t.Fatalf("compactFailures kept climbing after breaker tripped: %d", e.compactFailures)
	}
}

func TestEngine_MaybeCompactHistory_ResetsOnSuccess(t *testing.T) {
	e := NewEngine(nil, "openai/gpt-4.1")
	e.contextWindow = 100
	e.compactFailures = 2
	big := strings.Repeat("token ", 200)
	e.history = []llm.Message{{Role: llm.RoleSystem, Content: "sys"}}
	for range 12 {
		e.history = append(e.history,
			llm.Message{Role: llm.RoleUser, Content: big},
			llm.Message{Role: llm.RoleAssistant, Content: big},
		)
	}

	e.maybeCompactHistory(t.Context())
	if e.compactFailures != 0 {
		t.Fatalf("a successful compaction must reset compactFailures, got %d", e.compactFailures)
	}
}

func TestEngine_MaybeCompactHistory_LogsCompact(t *testing.T) {
	buf := logtest.Capture(t)
	e := NewEngine(nil, "openai/gpt-4.1")
	e.contextWindow = 100
	big := strings.Repeat("token ", 200)
	e.history = []llm.Message{{Role: llm.RoleSystem, Content: "sys"}}
	for range 12 {
		e.history = append(e.history,
			llm.Message{Role: llm.RoleUser, Content: big},
			llm.Message{Role: llm.RoleAssistant, Content: big},
		)
	}
	e.maybeCompactHistory(t.Context())
	rec := logtest.Find(t, logtest.Records(t, buf), logger.EventCompact)
	removed, _ := rec["removed"].(float64)
	if removed < 1 {
		t.Errorf("removed = %v, want > 0", rec["removed"])
	}
	if rec["breaker_tripped"] != false {
		t.Errorf("breaker_tripped = %v, want false", rec["breaker_tripped"])
	}
	before, _ := rec["tokens_before"].(float64)
	after, _ := rec["tokens_after"].(float64)
	if before <= 0 || after <= 0 || after >= before {
		t.Errorf("tokens_before/after = %v / %v", rec["tokens_before"], rec["tokens_after"])
	}
}

func TestEngine_MaybeCompactHistory_LogsBreakerTripped(t *testing.T) {
	e := engineWithOverfullHistory()
	for range MaxCompactFailures {
		e.maybeCompactHistory(t.Context())
	}
	buf := logtest.Capture(t)
	e.maybeCompactHistory(t.Context())
	rec := logtest.Find(t, logtest.Records(t, buf), logger.EventCompact)
	if rec["breaker_tripped"] != true {
		t.Errorf("breaker_tripped = %v, want true", rec["breaker_tripped"])
	}
	if rec["removed"] != float64(0) {
		t.Errorf("removed = %v, want 0", rec["removed"])
	}
}
