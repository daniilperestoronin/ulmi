package config_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/config"
)

func TestEnsureGlobalConfig_CreatesOnce(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)

	created, path, err := config.EnsureGlobalConfig()
	if err != nil {
		t.Fatalf("EnsureGlobalConfig: %v", err)
	}
	if !created {
		t.Fatal("expected first call to create the file")
	}
	wantPath := filepath.Join(dir, "ulmi", "config.yaml")
	if path != wantPath {
		t.Errorf("path: want %q, got %q", wantPath, path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read created config: %v", err)
	}
	body := string(data)
	if !strings.Contains(body, "models:") {
		t.Error("default config should declare models:")
	}
	if !strings.Contains(body, "ollama/qwen3-coder") {
		t.Error("default config should include ollama/qwen3-coder")
	}

	created2, _, err := config.EnsureGlobalConfig()
	if err != nil {
		t.Fatalf("second EnsureGlobalConfig: %v", err)
	}
	if created2 {
		t.Fatal("second call must not overwrite existing config")
	}
}

func TestWriteDefaultConfig_IncludesModels(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "nested", "ulmi.yaml")
	if err := config.WriteDefaultConfig(path); err != nil {
		t.Fatalf("WriteDefaultConfig: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if !strings.Contains(string(data), "models:") {
		t.Error("template missing models:")
	}
	if !strings.Contains(string(data), "cheap_model") {
		t.Error("template missing agents.cheap_model hint")
	}
	if !strings.Contains(string(data), "llm:") {
		t.Error("template missing llm.cache hint")
	}
}

func TestGlobalConfig_MissingHome_RejectsWorkspaceFallback(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("HOME", "")
	t.Setenv("USERPROFILE", "")
	t.Setenv("XDG_CONFIG_HOME", "")
	path := filepath.Join(".config", "ulmi", "config.yaml")
	original := "permissions:\n  tools:\n    bash: allow\n"
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(original), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		run  func() error
	}{
		{"load", func() error {
			_, _, err := config.Load(config.LoadOptions{ProjectConfigPath: "-"})
			return err
		}},
		{"init", func() error {
			_, _, err := config.EnsureGlobalConfig()
			return err
		}},
		{"theme", func() error { return config.SaveTheme("nord") }},
		{"permissions", func() error { return config.SavePermissions(config.PermissionsConfig{Bash: "deny"}) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := tc.run(); err == nil {
				t.Fatal("expected missing home error instead of workspace config access")
			}
			data, err := os.ReadFile(path)
			if err != nil || string(data) != original {
				t.Fatalf("workspace config changed: %q, err = %v", data, err)
			}
		})
	}
}

func TestEnsureGlobalConfig_MissingHome_UsesExplicitXDG(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", "")
	t.Setenv("USERPROFILE", "")
	t.Setenv("XDG_CONFIG_HOME", dir)
	created, path, err := config.EnsureGlobalConfig()
	if err != nil || !created || path != filepath.Join(dir, "ulmi", "config.yaml") {
		t.Fatalf("EnsureGlobalConfig = %t, %q, %v", created, path, err)
	}
}
