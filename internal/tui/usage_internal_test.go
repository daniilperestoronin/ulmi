package tui

import (
	"context"
	"strings"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/theme"

	"github.com/daniilperestoronin/ulmi/internal/llm"
	"github.com/daniilperestoronin/ulmi/internal/session"
	"github.com/daniilperestoronin/ulmi/internal/tui/proj"
	tuichat "github.com/daniilperestoronin/ulmi/internal/tui/ui/chat"
	tuiops "github.com/daniilperestoronin/ulmi/internal/tui/ui/ops"
)

type usageMockProvider struct{}

func (usageMockProvider) ID() string          { return "mock" }
func (usageMockProvider) SupportsTools() bool { return false }
func (usageMockProvider) Send(_ context.Context, _ *llm.Request) (*llm.Response, error) {
	return &llm.Response{}, nil
}
func (usageMockProvider) Stream(_ context.Context, _ *llm.Request) (llm.StreamIterator, error) {
	return nil, nil
}

func newUsageApp(t *testing.T) App {
	t.Helper()
	app := New(usageMockProvider{}, "openai/gpt-4.1", nil, WithModelInfo(llm.ModelInfo{
		ID: "openai/gpt-4.1", InputPrice: 2.0, OutputPrice: 8.0, CacheReadPrice: 0.5,
		ContextWindow: 100_000,
	}))
	app.chat.SetSize(80, 20)
	app.chat.AddMessage("assistant", "hello from assistant")
	app.deps.model = "openai/gpt-4.1"
	return app
}

func TestApp_RecordStreamUsage_AccumulatesSessionAndTurn(t *testing.T) {
	app := newUsageApp(t)
	app = recordStreamUsage(app, llm.Usage{
		InputTokens: 1000, OutputTokens: 200, CacheReadTokens: 500,
	})
	if app.sess.Stats.InputTokens != 1000 || app.sess.Stats.OutputTokens != 200 || app.sess.Stats.CacheReadTokens != 500 {
		t.Fatalf("session counters: in=%d out=%d cache=%d",
			app.sess.Stats.InputTokens, app.sess.Stats.OutputTokens, app.sess.Stats.CacheReadTokens)
	}
	if app.sess.Stats.TurnAcc.APICalls != 1 {
		t.Fatalf("APICalls = %d, want 1", app.sess.Stats.TurnAcc.APICalls)
	}
	if app.status.ContextUsed != 1500 {
		t.Errorf("ContextUsed = %d, want 1500", app.status.ContextUsed)
	}
	if app.status.Tokens != 1700 {
		t.Errorf("Tokens = %d, want 1700", app.status.Tokens)
	}
	if app.status.Cost <= 0 {
		t.Error("expected positive session cost")
	}

	app = recordStreamUsage(app, llm.Usage{InputTokens: 100, OutputTokens: 50})
	if app.sess.Stats.TurnAcc.APICalls != 2 {
		t.Fatalf("APICalls after second call = %d, want 2", app.sess.Stats.TurnAcc.APICalls)
	}
	if app.sess.Stats.TurnAcc.Usage.InputTokens != 1100 || app.sess.Stats.TurnAcc.Usage.OutputTokens != 250 {
		t.Errorf("turn usage not accumulated: %+v", app.sess.Stats.TurnAcc.Usage)
	}
}

func TestApp_RecordStreamUsage_HeuristicFallback(t *testing.T) {
	app := newUsageApp(t)
	app.sess.History = []llm.Message{{Role: llm.RoleUser, Content: "please help with a longer prompt"}}
	app = recordStreamUsage(app, llm.Usage{})
	if app.sess.Stats.InputTokens == 0 && app.sess.Stats.OutputTokens == 0 {
		t.Fatal("expected heuristic fallback to produce non-zero tokens")
	}
	if app.sess.Stats.TurnAcc.APICalls != 1 {
		t.Fatalf("APICalls = %d, want 1", app.sess.Stats.TurnAcc.APICalls)
	}
}

func TestApp_FinishTurnUsage_AttachesFooterAndResets(t *testing.T) {
	app := newUsageApp(t)
	app = recordStreamUsage(app, llm.Usage{InputTokens: 1000, OutputTokens: 100})
	app = recordStreamUsage(app, llm.Usage{InputTokens: 2000, OutputTokens: 200})
	app = finishTurnUsage(app)

	if app.sess.Stats.TurnAcc.APICalls != 0 || !app.sess.Stats.TurnAcc.Usage.IsZero() {
		t.Fatalf("TurnAcc should reset, got %+v", app.sess.Stats.TurnAcc)
	}
	if len(app.sess.Stats.Turns) != 1 {
		t.Fatalf("sessionTurns len = %d, want 1", len(app.sess.Stats.Turns))
	}
	tr := app.sess.Stats.Turns[0]
	if tr.APICalls != 2 || tr.InputTokens != 3000 || tr.OutputTokens != 300 {
		t.Errorf("turn record: %+v", tr)
	}
	if app.sess.Stats.LastTurn.APICalls != 2 {
		t.Errorf("LastTurn.APICalls = %d, want 2", app.sess.Stats.LastTurn.APICalls)
	}

	plain := tuichat.NewChatModel()
	plain.SetSize(80, 20)
	plain.AddMessage("assistant", "hello from assistant")
	// Re-read footer from app chat via ExitTranscript / View.
	v := app.chat.View(app.Theme())
	if !strings.Contains(v, "tokens:") || !strings.Contains(v, "↑") || !strings.Contains(v, "↓") {
		t.Errorf("expected usage footer in chat view, got: %q", v)
	}
}

func TestApp_FinishTurnUsage_IncludesCacheHitRate(t *testing.T) {
	app := newUsageApp(t)
	app = recordStreamUsage(app, llm.Usage{InputTokens: 100, OutputTokens: 10, CacheReadTokens: 900})
	app = finishTurnUsage(app)
	v := app.chat.View(app.Theme())
	if !strings.Contains(v, "cache") || !strings.Contains(v, "90%") {
		t.Errorf("expected cache hit-rate in turn footer, got: %q", v)
	}
}

func TestApp_FinishTurnUsage_NoOpWhenEmpty(t *testing.T) {
	app := newUsageApp(t)
	app = finishTurnUsage(app)
	if len(app.sess.Stats.Turns) != 0 {
		t.Fatalf("expected no turns, got %d", len(app.sess.Stats.Turns))
	}
}

func TestApplyTurnUsageToChat_AttachesInOrder(t *testing.T) {
	m := tuichat.NewChatModel()
	m.SetSize(80, 20)
	m.AddMessage("user", "q1")
	m.AddMessage("assistant", "a1")
	m.AddMessage("user", "q2")
	m.AddMessage("assistant", "a2")

	proj.ApplyTurnUsage(&m, []session.TurnRecord{
		{InputTokens: 100, OutputTokens: 10, Cost: 0.001},
		{InputTokens: 200, OutputTokens: 20, Cost: 0.002},
	})

	v := m.View(theme.CatppuccinMocha)
	// Both footers should appear (compact token counts).
	if strings.Count(v, "↑") < 2 {
		t.Errorf("expected two usage footers, view=%q", v)
	}
}

func TestApp_RollupSubagentUsage_IntoSessionAndActiveTurn(t *testing.T) {
	app := newUsageApp(t)
	app.turn.Stream.Streaming = true
	app = rollupSubagentUsage(app, tuiops.TaskItem{InputTokens: 500, OutputTokens: 50})

	if app.sess.Stats.InputTokens != 500 || app.sess.Stats.OutputTokens != 50 {
		t.Fatalf("session: in=%d out=%d", app.sess.Stats.InputTokens, app.sess.Stats.OutputTokens)
	}
	if app.sess.Stats.TurnAcc.Usage.InputTokens != 500 {
		t.Errorf("TurnAcc missing rollup: %+v", app.sess.Stats.TurnAcc.Usage)
	}
	if app.status.Cost <= 0 {
		t.Error("expected cost increase from rollup")
	}
}

func TestApp_RollupSubagentUsage_SkipsZeroAndIdleTurn(t *testing.T) {
	app := newUsageApp(t)
	app = rollupSubagentUsage(app, tuiops.TaskItem{})
	if app.sess.Stats.InputTokens != 0 {
		t.Fatal("zero job should not change session")
	}
	app = rollupSubagentUsage(app, tuiops.TaskItem{InputTokens: 10, OutputTokens: 1})
	if !app.sess.Stats.TurnAcc.Usage.IsZero() {
		t.Error("idle (not streaming) rollup must not touch TurnAcc")
	}
	if app.sess.Stats.InputTokens != 10 {
		t.Errorf("session input = %d, want 10", app.sess.Stats.InputTokens)
	}
}

func TestApp_ApplySessionUsageTotals_RestoresLastTurn(t *testing.T) {
	app := newUsageApp(t)
	app.sess.Stats.InputTokens = 100
	app.sess.Stats.OutputTokens = 20
	app.sess.Stats.CacheReadTokens = 50
	app.sess.Stats.Turns = []session.TurnRecord{{
		Model: "openai/gpt-4.1", InputTokens: 80, OutputTokens: 10, CacheReadTokens: 40, Cost: 0.01, APICalls: 1,
	}}
	app = applySessionUsageTotals(app)
	if app.status.Tokens != 170 {
		t.Errorf("Tokens = %d, want 170", app.status.Tokens)
	}
	if app.sess.Stats.LastTurn.Usage.InputTokens != 80 || app.status.ContextUsed != 120 {
		t.Errorf("LastTurn/context: last=%+v ctx=%d", app.sess.Stats.LastTurn.Usage, app.status.ContextUsed)
	}
}

func TestApp_ContextUsed_TracksHistoryNotLastPrompt(t *testing.T) {
	app := newUsageApp(t)
	app.sess.History = []llm.Message{
		{Role: llm.RoleSystem, Content: "sys"},
		{Role: llm.RoleUser, Content: "hello"},
	}
	app = recordStreamUsage(app, llm.Usage{InputTokens: 4100, OutputTokens: 50})

	app.sess.History = append(app.sess.History, llm.Message{
		Role:    llm.RoleAssistant,
		Content: strings.Repeat("token-heavy reply ", 2000),
	})
	app = recordStreamUsage(app, llm.Usage{InputTokens: 4100, OutputTokens: 20})
	if app.status.ContextUsed <= 4100 {
		t.Fatalf("ContextUsed stuck at last prompt_eval_count: %d", app.status.ContextUsed)
	}
}

func TestApp_BuildStreamRequest_ThinkingBudgetOffByDefault(t *testing.T) {
	app := newUsageApp(t)
	req := buildStreamRequest(app)
	if req.ThinkingBudget != 0 {
		t.Errorf("ThinkingBudget = %d, want 0 unless models.*.thinking_budget is set", req.ThinkingBudget)
	}
}

func TestApp_BuildStreamRequest_ForwardsThinkingBudget(t *testing.T) {
	app := applyOpt(newUsageApp(t), WithModelInfo(llm.ModelInfo{
		ID: "openai/gpt-4.1", ContextWindow: 100_000, ThinkingBudget: 4096,
	}))
	req := buildStreamRequest(app)
	if req.ThinkingBudget != 4096 {
		t.Errorf("ThinkingBudget = %d, want 4096", req.ThinkingBudget)
	}
}

func TestApp_BuildStreamRequest_SetsContextWindow(t *testing.T) {
	app := newUsageApp(t)
	req := buildStreamRequest(app)
	if req.ContextWindow != 100_000 {
		t.Fatalf("ContextWindow = %d, want 100000", req.ContextWindow)
	}
}

func TestApp_BuildStreamRequest_ForwardsCache(t *testing.T) {
	app := applyOpt(newUsageApp(t), WithCache(llm.CacheConfig{Enabled: true, TTL: llm.CacheTTL1h}))
	req := buildStreamRequest(app)
	if !req.Cache.Enabled || req.Cache.TTL != llm.CacheTTL1h {
		t.Fatalf("cache: %+v", req.Cache)
	}
}

func TestTurnUsageLines_SkipsEmpty(t *testing.T) {
	lines := turnUsageLines([]session.TurnRecord{
		{},
		{InputTokens: 10, OutputTokens: 5, Cost: 0.001},
	})
	if len(lines) != 1 {
		t.Fatalf("lines = %d, want 1", len(lines))
	}
}
