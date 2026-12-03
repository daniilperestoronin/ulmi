package cli_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestConfigInitCmd_CreatesFile(t *testing.T) {
	dir := t.TempDir()
	output := filepath.Join(dir, "ulmi.yaml")

	stdout, _, err := runCmd(t, "config", "init", "--output", output)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	data, readErr := os.ReadFile(output)
	if readErr != nil {
		t.Fatalf("file not created: %v", readErr)
	}
	if !strings.Contains(string(data), "model:") {
		t.Error("expected 'model:' in generated config")
	}
	if !strings.Contains(stdout, "Created") {
		t.Errorf("expected 'Created' in stdout, got %q", stdout)
	}
}

func TestConfigInitCmd_FailsIfExists(t *testing.T) {
	dir := t.TempDir()
	output := filepath.Join(dir, "ulmi.yaml")
	if err := os.WriteFile(output, []byte("model: ollama/qwen3\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	_, _, err := runCmd(t, "config", "init", "--output", output)
	if err == nil {
		t.Fatal("expected error when file already exists")
	}
	if !strings.Contains(err.Error(), "already exists") {
		t.Errorf("expected 'already exists' in error, got %q", err.Error())
	}
}

func TestConfigValidateCmd_ValidConfig(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "ulmi.yaml")
	if err := os.WriteFile(cfgPath, []byte("model: ollama/qwen3\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	stdout, _, err := runCmd(t, "config", "validate", "--file", cfgPath)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(stdout, "valid") {
		t.Errorf("expected 'valid' in stdout, got %q", stdout)
	}
}

func TestConfigValidateCmd_InvalidConfig(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "ulmi.yaml")
	if err := os.WriteFile(cfgPath, []byte("model: anthropic/claude-sonnet-4-5\nproviders:\n  anthropic:\n    api_key: \"\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	_, _, err := runCmd(t, "config", "validate", "--file", cfgPath)
	if err == nil {
		t.Fatal("expected validation error, got nil")
	}
}

func TestConfigValidateCmd_UnknownFieldWarning(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "ulmi.yaml")
	if err := os.WriteFile(cfgPath, []byte("model: ollama/qwen3\nfuture_thing: yes\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	_, stderr, err := runCmd(t, "config", "validate", "--file", cfgPath)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(stderr, "warning") {
		t.Errorf("expected warning in stderr, got %q", stderr)
	}
}
