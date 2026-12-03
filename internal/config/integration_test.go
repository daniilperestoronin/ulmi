package config_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/config"
)

// TestIntegration_FullLoadValidateMerge exercises the complete pipeline:
// built-in defaults → global config → env substitution → project config → CLI override → validate.
func TestIntegration_FullLoadValidateMerge(t *testing.T) {
	t.Setenv("MY_ANTHROPIC_KEY", "sk-ant-integration-test")

	dir := t.TempDir()

	globalYAML := `
model: ollama/llama3
providers:
  ollama:
    base_url: http://localhost:11434
sessions:
  storage: sqlite
  auto_compact_tokens: 80000
`
	projectYAML := `
model: anthropic/claude-sonnet-4-5
providers:
  anthropic:
    api_key: ${MY_ANTHROPIC_KEY}
tui:
  theme: dracula
`

	globalPath := filepath.Join(dir, "config.yaml")
	projectPath := filepath.Join(dir, "ulmi.yaml")

	if err := os.WriteFile(globalPath, []byte(globalYAML), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(projectPath, []byte(projectYAML), 0o600); err != nil {
		t.Fatal(err)
	}

	cfg, warns, err := config.Load(config.LoadOptions{
		GlobalConfigPath:  globalPath,
		ProjectConfigPath: projectPath,
		Validate:          true,
		Overrides: &config.Config{
			TUI: config.TUIConfig{Theme: "nord"},
		},
	})
	if err != nil {
		t.Fatalf("load+validate: %v", err)
	}
	if len(warns) > 0 {
		t.Logf("warnings: %v", warns)
	}

	// Project config overrides global model.
	if cfg.Model != "anthropic/claude-sonnet-4-5" {
		t.Errorf("model: want %q, got %q", "anthropic/claude-sonnet-4-5", cfg.Model)
	}

	// Env substitution resolved.
	if cfg.Providers["anthropic"].APIKey != "sk-ant-integration-test" {
		t.Errorf("providers.anthropic.api_key: want resolved value, got %q", cfg.Providers["anthropic"].APIKey)
	}

	// Global config preserved (not overridden by project).
	if cfg.Providers["ollama"].BaseURL != "http://localhost:11434" {
		t.Errorf("providers.ollama.base_url: want %q, got %q", "http://localhost:11434", cfg.Providers["ollama"].BaseURL)
	}

	// Sessions auto_compact_tokens from global is preserved.
	if cfg.Sessions.AutoCompactTokens != 80000 {
		t.Errorf("sessions.auto_compact_tokens: want 80000, got %d", cfg.Sessions.AutoCompactTokens)
	}

	// CLI override wins over project config.
	if cfg.TUI.Theme != "nord" {
		t.Errorf("tui.theme: want %q (CLI override), got %q", "nord", cfg.TUI.Theme)
	}

	// Built-in default for sessions.storage is preserved.
	if cfg.Sessions.Storage != "sqlite" {
		t.Errorf("sessions.storage: want %q (from global), got %q", "sqlite", cfg.Sessions.Storage)
	}
}
