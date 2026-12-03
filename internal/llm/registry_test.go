package llm_test

import (
	"context"
	"errors"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/llm"
)

// mockProvider is a no-op Provider for registry tests.
type mockProvider struct {
	id string
}

func (m *mockProvider) ID() string { return m.id }
func (m *mockProvider) Send(_ context.Context, _ *llm.Request) (*llm.Response, error) {
	return &llm.Response{}, nil
}
func (m *mockProvider) Stream(_ context.Context, _ *llm.Request) (llm.StreamIterator, error) {
	return nil, nil
}
func (m *mockProvider) SupportsTools() bool { return false }

func TestRegistry_RegisterAndProviderFor(t *testing.T) {
	reg := llm.NewRegistry()
	p := &mockProvider{id: "ollama"}
	reg.Register(p)

	got, err := reg.ProviderFor("ollama/qwen3")
	if err != nil {
		t.Fatalf("ProviderFor: %v", err)
	}
	if got.ID() != "ollama" {
		t.Errorf("provider ID: want %q, got %q", "ollama", got.ID())
	}
}

func TestRegistry_ProviderFor_Missing(t *testing.T) {
	reg := llm.NewRegistry()
	_, err := reg.ProviderFor("nonexistent/model")
	if !errors.Is(err, llm.ErrUnknownProvider) {
		t.Fatalf("err = %v, want ErrUnknownProvider", err)
	}
}

func TestRegistry_ProviderFor_NoSlash(t *testing.T) {
	reg := llm.NewRegistry()
	p := &mockProvider{id: "ollama"}
	reg.Register(p)

	got, err := reg.ProviderFor("ollama")
	if err != nil {
		t.Fatalf("ProviderFor with bare ID: %v", err)
	}
	if got.ID() != "ollama" {
		t.Errorf("provider ID: want %q, got %q", "ollama", got.ID())
	}
}

func TestRegistry_NewRegistry_EmptyCatalog(t *testing.T) {
	reg := llm.NewRegistry()
	if n := len(reg.Models()); n != 0 {
		t.Fatalf("new registry catalog should be empty, got %d models", n)
	}
}

func TestLookupBuiltin_KnownModel(t *testing.T) {
	info, ok := llm.LookupBuiltin("anthropic/claude-sonnet-4-5")
	if !ok {
		t.Fatal("anthropic/claude-sonnet-4-5 should be in builtin metadata")
	}
	if info.ContextWindow != 200000 {
		t.Errorf("context_window: want 200000, got %d", info.ContextWindow)
	}
	if !info.SupportsTools {
		t.Error("claude-sonnet-4-5 should support tools")
	}
	if info.InputPrice == 0 {
		t.Error("claude-sonnet-4-5 should have non-zero input price")
	}
}

func TestRegistry_RegisterModel_FillsBuiltinMetadata(t *testing.T) {
	reg := llm.NewRegistry()
	reg.RegisterModel(llm.ModelInfo{
		ID:       "anthropic/claude-sonnet-4-5",
		Provider: "anthropic",
		Name:     "claude-sonnet-4-5",
	})

	info, ok := reg.ModelInfo("anthropic/claude-sonnet-4-5")
	if !ok {
		t.Fatal("model should be in catalog after RegisterModel")
	}
	if info.ContextWindow != 200000 {
		t.Errorf("context_window: want 200000 from builtin, got %d", info.ContextWindow)
	}
	if info.InputPrice == 0 {
		t.Error("input price should come from builtin metadata")
	}
}

func TestRegistry_RegisterModel_OllamaBuiltin(t *testing.T) {
	reg := llm.NewRegistry()
	reg.RegisterModel(llm.ModelInfo{
		ID:       "ollama/qwen3",
		Provider: "ollama",
		Name:     "qwen3",
	})

	info, ok := reg.ModelInfo("ollama/qwen3")
	if !ok {
		t.Fatal("ollama/qwen3 should be in catalog")
	}
	if info.Provider != "ollama" {
		t.Errorf("provider: want %q, got %q", "ollama", info.Provider)
	}
	if info.InputPrice != 0 || info.OutputPrice != 0 {
		t.Error("local model should have zero price")
	}
}

func TestRegistry_Register_DoesNotAddProviderModels(t *testing.T) {
	reg := llm.NewRegistry()
	reg.Register(&mockProvider{id: "ollama"})

	if _, ok := reg.ModelInfo("ollama/custom-model"); ok {
		t.Fatal("Register must not invent catalog entries; only config RegisterModel")
	}
	if n := len(reg.Models()); n != 0 {
		t.Fatalf("catalog should stay empty after Register, got %d", n)
	}
}

func TestRegistry_RegisterModel_MergesOverrides(t *testing.T) {
	reg := llm.NewRegistry()
	reg.RegisterModel(llm.ModelInfo{
		ID:            "ollama/qwen3-coder",
		Provider:      "ollama",
		Name:          "qwen3-coder",
		ContextWindow: 32768,
	})

	reg.RegisterModel(llm.ModelInfo{
		ID:             "ollama/qwen3-coder",
		ThinkingBudget: 4096,
		MaxOutput:      8192,
	})

	info, ok := reg.ModelInfo("ollama/qwen3-coder")
	if !ok {
		t.Fatal("model should exist")
	}
	if info.ContextWindow != 32768 {
		t.Errorf("context_window: want 32768, got %d", info.ContextWindow)
	}
	if info.ThinkingBudget != 4096 {
		t.Errorf("thinking_budget: want 4096, got %d", info.ThinkingBudget)
	}
	if info.MaxOutput != 8192 {
		t.Errorf("max_output: want 8192, got %d", info.MaxOutput)
	}
}

func TestBuiltinCatalog_ThinkingBudgetOffByDefault(t *testing.T) {
	reg := llm.NewRegistry()
	for _, info := range []llm.ModelInfo{
		{ID: "anthropic/claude-sonnet-4-5", Provider: "anthropic", Name: "claude-sonnet-4-5"},
		{ID: "openai/gpt-4.1", Provider: "openai", Name: "gpt-4.1"},
		{ID: "gemini/gemini-2.5-pro", Provider: "gemini", Name: "gemini-2.5-pro"},
		{ID: "ollama/qwen3-coder", Provider: "ollama", Name: "qwen3-coder"},
	} {
		reg.RegisterModel(info)
		got, ok := reg.ModelInfo(info.ID)
		if !ok {
			t.Fatalf("%s missing after RegisterModel", info.ID)
		}
		if got.ThinkingBudget != 0 {
			t.Errorf("%s ThinkingBudget = %d, want 0 unless models.*.thinking_budget is set",
				info.ID, got.ThinkingBudget)
		}
	}
}

func TestFullModelID(t *testing.T) {
	got := llm.FullModelID("ollama", "qwen3")
	if got != "ollama/qwen3" {
		t.Errorf("want %q, got %q", "ollama/qwen3", got)
	}
}
