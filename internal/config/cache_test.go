package config_test

import (
	"os"
	"path/filepath"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/daniilperestoronin/ulmi/internal/config"
	"github.com/daniilperestoronin/ulmi/internal/llm"
)

func TestCacheConfig_DefaultEnabled(t *testing.T) {
	var c config.CacheConfig
	if !c.EnabledOrDefault() {
		t.Error("omitted enabled must default to true")
	}
	got := llm.CacheFromConfig(c)
	if !got.Enabled || got.TTL != llm.DefaultCacheTTL {
		t.Errorf("CacheFromConfig default: %+v", got)
	}
}

func TestConfig_UnmarshalLLMCache(t *testing.T) {
	src := `
llm:
  cache:
    enabled: true
    ttl: 1h
    min_tokens: 2048
providers:
  anthropic:
    cache:
      ttl: 5m
agents:
  plan:
    cache:
      ttl: 1h
`
	var cfg config.Config
	if err := yaml.Unmarshal([]byte(src), &cfg); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if cfg.LLM.Cache.TTL != "1h" || cfg.LLM.Cache.MinTokens != 2048 {
		t.Errorf("llm.cache: %+v", cfg.LLM.Cache)
	}
	if cfg.Providers["anthropic"].Cache.TTL != "5m" {
		t.Errorf("provider cache: %+v", cfg.Providers["anthropic"].Cache)
	}
	ac, ok := cfg.Agents.Get("plan")
	if !ok || ac.Cache.TTL != "1h" {
		t.Errorf("agent cache: %+v ok=%v", ac.Cache, ok)
	}
}

func TestConfig_ResolveCache_Priority(t *testing.T) {
	enabled := true
	cfg := &config.Config{
		LLM: config.LLMConfig{Cache: config.CacheConfig{Enabled: &enabled, TTL: "5m", MinTokens: 1024}},
		Providers: map[string]config.ProviderConfig{
			"anthropic": {Cache: config.CacheConfig{TTL: "1h"}},
		},
	}
	cfg.Agents.Named = map[string]config.AgentConfig{
		"plan": {Cache: config.CacheConfig{MinTokens: 4096}},
	}

	base := llm.CacheFromConfig(cfg.ResolveCache("openai", "build"))
	if base.TTL != llm.CacheTTL5m || base.MinTokens != 1024 {
		t.Errorf("global: %+v", base)
	}
	prov := llm.CacheFromConfig(cfg.ResolveCache("anthropic", "build"))
	if prov.TTL != llm.CacheTTL1h || prov.MinTokens != 1024 {
		t.Errorf("provider override: %+v", prov)
	}
	agent := llm.CacheFromConfig(cfg.ResolveCache("anthropic", "plan"))
	if agent.TTL != llm.CacheTTL1h || agent.MinTokens != 4096 {
		t.Errorf("agent override: %+v", agent)
	}
}

func TestConfig_ResolveCache_Disabled(t *testing.T) {
	off := false
	cfg := &config.Config{
		LLM: config.LLMConfig{Cache: config.CacheConfig{Enabled: &off, TTL: "5m"}},
	}
	got := llm.CacheFromConfig(cfg.ResolveCache("anthropic", "build"))
	if got.Enabled {
		t.Error("enabled: false must disable caching")
	}
}

func TestLoader_MergesLLMCache(t *testing.T) {
	dir := t.TempDir()
	global := filepath.Join(dir, "global.yaml")
	project := filepath.Join(dir, "project.yaml")
	if err := os.WriteFile(global, []byte("llm:\n  cache:\n    ttl: 5m\n    min_tokens: 1024\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(project, []byte("llm:\n  cache:\n    ttl: 1h\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, _, err := config.Load(config.LoadOptions{
		GlobalConfigPath:  global,
		ProjectConfigPath: project,
	})
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	got := llm.CacheFromConfig(cfg.ResolveCache("", ""))
	if got.TTL != llm.CacheTTL1h {
		t.Errorf("ttl: want 1h, got %q", got.TTL)
	}
	if got.MinTokens != 1024 {
		t.Errorf("min_tokens should keep global 1024, got %d", got.MinTokens)
	}
}

func TestLoader_LLMFieldIsKnown(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "ulmi.yaml")
	if err := os.WriteFile(path, []byte("llm:\n  cache:\n    enabled: true\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, warns, err := config.Load(config.LoadOptions{
		GlobalConfigPath:  "-",
		ProjectConfigPath: path,
	})
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	for _, w := range warns {
		if w == "unknown field: llm" {
			t.Fatalf("llm should be a known field, got warnings %v", warns)
		}
	}
}
