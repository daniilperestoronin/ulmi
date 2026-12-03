package config_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/config"
)

func writeFile(t *testing.T, dir, name, content string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("writeFile %s: %v", path, err)
	}
	return path
}

func TestLoader_Load_UlmiConfigDiscovery(t *testing.T) {
	cases := []struct {
		name string
		env  bool
	}{
		{name: "workspace"},
		{name: "environment", env: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			t.Chdir(dir)
			t.Setenv("ULMI_CONFIG", "")
			writeFile(t, dir, "ulmi.yaml", "model: ollama/workspace\n")
			want := "ollama/workspace"
			if tc.env {
				path := writeFile(t, dir, "custom.yaml", "model: ollama/environment\n")
				t.Setenv("ULMI_CONFIG", path)
				want = "ollama/environment"
			}
			cfg, _, err := config.Load(config.LoadOptions{GlobalConfigPath: "-"})
			if err != nil {
				t.Fatalf("load config: %v", err)
			}
			if cfg.Model != want {
				t.Errorf("model = %q, want %q", cfg.Model, want)
			}
		})
	}
}

// TestLoader_EmptyFile_UsesDefaults treats an empty YAML file as valid (io.EOF).
func TestLoader_EmptyFile_UsesDefaults(t *testing.T) {
	dir := t.TempDir()
	path := writeFile(t, dir, "empty.yaml", "")

	cfg, warns, err := config.Load(config.LoadOptions{
		GlobalConfigPath:  path,
		ProjectConfigPath: "-",
	})
	if err != nil {
		t.Fatalf("load empty file: %v", err)
	}
	if cfg.Model == "" {
		t.Fatal("empty file should keep built-in defaults")
	}
	if len(warns) != 0 {
		t.Fatalf("warns = %v, want none", warns)
	}
}

// TestLoader_Defaults verifies the loader returns built-in defaults when no files exist.
func TestLoader_Defaults(t *testing.T) {
	cfg, warns, err := config.Load(config.LoadOptions{})
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	_ = warns

	if cfg.Model == "" {
		t.Error("default model should not be empty")
	}
	if cfg.Sessions.Storage == "" {
		t.Error("default sessions.storage should not be empty")
	}
}

// TestLoader_MergeProjectOverridesGlobal checks that project config overrides global.
func TestLoader_MergeProjectOverridesGlobal(t *testing.T) {
	dir := t.TempDir()

	globalYAML := `model: ollama/llama3`
	projectYAML := `model: openai/gpt-4.1`

	globalPath := writeFile(t, dir, "global.yaml", globalYAML)
	projectPath := writeFile(t, dir, "project.yaml", projectYAML)

	cfg, _, err := config.Load(config.LoadOptions{
		GlobalConfigPath:  globalPath,
		ProjectConfigPath: projectPath,
	})
	if err != nil {
		t.Fatalf("load: %v", err)
	}

	if cfg.Model != "openai/gpt-4.1" {
		t.Errorf("model: want %q, got %q", "openai/gpt-4.1", cfg.Model)
	}
}

func TestLoader_MergeCheapModel(t *testing.T) {
	dir := t.TempDir()
	globalPath := writeFile(t, dir, "global.yaml", `
agents:
  cheap_model: openai/gpt-4.1-mini
  max_depth: 2
`)
	projectPath := writeFile(t, dir, "project.yaml", `
agents:
  cheap_model: ollama/qwen3
`)
	cfg, _, err := config.Load(config.LoadOptions{
		GlobalConfigPath:  globalPath,
		ProjectConfigPath: projectPath,
	})
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if cfg.Agents.CheapModel != "ollama/qwen3" {
		t.Errorf("CheapModel = %q, want project override", cfg.Agents.CheapModel)
	}
	if cfg.Agents.MaxDepth != 2 {
		t.Errorf("MaxDepth = %d, want preserved 2", cfg.Agents.MaxDepth)
	}
}

// TestLoader_MergePreservesUnset verifies that unset fields in higher-priority config
// are kept from lower-priority config (deep merge).
func TestLoader_MergePreservesUnset(t *testing.T) {
	dir := t.TempDir()

	globalYAML := `
model: ollama/qwen3
sessions:
  storage: sqlite
  auto_compact_tokens: 50000
`
	projectYAML := `
sessions:
  path: /tmp/test.db
`

	globalPath := writeFile(t, dir, "global.yaml", globalYAML)
	projectPath := writeFile(t, dir, "project.yaml", projectYAML)

	cfg, _, err := config.Load(config.LoadOptions{
		GlobalConfigPath:  globalPath,
		ProjectConfigPath: projectPath,
	})
	if err != nil {
		t.Fatalf("load: %v", err)
	}

	if cfg.Sessions.Storage != "sqlite" {
		t.Errorf("sessions.storage: want %q, got %q", "sqlite", cfg.Sessions.Storage)
	}
	if cfg.Sessions.AutoCompactTokens != 50000 {
		t.Errorf("sessions.auto_compact_tokens: want 50000, got %d", cfg.Sessions.AutoCompactTokens)
	}
	if cfg.Sessions.Path != "/tmp/test.db" {
		t.Errorf("sessions.path: want %q, got %q", "/tmp/test.db", cfg.Sessions.Path)
	}
}

// TestLoader_MergeMapsAreMerged checks that maps (e.g. providers) are merged, not replaced.
func TestLoader_MergeMapsAreMerged(t *testing.T) {
	dir := t.TempDir()

	globalYAML := `
providers:
  ollama:
    base_url: http://localhost:11434
  anthropic:
    api_key: sk-from-global
`
	projectYAML := `
providers:
  anthropic:
    api_key: sk-from-project
  openai:
    api_key: sk-openai
`

	globalPath := writeFile(t, dir, "global.yaml", globalYAML)
	projectPath := writeFile(t, dir, "project.yaml", projectYAML)

	cfg, _, err := config.Load(config.LoadOptions{
		GlobalConfigPath:  globalPath,
		ProjectConfigPath: projectPath,
	})
	if err != nil {
		t.Fatalf("load: %v", err)
	}

	if _, ok := cfg.Providers["ollama"]; !ok {
		t.Error("providers.ollama: should be present from global config")
	}
	if cfg.Providers["anthropic"].APIKey != "sk-from-project" {
		t.Errorf("providers.anthropic.api_key: want %q, got %q", "sk-from-project", cfg.Providers["anthropic"].APIKey)
	}
	if cfg.Providers["openai"].APIKey != "sk-openai" {
		t.Errorf("providers.openai.api_key: want %q, got %q", "sk-openai", cfg.Providers["openai"].APIKey)
	}
}

// TestLoader_EnvSubstitution verifies ${VAR} is replaced with env var value.
func TestLoader_EnvSubstitution(t *testing.T) {
	t.Setenv("TEST_API_KEY", "sk-from-env")

	dir := t.TempDir()
	projectYAML := `
providers:
  anthropic:
    api_key: ${TEST_API_KEY}
`
	projectPath := writeFile(t, dir, "project.yaml", projectYAML)

	cfg, _, err := config.Load(config.LoadOptions{
		ProjectConfigPath: projectPath,
	})
	if err != nil {
		t.Fatalf("load: %v", err)
	}

	if cfg.Providers["anthropic"].APIKey != "sk-from-env" {
		t.Errorf("api_key: want %q, got %q", "sk-from-env", cfg.Providers["anthropic"].APIKey)
	}
}

// TestLoader_EnvSubstitutionMissing verifies that missing env vars are left as empty string.
func TestLoader_EnvSubstitutionMissing(t *testing.T) {
	if err := os.Unsetenv("NONEXISTENT_VAR_XYZ"); err != nil {
		t.Fatal(err)
	}

	dir := t.TempDir()
	projectYAML := `
providers:
  openai:
    api_key: ${NONEXISTENT_VAR_XYZ}
`
	projectPath := writeFile(t, dir, "project.yaml", projectYAML)

	cfg, _, err := config.Load(config.LoadOptions{
		GlobalConfigPath:  "-",
		ProjectConfigPath: projectPath,
	})
	if err != nil {
		t.Fatalf("load: %v", err)
	}

	if cfg.Providers["openai"].APIKey != "" {
		t.Errorf("api_key: want empty string for missing env var, got %q", cfg.Providers["openai"].APIKey)
	}
}

// TestLoader_CLIOverrides verifies that CLI overrides take highest priority.
func TestLoader_CLIOverrides(t *testing.T) {
	dir := t.TempDir()
	projectYAML := `model: ollama/qwen3`
	projectPath := writeFile(t, dir, "project.yaml", projectYAML)

	cfg, _, err := config.Load(config.LoadOptions{
		ProjectConfigPath: projectPath,
		Overrides: &config.Config{
			Model: "openai/gpt-4.1",
		},
	})
	if err != nil {
		t.Fatalf("load: %v", err)
	}

	if cfg.Model != "openai/gpt-4.1" {
		t.Errorf("model: want %q, got %q", "openai/gpt-4.1", cfg.Model)
	}
}

// TestLoader_UnknownFieldsWarn verifies that unknown YAML fields produce warnings, not errors.
func TestLoader_UnknownFieldsWarn(t *testing.T) {
	dir := t.TempDir()
	projectYAML := `
model: ollama/qwen3
future_feature: something_new
`
	projectPath := writeFile(t, dir, "project.yaml", projectYAML)

	cfg, warns, err := config.Load(config.LoadOptions{
		ProjectConfigPath: projectPath,
	})
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if cfg.Model != "ollama/qwen3" {
		t.Errorf("model: want %q, got %q", "ollama/qwen3", cfg.Model)
	}

	foundWarn := false
	for _, w := range warns {
		if w == "unknown field: future_feature" {
			foundWarn = true
			break
		}
	}
	if !foundWarn {
		t.Errorf("expected warning about 'future_feature', got: %v", warns)
	}
}

// TestLoader_ShowThinkingDefaultTrue verifies that show_thinking defaults to true.
func TestLoader_ShowThinkingDefaultTrue(t *testing.T) {
	cfg, _, err := config.Load(config.LoadOptions{
		GlobalConfigPath:  "-",
		ProjectConfigPath: "-",
	})
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if !cfg.TUI.IsShowThinking() {
		t.Error("show_thinking: want default true, got false")
	}
}

// TestLoader_ToolOutputDefaultCompact verifies tool_output defaults to compact.
func TestLoader_ToolOutputDefaultCompact(t *testing.T) {
	cfg, _, err := config.Load(config.LoadOptions{
		GlobalConfigPath:  "-",
		ProjectConfigPath: "-",
	})
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if !cfg.TUI.IsToolOutputCompact() {
		t.Error("tool_output: want default compact, got full")
	}
	if cfg.TUI.ToolOutput != "compact" {
		t.Errorf("ToolOutput: want compact, got %q", cfg.TUI.ToolOutput)
	}
}

// TestLoader_ToolOutputOverrideFull verifies a project config can set full output.
func TestLoader_ToolOutputOverrideFull(t *testing.T) {
	dir := t.TempDir()
	projectPath := writeFile(t, dir, "project.yaml", "tui:\n  tool_output: full\n")

	cfg, _, err := config.Load(config.LoadOptions{
		GlobalConfigPath:  "-",
		ProjectConfigPath: projectPath,
	})
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if cfg.TUI.IsToolOutputCompact() {
		t.Error("tool_output: want full after override, got compact")
	}
}

// TestLoader_ShowThinkingOverrideFalse verifies that a project config can disable show_thinking.
func TestLoader_ShowThinkingOverrideFalse(t *testing.T) {
	dir := t.TempDir()
	projectYAML := "tui:\n  show_thinking: false\n"
	projectPath := writeFile(t, dir, "project.yaml", projectYAML)

	cfg, _, err := config.Load(config.LoadOptions{
		GlobalConfigPath:  "-",
		ProjectConfigPath: projectPath,
	})
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if cfg.TUI.IsShowThinking() {
		t.Error("show_thinking: want false after override, got true")
	}
}

func TestLoader_LogPromptsDefaultFalse(t *testing.T) {
	cfg, _, err := config.Load(config.LoadOptions{
		GlobalConfigPath:  "-",
		ProjectConfigPath: "-",
	})
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if cfg.Logging.LogPromptsEnabled() {
		t.Fatal("log_prompts must default to false")
	}
}

func TestLoader_LogPromptsOverrideTrue(t *testing.T) {
	dir := t.TempDir()
	path := writeFile(t, dir, "project.yaml", "logging:\n  log_prompts: true\n")
	cfg, _, err := config.Load(config.LoadOptions{
		GlobalConfigPath:  "-",
		ProjectConfigPath: path,
	})
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if !cfg.Logging.LogPromptsEnabled() {
		t.Fatal("log_prompts: true must enable prompt bodies")
	}
}

// TestLoader_FileOpenerCommand verifies tui.file_opener.command is merged from project config.
func TestLoader_FileOpenerCommand(t *testing.T) {
	dir := t.TempDir()
	projectYAML := "tui:\n  file_opener:\n    command: \"cd {cwd} && exec hx {file}:{line}\"\n"
	projectPath := writeFile(t, dir, "project.yaml", projectYAML)

	cfg, _, err := config.Load(config.LoadOptions{
		GlobalConfigPath:  "-",
		ProjectConfigPath: projectPath,
	})
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	want := "cd {cwd} && exec hx {file}:{line}"
	if cfg.TUI.FileOpener.Command != want {
		t.Errorf("file_opener.command: got %q, want %q", cfg.TUI.FileOpener.Command, want)
	}
}

// TestLoader_ValidationError verifies that an invalid provider config produces an error.
func TestLoader_ValidationError(t *testing.T) {
	dir := t.TempDir()
	// Provider declared with api_key that is required but left empty after env substitution.
	projectYAML := `
model: anthropic/claude-sonnet-4-5
providers:
  anthropic:
    api_key: ""
`
	projectPath := writeFile(t, dir, "project.yaml", projectYAML)

	_, _, err := config.Load(config.LoadOptions{
		GlobalConfigPath:  "-",
		ProjectConfigPath: projectPath,
		Validate:          true,
	})
	if err == nil {
		t.Fatal("expected validation error for empty anthropic api_key, got nil")
	}
}

func TestLoader_ValidationCompatProvider_AllowsEmptyAPIKey(t *testing.T) {
	dir := t.TempDir()
	projectYAML := `
model: local/my-model
providers:
  local:
    base_url: http://127.0.0.1:8080/v1
    api_key: ""
`
	projectPath := writeFile(t, dir, "project.yaml", projectYAML)

	_, _, err := config.Load(config.LoadOptions{
		GlobalConfigPath:  "-",
		ProjectConfigPath: projectPath,
		Validate:          true,
	})
	if err != nil {
		t.Fatalf("expected compat provider without api_key to validate, got: %v", err)
	}
}

func TestLoader_ValidationCompatProvider_RequiresBaseURL(t *testing.T) {
	dir := t.TempDir()
	projectYAML := `
model: broken/model
providers:
  broken:
    api_key: key
`
	projectPath := writeFile(t, dir, "project.yaml", projectYAML)

	_, _, err := config.Load(config.LoadOptions{
		GlobalConfigPath:  "-",
		ProjectConfigPath: projectPath,
		Validate:          true,
	})
	if err == nil {
		t.Fatal("expected validation error for compat provider without base_url")
	}
}

func TestLoader_ValidationGemini_RequiresAPIKey(t *testing.T) {
	dir := t.TempDir()
	projectYAML := `
model: gemini/gemini-2.5-flash
providers:
  gemini:
    api_key: ""
`
	projectPath := writeFile(t, dir, "project.yaml", projectYAML)

	_, _, err := config.Load(config.LoadOptions{
		GlobalConfigPath:  "-",
		ProjectConfigPath: projectPath,
		Validate:          true,
	})
	if err == nil {
		t.Fatal("expected validation error for empty gemini api_key")
	}
}
