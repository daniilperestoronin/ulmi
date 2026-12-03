package config_test

import (
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/config"
)

func TestShellName(t *testing.T) {
	t.Parallel()
	cases := []struct {
		path string
		want string
	}{
		{"", "sh"},
		{"   ", "sh"},
		{"/bin/zsh", "zsh"},
		{"zsh", "zsh"},
		{"/usr/local/bin/bash", "bash"},
		{"/", "sh"},
	}
	for _, tc := range cases {
		t.Run(tc.path, func(t *testing.T) {
			t.Parallel()
			if got := config.ShellName(tc.path); got != tc.want {
				t.Errorf("ShellName(%q) = %q, want %q", tc.path, got, tc.want)
			}
		})
	}
}

func TestFileOpenerConfig_EditorOrDefault(t *testing.T) {
	t.Parallel()
	if got := (config.FileOpenerConfig{}).EditorOrDefault(); got != "vi" {
		t.Errorf("empty editor: got %q, want vi", got)
	}
	if got := (config.FileOpenerConfig{Editor: " nvim "}).EditorOrDefault(); got != "nvim" {
		t.Errorf("configured editor: got %q, want nvim", got)
	}
}

func TestLoad_ResolvesEnvWhenYAMLEmpty(t *testing.T) {
	t.Setenv("EXA_API_KEY", "exa-from-env")
	t.Setenv("SHELL", "/bin/zsh")
	t.Setenv("EDITOR", "")
	t.Setenv("VISUAL", "helix")

	cfg, _, err := config.Load(config.LoadOptions{
		GlobalConfigPath:  "-",
		ProjectConfigPath: "-",
	})
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if cfg.Web.Search.APIKey != "exa-from-env" {
		t.Errorf("APIKey: got %q, want exa-from-env", cfg.Web.Search.APIKey)
	}
	if cfg.Shell != "/bin/zsh" {
		t.Errorf("Shell: got %q, want /bin/zsh", cfg.Shell)
	}
	if cfg.TUI.FileOpener.Editor != "helix" {
		t.Errorf("Editor: got %q, want helix (from VISUAL)", cfg.TUI.FileOpener.Editor)
	}
}

func TestLoad_EditorPrefersEDITOROverVISUAL(t *testing.T) {
	t.Setenv("EDITOR", "nvim")
	t.Setenv("VISUAL", "helix")

	cfg, _, err := config.Load(config.LoadOptions{
		GlobalConfigPath:  "-",
		ProjectConfigPath: "-",
	})
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if cfg.TUI.FileOpener.Editor != "nvim" {
		t.Errorf("Editor: got %q, want nvim", cfg.TUI.FileOpener.Editor)
	}
}

func TestLoad_YAMLWinsOverEnv(t *testing.T) {
	t.Setenv("EXA_API_KEY", "from-env")
	t.Setenv("SHELL", "/bin/zsh")
	t.Setenv("EDITOR", "nvim")
	t.Setenv("VISUAL", "helix")

	dir := t.TempDir()
	path := writeFile(t, dir, "ulmi.yaml", `
shell: /usr/bin/fish
web:
  search:
    api_key: from-yaml
tui:
  file_opener:
    editor: code --wait
`)
	cfg, warns, err := config.Load(config.LoadOptions{
		GlobalConfigPath:  "-",
		ProjectConfigPath: path,
	})
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	for _, w := range warns {
		if w == "unknown field: web" || w == "unknown field: shell" {
			t.Errorf("unexpected warning: %s", w)
		}
	}
	if cfg.Web.Search.APIKey != "from-yaml" {
		t.Errorf("APIKey: got %q, want from-yaml", cfg.Web.Search.APIKey)
	}
	if cfg.Shell != "/usr/bin/fish" {
		t.Errorf("Shell: got %q, want /usr/bin/fish", cfg.Shell)
	}
	if cfg.TUI.FileOpener.Editor != "code --wait" {
		t.Errorf("Editor: got %q, want code --wait", cfg.TUI.FileOpener.Editor)
	}
}

func TestLoad_MergesWebSearch(t *testing.T) {
	dir := t.TempDir()
	path := writeFile(t, dir, "ulmi.yaml", `
web:
  search:
    enabled: false
    api_key: k
    endpoint: http://127.0.0.1:9
  fetch:
    max_bytes: 100
    timeout_seconds: 5
`)
	cfg, _, err := config.Load(config.LoadOptions{
		GlobalConfigPath:  "-",
		ProjectConfigPath: path,
	})
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if cfg.Web.Search.WebSearchEnabled() {
		t.Error("search.enabled: want false")
	}
	if cfg.Web.Search.APIKey != "k" {
		t.Errorf("APIKey: got %q", cfg.Web.Search.APIKey)
	}
	if cfg.Web.Search.Endpoint != "http://127.0.0.1:9" {
		t.Errorf("Endpoint: got %q", cfg.Web.Search.Endpoint)
	}
	if cfg.Web.Fetch.MaxBytes != 100 {
		t.Errorf("MaxBytes: got %d", cfg.Web.Fetch.MaxBytes)
	}
	if cfg.Web.Fetch.TimeoutSeconds != 5 {
		t.Errorf("TimeoutSeconds: got %d", cfg.Web.Fetch.TimeoutSeconds)
	}
}
