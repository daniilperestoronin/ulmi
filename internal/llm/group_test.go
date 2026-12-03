package llm_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/llm"
	"github.com/daniilperestoronin/ulmi/internal/llm/providers/ollama"
	"github.com/daniilperestoronin/ulmi/internal/llm/providers/openai"
)

// ── Registry group helpers ────────────────────────────────────────────────────

func TestRegistry_RegisterGroup(t *testing.T) {
	reg := llm.NewRegistry()
	reg.RegisterGroup(llm.Group{
		Name:        "coding",
		Description: "Best coding models",
		Models:      []string{"anthropic/claude-sonnet-4-5", "ollama/qwen3"},
	})

	g, ok := reg.GroupFor("coding")
	if !ok {
		t.Fatal("group 'coding' not found")
	}
	if g.Description != "Best coding models" {
		t.Errorf("description = %q, want %q", g.Description, "Best coding models")
	}
	if len(g.Models) != 2 {
		t.Errorf("len(models) = %d, want 2", len(g.Models))
	}
}

func TestRegistry_IsGroup(t *testing.T) {
	reg := llm.NewRegistry()
	reg.RegisterGroup(llm.Group{Name: "fast", Models: []string{"ollama/qwen3"}})

	if !reg.IsGroup("fast") {
		t.Error("IsGroup('fast') = false, want true")
	}
	if reg.IsGroup("ollama/qwen3") {
		t.Error("IsGroup('ollama/qwen3') = true, want false (it's a model, not a group)")
	}
}

func TestRegistry_Groups_AlphabeticalOrder(t *testing.T) {
	reg := llm.NewRegistry()
	for _, name := range []string{"zzz", "aaa", "mmm"} {
		reg.RegisterGroup(llm.Group{Name: name, Models: []string{"ollama/qwen3"}})
	}
	groups := reg.Groups()
	if len(groups) != 3 {
		t.Fatalf("len(groups) = %d, want 3", len(groups))
	}
	if groups[0].Name != "aaa" || groups[1].Name != "mmm" || groups[2].Name != "zzz" {
		t.Errorf("groups not alphabetically sorted: %v", groups)
	}
}

func TestRegistry_ResolveModel_Group(t *testing.T) {
	reg := llm.NewRegistry()
	reg.RegisterGroup(llm.Group{
		Name:   "coding",
		Models: []string{"anthropic/claude-sonnet-4-5", "ollama/qwen3"},
	})

	model, ok := reg.ResolveModel("coding")
	if !ok {
		t.Fatal("ResolveModel('coding') returned false")
	}
	if model != "anthropic/claude-sonnet-4-5" {
		t.Errorf("want first model in group, got %q", model)
	}
}

func TestRegistry_ResolveModel_DirectID(t *testing.T) {
	reg := llm.NewRegistry()
	model, ok := reg.ResolveModel("ollama/qwen3")
	if !ok {
		t.Fatal("ResolveModel returned false for direct model ID")
	}
	if model != "ollama/qwen3" {
		t.Errorf("want %q, got %q", "ollama/qwen3", model)
	}
}

func TestRegistry_ResolveModel_EmptyGroup(t *testing.T) {
	reg := llm.NewRegistry()
	reg.RegisterGroup(llm.Group{Name: "empty", Models: nil})

	_, ok := reg.ResolveModel("empty")
	if ok {
		t.Error("ResolveModel on empty group should return false")
	}
}

func TestRegistry_GroupFor_Missing(t *testing.T) {
	reg := llm.NewRegistry()
	_, ok := reg.GroupFor("nonexistent")
	if ok {
		t.Error("GroupFor on unregistered group should return false")
	}
}

// ── TrySend fallback ──────────────────────────────────────────────────────────

// startErrServer returns a test server that always responds with an HTTP 500.
func startErrServer(t *testing.T) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "internal server error", http.StatusInternalServerError)
	}))
}

func TestTrySend_FirstModelSucceeds(t *testing.T) {
	goodSrv := startOllamaServer(t, "success")
	defer goodSrv.Close()

	reg := llm.NewRegistry()
	reg.Register(ollama.New(goodSrv.URL))

	group := llm.Group{
		Name:   "test",
		Models: []string{"ollama/qwen3"},
	}
	req := &llm.Request{
		Model:    "ollama/qwen3",
		Messages: []llm.Message{{Role: llm.RoleUser, Content: "hi"}},
	}
	result, err := llm.TrySend(context.Background(), reg, group, req)
	if err != nil {
		t.Fatalf("TrySend: %v", err)
	}
	if result.Response.Content != "success" {
		t.Errorf("content = %q, want %q", result.Response.Content, "success")
	}
	if result.Model != "ollama/qwen3" {
		t.Errorf("model = %q, want %q", result.Model, "ollama/qwen3")
	}
}

func TestTrySend_FallsBackOnError(t *testing.T) {
	badSrv := startErrServer(t)
	defer badSrv.Close()

	goodSrv := startOpenAIServer(t, "fallback-success")
	defer goodSrv.Close()

	reg := llm.NewRegistry()
	reg.Register(ollama.New(badSrv.URL))
	reg.Register(openai.New(goodSrv.URL, "test-key"))

	group := llm.Group{
		Name:   "fallback-test",
		Models: []string{"ollama/qwen3", "openai/gpt-4.1-mini"},
	}
	req := &llm.Request{
		Model:    "ollama/qwen3",
		Messages: []llm.Message{{Role: llm.RoleUser, Content: "hi"}},
	}
	result, err := llm.TrySend(context.Background(), reg, group, req)
	if err != nil {
		t.Fatalf("TrySend: %v", err)
	}
	if result.Response.Content != "fallback-success" {
		t.Errorf("content = %q, want %q", result.Response.Content, "fallback-success")
	}
	if result.Model != "openai/gpt-4.1-mini" {
		t.Errorf("model = %q, want %q", result.Model, "openai/gpt-4.1-mini")
	}
}

func TestTrySend_AllFail(t *testing.T) {
	bad1 := startErrServer(t)
	defer bad1.Close()
	bad2 := startErrServer(t)
	defer bad2.Close()

	reg := llm.NewRegistry()
	reg.Register(ollama.New(bad1.URL))
	reg.Register(openai.New(bad2.URL, "key", openai.WithProviderID("openrouter")))

	group := llm.Group{
		Name:   "all-bad",
		Models: []string{"ollama/qwen3", "openrouter/bad-model"},
	}
	req := &llm.Request{
		Model:    "ollama/qwen3",
		Messages: []llm.Message{{Role: llm.RoleUser, Content: "hi"}},
	}
	_, err := llm.TrySend(context.Background(), reg, group, req)
	if err == nil {
		t.Error("expected error when all models fail")
	}
}

func TestTrySend_EmptyGroup(t *testing.T) {
	reg := llm.NewRegistry()
	group := llm.Group{Name: "empty", Models: nil}
	req := &llm.Request{Messages: []llm.Message{{Role: llm.RoleUser, Content: "hi"}}}
	_, err := llm.TrySend(context.Background(), reg, group, req)
	if !errors.Is(err, fmt.Errorf("group %q has no models configured", "empty")) {
		// Just check that we got some error
		if err == nil {
			t.Error("expected error for empty group")
		}
	}
}

func TestTrySend_UnregisteredProvider(t *testing.T) {
	reg := llm.NewRegistry()
	// Group references a provider that has no entry in the registry.
	group := llm.Group{
		Name:   "missing-provider",
		Models: []string{"gemini/gemini-2.5-pro"},
	}
	req := &llm.Request{Messages: []llm.Message{{Role: llm.RoleUser, Content: "hi"}}}
	_, err := llm.TrySend(context.Background(), reg, group, req)
	if err == nil {
		t.Error("expected error for unregistered provider in group")
	}
}

// ── Group replace / overwrite ─────────────────────────────────────────────────

func TestRegistry_RegisterGroup_Overwrite(t *testing.T) {
	reg := llm.NewRegistry()
	reg.RegisterGroup(llm.Group{Name: "g", Models: []string{"ollama/qwen3"}})
	reg.RegisterGroup(llm.Group{Name: "g", Models: []string{"openai/gpt-4.1", "ollama/qwen3"}})

	g, _ := reg.GroupFor("g")
	if len(g.Models) != 2 {
		t.Errorf("expected overwritten group to have 2 models, got %d", len(g.Models))
	}
	if g.Models[0] != "openai/gpt-4.1" {
		t.Errorf("expected first model = %q, got %q", "openai/gpt-4.1", g.Models[0])
	}
}
