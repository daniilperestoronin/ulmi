package cli

import (
	"os"
	"strings"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/config"
	"github.com/daniilperestoronin/ulmi/internal/llm"
)

func TestBuildRegistry_OpenAICompatProvider(t *testing.T) {
	cfg := &config.Config{
		Providers: map[string]config.ProviderConfig{
			"myproxy": {
				BaseURL: "http://127.0.0.1:9999/v1",
				APIKey:  "optional",
			},
		},
	}

	reg := buildRegistry(cfg)

	p, err := reg.ProviderFor("myproxy/custom-model")
	if err != nil {
		t.Fatalf("ProviderFor: %v", err)
	}
	if p.ID() != "myproxy" {
		t.Errorf("provider ID: want myproxy, got %q", p.ID())
	}
}

func TestBuildRegistry_NativeProviders(t *testing.T) {
	cfg := &config.Config{
		Providers: map[string]config.ProviderConfig{
			"openai":    {APIKey: "sk-test"},
			"anthropic": {APIKey: "sk-ant"},
			"gemini":    {APIKey: "gem-key"},
			"openrouter": {
				APIKey:  "or-key",
				BaseURL: "https://openrouter.ai/api/v1",
			},
		},
	}

	reg := buildRegistry(cfg)

	for _, id := range []string{"openai", "anthropic", "gemini", "openrouter", "ollama"} {
		p, err := reg.ProviderFor(id + "/test-model")
		if err != nil {
			t.Errorf("ProviderFor(%q): %v", id, err)
			continue
		}
		if p.ID() != id {
			t.Errorf("provider %q: got ID %q", id, p.ID())
		}
	}
}

func TestBuildRegistry_SkipsCompatWithoutBaseURL(t *testing.T) {
	cfg := &config.Config{
		Providers: map[string]config.ProviderConfig{
			"broken": {APIKey: "key"},
		},
	}

	reg := buildRegistry(cfg)

	_, err := reg.ProviderFor("broken/model")
	if err == nil {
		t.Fatal("expected error for unregistered compat provider")
	}
}

func TestBuildRegistry_CatalogFromConfigOnly(t *testing.T) {
	cfg := &config.Config{
		Model: "ollama/qwen3-coder",
		Models: map[string]config.ModelConfig{
			"ollama/qwen3-coder": {ContextWindow: 40000},
			"myproxy/custom":     {},
		},
		ModelGroups: map[string]config.ModelGroupConfig{
			"fast": {
				Description: "quick",
				Models:      []string{"openai/gpt-4.1-mini"},
			},
		},
		Providers: map[string]config.ProviderConfig{
			"openai":  {APIKey: "sk"},
			"myproxy": {BaseURL: "http://127.0.0.1:9/v1"},
		},
	}

	reg := buildRegistry(cfg)
	models := reg.Models()
	if len(models) != 3 {
		t.Fatalf("catalog len: want 3 (config only), got %d: %v", len(models), modelIDs(models))
	}

	want := map[string]bool{
		"ollama/qwen3-coder":  true,
		"myproxy/custom":      true,
		"openai/gpt-4.1-mini": true,
	}
	for _, m := range models {
		if !want[m.ID] {
			t.Errorf("unexpected catalog model %q", m.ID)
		}
	}

	info, ok := reg.ModelInfo("openai/gpt-4.1-mini")
	if !ok {
		t.Fatal("gpt-4.1-mini should be registered from model_groups")
	}
	if info.InputPrice == 0 {
		t.Error("gpt-4.1-mini should inherit builtin pricing metadata")
	}
}

func TestBuildRegistry_DefaultModelAlone(t *testing.T) {
	cfg := &config.Config{Model: "ollama/qwen3-coder"}
	reg := buildRegistry(cfg)
	models := reg.Models()
	if len(models) != 1 {
		t.Fatalf("want 1 model from cfg.Model alone, got %d", len(models))
	}
	if models[0].ID != "ollama/qwen3-coder" {
		t.Errorf("want ollama/qwen3-coder, got %q", models[0].ID)
	}
}

func TestBuildRegistry_PriceOverridesFromConfig(t *testing.T) {
	cfg := &config.Config{
		Model: "anthropic/claude-sonnet-4-5",
		Models: map[string]config.ModelConfig{
			"anthropic/claude-sonnet-4-5": {
				InputPrice:      9.0,
				OutputPrice:     45.0,
				CacheReadPrice:  0.9,
				CacheWritePrice: 11.25,
			},
		},
		Providers: map[string]config.ProviderConfig{
			"anthropic": {APIKey: "sk"},
		},
	}
	reg := buildRegistry(cfg)
	info, ok := reg.ModelInfo("anthropic/claude-sonnet-4-5")
	if !ok {
		t.Fatal("model missing")
	}
	if info.InputPrice != 9.0 || info.OutputPrice != 45.0 {
		t.Errorf("input/output prices: %+v", info)
	}
	if info.CacheReadPrice != 0.9 || info.CacheWritePrice != 11.25 {
		t.Errorf("cache prices: %+v", info)
	}
}

func modelIDs(models []llm.ModelInfo) []string {
	ids := make([]string, len(models))
	for i, m := range models {
		ids[i] = m.ID
	}
	return ids
}

func TestBuildRegistry_LoggingWrapsRetry(t *testing.T) {
	t.Parallel()
	src, err := os.ReadFile("registry.go")
	if err != nil {
		t.Fatalf("read registry.go: %v", err)
	}
	const order = "llm.WithLogging(llm.NewRetryProvider(p)"
	if !strings.Contains(string(src), order) {
		t.Fatalf("buildRegistry must wrap logging outside retry so one llm_round covers all attempts; missing %s", order)
	}
	if strings.Contains(string(src), "llm.NewRetryProvider(llm.WithLogging") {
		t.Fatal("retry must not wrap logging: that would emit llm_round per attempt")
	}
}
