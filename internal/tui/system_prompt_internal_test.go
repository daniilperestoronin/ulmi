package tui

import (
	"strings"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/agent"
	"github.com/daniilperestoronin/ulmi/internal/llm"
	"github.com/daniilperestoronin/ulmi/internal/permission"
	"github.com/daniilperestoronin/ulmi/internal/skill"
)

func TestApp_applySystemPrompt_StableBaseAndDynamicTrailer(t *testing.T) {
	app := New(usageMockProvider{}, "ollama/qwen3", nil,
		WithDir("/tmp/ws"),
		WithSkillCatalog(skill.NewCatalog([]skill.Skill{
			{Name: "demo", Description: "d", Content: "body"},
		}, nil)),
	)
	app.sess.Goal = "ship the feature"
	app.perm.Mode = permission.ModePlan

	app = applySystemPrompt(app)
	if len(app.sess.History) < 2 {
		t.Fatalf("want base + dynamic system messages, got %d", len(app.sess.History))
	}
	base := app.sess.History[0]
	dyn := app.sess.History[1]
	if base.Role != llm.RoleSystem || dyn.Role != llm.RoleSystem {
		t.Fatalf("roles: %s %s", base.Role, dyn.Role)
	}
	if !strings.Contains(base.Content, "Working directory: /tmp/ws") {
		t.Fatalf("stable base missing cwd:\n%s", base.Content)
	}
	if strings.Contains(base.Content, "session goal") || strings.Contains(base.Content, "Available Skills") {
		t.Fatalf("stable base must not include goal/skills:\n%s", base.Content)
	}
	if !strings.Contains(dyn.Content, "ship the feature") || !strings.Contains(dyn.Content, "Available Skills") {
		t.Fatalf("dynamic block missing goal/skills:\n%s", dyn.Content)
	}

	app2 := applySystemPrompt(app)
	if app2.sess.History[0].Content != base.Content {
		t.Fatal("base system prompt changed across rebuilds")
	}
}

func TestSyncSystemPrompt_RebuildsLeadingSystem(t *testing.T) {
	app := New(usageMockProvider{}, "ollama/qwen3", nil, WithDir("/tmp/ws"))
	app.sess.Goal = "ship the feature"
	got := SyncSystemPrompt(app)
	if len(got.sess.History) < 2 {
		t.Fatalf("want base + dynamic system messages, got %d", len(got.sess.History))
	}
	if got.sess.History[0].Role != llm.RoleSystem {
		t.Fatalf("role = %s", got.sess.History[0].Role)
	}
	if !strings.Contains(got.sess.History[1].Content, "ship the feature") {
		t.Fatalf("dynamic block missing goal:\n%s", got.sess.History[1].Content)
	}
}

func autoCompactApp(t *testing.T) App {
	t.Helper()
	app := New(usageMockProvider{}, "ollama/qwen3", nil,
		WithModelInfo(llm.ModelInfo{ContextWindow: 1000}),
		WithAutoCompact(10_000),
	)
	app.sess.History = []llm.Message{{Role: llm.RoleSystem, Content: "sys"}}
	for range 20 {
		app.sess.History = append(app.sess.History,
			llm.Message{Role: llm.RoleUser, Content: strings.Repeat("user text ", 20)},
			llm.Message{Role: llm.RoleAssistant, Content: strings.Repeat("asst text ", 20)},
		)
	}
	app = refreshContextUsed(app)
	return app
}

func TestApp_MaybeAutoCompact_SummarisesAsynchronously(t *testing.T) {
	app := autoCompactApp(t)
	before := len(app.sess.History)

	app, cmd := maybeAutoCompact(app)
	if cmd == nil {
		t.Fatal("expected auto-compact to trigger a summarisation command")
	}
	if !app.turn.Stream.Compacting {
		t.Fatal("compacting guard should be set while summarisation is in flight")
	}

	msg, ok := cmd().(compactDoneMsg)
	if !ok {
		t.Fatalf("expected compactDoneMsg, got %T", cmd())
	}
	if msg.Err != nil {
		t.Fatalf("compact: %v", msg.Err)
	}
	if len(msg.History) >= before {
		t.Fatalf("auto-compact did not shrink history: %d -> %d", before, len(msg.History))
	}
	if msg.History[0].Role != llm.RoleSystem {
		t.Fatalf("system prompt must survive compaction, got %s", msg.History[0].Role)
	}
}

func TestApp_MaybeAutoCompact_GuardsAndThreshold(t *testing.T) {
	app := autoCompactApp(t)
	app.turn.Stream.Compacting = true
	if _, cmd := maybeAutoCompact(app); cmd != nil {
		t.Fatal("must not launch a second compaction while one is in flight")
	}

	below := autoCompactApp(t)
	below.status.ContextUsed = 0
	if _, cmd := maybeAutoCompact(below); cmd != nil {
		t.Fatal("must not compact below the threshold")
	}

	broken := autoCompactApp(t)
	broken.turn.Stream.CompactFailures = agent.MaxCompactFailures
	if _, cmd := maybeAutoCompact(broken); cmd != nil {
		t.Fatal("must not compact after the failure circuit trips")
	}
}
