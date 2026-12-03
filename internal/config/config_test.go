package config_test

import (
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/daniilperestoronin/ulmi/internal/config"
)

const fullYAML = `
model: anthropic/claude-sonnet-4-5

providers:
  anthropic:
    api_key: sk-ant-123
    base_url: https://api.anthropic.com/v1
  ollama:
    base_url: http://localhost:11434

models:
  anthropic/claude-sonnet-4-5:
    max_tokens: 16384
    temperature: 0
  ollama/qwen3:
    max_tokens: 8192
    temperature: 0.1
    context_window: 131072

model_groups:
  coding:
    description: "Models for coding"
    models:
      - anthropic/claude-sonnet-4-5
      - ollama/qwen3

agents:
  build:
    model: anthropic/claude-sonnet-4-5
    system_prompt_file: .ulmi/agents/build.md
    tools:
      bash: "true"
      read: "true"
      write: "true"

permissions:
  edit: ask
  bash: ask
  rules:
    - pattern: "*.go"
      edit: allow
    - pattern: "go.mod"
      edit: deny

mcp:
  github:
    type: local
    command: ["npx", "-y", "@modelcontextprotocol/server-github"]
    enabled: true
    environment:
      GITHUB_TOKEN: ghp_abc

tui:
  theme: catppuccin-mocha
  leader_key: ctrl+x
  keybinds:
    new_session: "<leader>n"
    quit: "<leader>q"

sessions:
  storage: sqlite
  path: ~/.local/share/ulmi/sessions.db
  auto_compact_tokens: 100000

sharing:
  enabled: false
`

func TestConfig_Unmarshal(t *testing.T) {
	var cfg config.Config
	if err := yaml.Unmarshal([]byte(fullYAML), &cfg); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	if cfg.Model != "anthropic/claude-sonnet-4-5" {
		t.Errorf("model: want %q, got %q", "anthropic/claude-sonnet-4-5", cfg.Model)
	}

	ant, ok := cfg.Providers["anthropic"]
	if !ok {
		t.Fatal("providers.anthropic not found")
	}
	if ant.APIKey != "sk-ant-123" {
		t.Errorf("providers.anthropic.api_key: want %q, got %q", "sk-ant-123", ant.APIKey)
	}
	if ant.BaseURL != "https://api.anthropic.com/v1" {
		t.Errorf("providers.anthropic.base_url: want %q, got %q", "https://api.anthropic.com/v1", ant.BaseURL)
	}

	m, ok := cfg.Models["ollama/qwen3"]
	if !ok {
		t.Fatal("models.ollama/qwen3 not found")
	}
	if m.ContextWindow != 131072 {
		t.Errorf("models.ollama/qwen3.context_window: want 131072, got %d", m.ContextWindow)
	}

	grp, ok := cfg.ModelGroups["coding"]
	if !ok {
		t.Fatal("model_groups.coding not found")
	}
	if len(grp.Models) != 2 {
		t.Errorf("model_groups.coding.models: want 2, got %d", len(grp.Models))
	}

	agent, ok := cfg.Agents.Get("build")
	if !ok {
		t.Fatal("agents.build not found")
	}
	if agent.Tools["bash"] != "true" {
		t.Errorf("agents.build.tools.bash: want %q, got %q", "true", agent.Tools["bash"])
	}

	if cfg.Permissions.Edit != "ask" {
		t.Errorf("permissions.edit: want %q, got %q", "ask", cfg.Permissions.Edit)
	}
	if len(cfg.Permissions.Rules) != 2 {
		t.Errorf("permissions.rules: want 2, got %d", len(cfg.Permissions.Rules))
	}
	if cfg.Permissions.Rules[0].Pattern != "*.go" {
		t.Errorf("permissions.rules[0].pattern: want %q, got %q", "*.go", cfg.Permissions.Rules[0].Pattern)
	}

	mcp, ok := cfg.MCP["github"]
	if !ok {
		t.Fatal("mcp.github not found")
	}
	if !mcp.Enabled {
		t.Error("mcp.github.enabled: want true")
	}
	if len(mcp.Command) != 3 {
		t.Errorf("mcp.github.command: want 3 items, got %d", len(mcp.Command))
	}

	if cfg.TUI.Theme != "catppuccin-mocha" {
		t.Errorf("tui.theme: want %q, got %q", "catppuccin-mocha", cfg.TUI.Theme)
	}
	if cfg.TUI.Keybinds["quit"] != "<leader>q" {
		t.Errorf("tui.keybinds.quit: want %q, got %q", "<leader>q", cfg.TUI.Keybinds["quit"])
	}
	// show_thinking is not set in fullYAML → should be nil (not set, not the default).
	if cfg.TUI.ShowThinking != nil {
		t.Errorf("tui.show_thinking: want nil (unset), got %v", *cfg.TUI.ShowThinking)
	}

	if cfg.Sessions.Storage != "sqlite" {
		t.Errorf("sessions.storage: want %q, got %q", "sqlite", cfg.Sessions.Storage)
	}
	if cfg.Sessions.AutoCompactTokens != 100000 {
		t.Errorf("sessions.auto_compact_tokens: want 100000, got %d", cfg.Sessions.AutoCompactTokens)
	}

	if cfg.Sharing.Enabled {
		t.Error("sharing.enabled: want false")
	}
}

func TestModelGroups_Parse(t *testing.T) {
	const src = `
model_groups:
  fast:
    description: "Fastest models"
    models:
      - openai/gpt-4.1-mini
      - ollama/qwen3
  smart:
    description: "Smartest models"
    models:
      - anthropic/claude-opus-4
      - openai/gpt-4.1
`
	var cfg config.Config
	if err := unmarshalCfg(src, &cfg); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	fast, ok := cfg.ModelGroups["fast"]
	if !ok {
		t.Fatal("model_groups.fast not found")
	}
	if fast.Description != "Fastest models" {
		t.Errorf("description: want %q, got %q", "Fastest models", fast.Description)
	}
	if len(fast.Models) != 2 {
		t.Errorf("fast.models: want 2, got %d", len(fast.Models))
	}
	if fast.Models[0] != "openai/gpt-4.1-mini" {
		t.Errorf("fast.models[0]: want %q, got %q", "openai/gpt-4.1-mini", fast.Models[0])
	}

	if _, ok := cfg.ModelGroups["smart"]; !ok {
		t.Fatal("model_groups.smart not found")
	}
}

func TestAgentConfig_ModelGroup(t *testing.T) {
	const src = `
agents:
  coding:
    model_group: coding
    system_prompt_file: .ulmi/agents/coding.md
`
	var cfg config.Config
	if err := unmarshalCfg(src, &cfg); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	a, ok := cfg.Agents.Get("coding")
	if !ok {
		t.Fatal("agents.coding not found")
	}
	if a.ModelGroup != "coding" {
		t.Errorf("model_group: want %q, got %q", "coding", a.ModelGroup)
	}
	if a.Model != "" {
		t.Errorf("model should be empty when model_group is set, got %q", a.Model)
	}
}

func TestModelGroups_EmptyModels(t *testing.T) {
	const src = `
model_groups:
  empty:
    description: "Empty group"
    models: []
`
	var cfg config.Config
	if err := unmarshalCfg(src, &cfg); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	g, ok := cfg.ModelGroups["empty"]
	if !ok {
		t.Fatal("model_groups.empty not found")
	}
	if len(g.Models) != 0 {
		t.Errorf("expected empty models, got %v", g.Models)
	}
}

// unmarshalCfg is a local helper to keep test YAML fragments compact.
func unmarshalCfg(src string, v any) error {
	return yaml.Unmarshal([]byte(src), v)
}

func TestTUIConfig_ShowThinking_Unmarshal(t *testing.T) {
	tests := []struct {
		name     string
		yaml     string
		wantNil  bool
		wantVal  bool
		wantShow bool // IsShowThinking()
	}{
		{
			name:     "not set",
			yaml:     `tui: {theme: dracula}`,
			wantNil:  true,
			wantShow: true,
		},
		{
			name:     "explicit true",
			yaml:     "tui:\n  show_thinking: true",
			wantVal:  true,
			wantShow: true,
		},
		{
			name:     "explicit false",
			yaml:     "tui:\n  show_thinking: false",
			wantVal:  false,
			wantShow: false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var cfg config.Config
			if err := unmarshalCfg(tt.yaml, &cfg); err != nil {
				t.Fatalf("unmarshal: %v", err)
			}
			if tt.wantNil {
				if cfg.TUI.ShowThinking != nil {
					t.Errorf("ShowThinking: want nil, got %v", *cfg.TUI.ShowThinking)
				}
			} else {
				if cfg.TUI.ShowThinking == nil {
					t.Fatal("ShowThinking: want non-nil, got nil")
				}
				if *cfg.TUI.ShowThinking != tt.wantVal {
					t.Errorf("ShowThinking: want %v, got %v", tt.wantVal, *cfg.TUI.ShowThinking)
				}
			}
			if got := cfg.TUI.IsShowThinking(); got != tt.wantShow {
				t.Errorf("IsShowThinking(): want %v, got %v", tt.wantShow, got)
			}
		})
	}
}

func TestTUIConfig_ToolOutput_Unmarshal(t *testing.T) {
	tests := []struct {
		name        string
		yaml        string
		wantVal     string
		wantCompact bool
	}{
		{
			name:        "not set defaults to compact",
			yaml:        `tui: {theme: dracula}`,
			wantCompact: true,
		},
		{
			name:        "explicit compact",
			yaml:        "tui:\n  tool_output: compact",
			wantVal:     "compact",
			wantCompact: true,
		},
		{
			name:        "explicit full",
			yaml:        "tui:\n  tool_output: full",
			wantVal:     "full",
			wantCompact: false,
		},
		{
			name:        "case insensitive full",
			yaml:        "tui:\n  tool_output: Full",
			wantVal:     "Full",
			wantCompact: false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var cfg config.Config
			if err := unmarshalCfg(tt.yaml, &cfg); err != nil {
				t.Fatalf("unmarshal: %v", err)
			}
			if cfg.TUI.ToolOutput != tt.wantVal {
				t.Errorf("ToolOutput: want %q, got %q", tt.wantVal, cfg.TUI.ToolOutput)
			}
			if got := cfg.TUI.IsToolOutputCompact(); got != tt.wantCompact {
				t.Errorf("IsToolOutputCompact(): want %v, got %v", tt.wantCompact, got)
			}
		})
	}
}

func TestTUIConfig_PrintHistoryOnExit_Unmarshal(t *testing.T) {
	tests := []struct {
		name     string
		yaml     string
		wantNil  bool
		wantVal  bool
		wantShow bool
	}{
		{
			name:     "not set",
			yaml:     `tui: {theme: dracula}`,
			wantNil:  true,
			wantShow: true,
		},
		{
			name:     "explicit true",
			yaml:     "tui:\n  print_history_on_exit: true",
			wantVal:  true,
			wantShow: true,
		},
		{
			name:     "explicit false",
			yaml:     "tui:\n  print_history_on_exit: false",
			wantVal:  false,
			wantShow: false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var cfg config.Config
			if err := unmarshalCfg(tt.yaml, &cfg); err != nil {
				t.Fatalf("unmarshal: %v", err)
			}
			if tt.wantNil {
				if cfg.TUI.PrintHistoryOnExit != nil {
					t.Errorf("PrintHistoryOnExit: want nil, got %v", *cfg.TUI.PrintHistoryOnExit)
				}
			} else {
				if cfg.TUI.PrintHistoryOnExit == nil {
					t.Fatal("PrintHistoryOnExit: want non-nil, got nil")
				}
				if *cfg.TUI.PrintHistoryOnExit != tt.wantVal {
					t.Errorf("PrintHistoryOnExit: want %v, got %v", tt.wantVal, *cfg.TUI.PrintHistoryOnExit)
				}
			}
			if got := cfg.TUI.IsPrintHistoryOnExit(); got != tt.wantShow {
				t.Errorf("IsPrintHistoryOnExit(): want %v, got %v", tt.wantShow, got)
			}
		})
	}
}

func TestShellModeConfig_Defaults(t *testing.T) {
	var cfg config.ShellModeConfig

	if !cfg.IsEnabled() {
		t.Error("IsEnabled(): want true by default")
	}
	if cfg.ShouldRespondToOutput() {
		t.Error("ShouldRespondToOutput(): want false by default")
	}
	if got := cfg.MaxOutputLinesOrDefault(); got != 150 {
		t.Errorf("MaxOutputLinesOrDefault(): want 150, got %d", got)
	}

	disabled := false
	respond := true
	cfg = config.ShellModeConfig{
		Enabled:         &disabled,
		RespondToOutput: &respond,
		MaxOutputLines:  50,
	}
	if cfg.IsEnabled() {
		t.Error("IsEnabled(): want false when explicitly disabled")
	}
	if !cfg.ShouldRespondToOutput() {
		t.Error("ShouldRespondToOutput(): want true when explicitly enabled")
	}
	if got := cfg.MaxOutputLinesOrDefault(); got != 50 {
		t.Errorf("MaxOutputLinesOrDefault(): want 50, got %d", got)
	}
}

func TestConfig_Marshal(t *testing.T) {
	cfg := config.Config{
		Model: "ollama/qwen3",
		Providers: map[string]config.ProviderConfig{
			"ollama": {BaseURL: "http://localhost:11434"},
		},
	}

	data, err := yaml.Marshal(&cfg)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	var roundtrip config.Config
	if err := yaml.Unmarshal(data, &roundtrip); err != nil {
		t.Fatalf("roundtrip unmarshal: %v", err)
	}

	if roundtrip.Model != cfg.Model {
		t.Errorf("model: want %q, got %q", cfg.Model, roundtrip.Model)
	}
	if roundtrip.Providers["ollama"].BaseURL != cfg.Providers["ollama"].BaseURL {
		t.Errorf("providers.ollama.base_url: want %q, got %q",
			cfg.Providers["ollama"].BaseURL,
			roundtrip.Providers["ollama"].BaseURL)
	}
}

func TestModelConfig_ThinkingBudget_Unmarshal(t *testing.T) {
	const src = `
models:
  anthropic/claude-sonnet-4-5:
    thinking_budget: 8192
    temperature: 0.5
`
	var cfg config.Config
	if err := unmarshalCfg(src, &cfg); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	mc, ok := cfg.Models["anthropic/claude-sonnet-4-5"]
	if !ok {
		t.Fatal("expected model config")
	}
	if mc.ThinkingBudget != 8192 {
		t.Errorf("thinking_budget: want 8192, got %d", mc.ThinkingBudget)
	}
	if mc.Temperature != 0.5 {
		t.Errorf("temperature: want 0.5, got %v", mc.Temperature)
	}
}

func TestDefaultConfigTemplate_OmitsRemovedLsTool(t *testing.T) {
	t.Parallel()
	if strings.Contains(config.DefaultConfigTemplate, "ls: allow") {
		t.Fatal("starter YAML still lists the removed ls tool")
	}
}
