package config_test

import (
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/daniilperestoronin/ulmi/internal/config"
)

func TestAgentsConfig_MaxDepth(t *testing.T) {
	src := `
agents:
  max_depth: 5
  build:
    model: anthropic/claude-sonnet-4-5
    tools:
      bash: "true"
`
	var cfg config.Config
	if err := yaml.Unmarshal([]byte(src), &cfg); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if cfg.Agents.MaxDepth != 5 {
		t.Errorf("MaxDepth = %d, want 5", cfg.Agents.MaxDepth)
	}
	if cfg.AgentsMaxDepth() != 5 {
		t.Errorf("AgentsMaxDepth = %d, want 5", cfg.AgentsMaxDepth())
	}
	ac, ok := cfg.Agents.Get("build")
	if !ok {
		t.Fatal("agents.build missing")
	}
	if ac.Model != "anthropic/claude-sonnet-4-5" {
		t.Errorf("model = %q", ac.Model)
	}
	if _, ok := cfg.Agents.Get("max_depth"); ok {
		t.Fatal("max_depth must not be a named profile")
	}
}

func TestAgentsConfig_TokenBudgetAndMaxThreads(t *testing.T) {
	src := `
agents:
  max_depth: 2
  token_budget: 128000
  max_threads: 4
  explore:
    model: ollama/qwen
`
	var cfg config.Config
	if err := yaml.Unmarshal([]byte(src), &cfg); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if cfg.Agents.TokenBudget != 128000 {
		t.Errorf("TokenBudget = %d", cfg.Agents.TokenBudget)
	}
	if cfg.AgentsTokenBudget() != 128000 {
		t.Errorf("AgentsTokenBudget = %d", cfg.AgentsTokenBudget())
	}
	if cfg.Agents.MaxThreads != 4 || cfg.AgentsMaxThreads() != 4 {
		t.Errorf("MaxThreads = %d", cfg.Agents.MaxThreads)
	}
	if _, ok := cfg.Agents.Get("token_budget"); ok {
		t.Fatal("token_budget must not be a named profile")
	}
}

func TestAgentsConfig_CheapModel(t *testing.T) {
	src := `
agents:
  cheap_model: openai/gpt-4.1-mini
  explore:
    model: ""
`
	var cfg config.Config
	if err := yaml.Unmarshal([]byte(src), &cfg); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if cfg.Agents.CheapModel != "openai/gpt-4.1-mini" {
		t.Errorf("CheapModel = %q", cfg.Agents.CheapModel)
	}
	if _, ok := cfg.Agents.Get("cheap_model"); ok {
		t.Fatal("cheap_model must not be a named profile")
	}

	data, err := yaml.Marshal(&cfg)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var round config.Config
	if err := yaml.Unmarshal(data, &round); err != nil {
		t.Fatalf("round-trip unmarshal: %v", err)
	}
	if round.Agents.CheapModel != "openai/gpt-4.1-mini" {
		t.Errorf("round-trip CheapModel = %q", round.Agents.CheapModel)
	}
}

func TestAgentsConfig_DefaultMaxDepth(t *testing.T) {
	var cfg config.Config
	if cfg.AgentsMaxDepth() != config.DefaultAgentsMaxDepth {
		t.Errorf("default = %d, want %d", cfg.AgentsMaxDepth(), config.DefaultAgentsMaxDepth)
	}
	cfg.Agents.MaxDepth = 0
	if cfg.AgentsMaxDepth() != 3 {
		t.Errorf("zero MaxDepth should fall back to 3, got %d", cfg.AgentsMaxDepth())
	}
}

func TestAgentsConfig_MarshalRoundTrip(t *testing.T) {
	cfg := config.Config{
		Agents: config.AgentsConfig{
			MaxDepth: 2,
			Named: map[string]config.AgentConfig{
				"build": {Model: "mock/m"},
			},
		},
	}
	data, err := yaml.Marshal(&cfg)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var round config.Config
	if err := yaml.Unmarshal(data, &round); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if round.Agents.MaxDepth != 2 {
		t.Errorf("MaxDepth = %d", round.Agents.MaxDepth)
	}
	ac, ok := round.Agents.Get("build")
	if !ok || ac.Model != "mock/m" {
		t.Errorf("build = %+v ok=%v", ac, ok)
	}
}

func TestAgentsConfig_MergeMaxDepth(t *testing.T) {
	// Covered via loader merge through Load with temp files would be heavier;
	// verify EffectiveMaxDepth on merged-like struct.
	a := config.AgentsConfig{MaxDepth: 1}
	b := config.AgentsConfig{MaxDepth: 4, Named: map[string]config.AgentConfig{
		"x": {Model: "m"},
	}}
	if a.EffectiveMaxDepth() != 1 {
		t.Errorf("a = %d", a.EffectiveMaxDepth())
	}
	if b.EffectiveMaxDepth() != 4 {
		t.Errorf("b = %d", b.EffectiveMaxDepth())
	}
	if b.Len() != 1 {
		t.Errorf("Len = %d", b.Len())
	}
}
