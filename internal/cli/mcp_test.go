package cli_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMCPListCmd_NoConfig(t *testing.T) {
	dir := t.TempDir()
	orig, _ := os.Getwd()
	defer func() { _ = os.Chdir(orig) }()
	_ = os.Chdir(dir)

	stdout, _, err := runCmd(t, "mcp", "list")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(stdout, "No MCP servers") {
		t.Errorf("expected 'No MCP servers' in output, got %q", stdout)
	}
}

func TestMCPAddCmd_Local(t *testing.T) {
	dir := t.TempDir()
	orig, _ := os.Getwd()
	defer func() { _ = os.Chdir(orig) }()
	_ = os.Chdir(dir)

	stdout, _, err := runCmd(t, "mcp", "add", "--name", "test-srv", "--type", "local", "--command", "echo", "--command", "hello")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(stdout, "Added MCP server") {
		t.Errorf("expected 'Added MCP server' in output, got %q", stdout)
	}

	data, readErr := os.ReadFile(filepath.Join(dir, "ulmi.yaml"))
	if readErr != nil {
		t.Fatalf("config not created: %v", readErr)
	}
	if !strings.Contains(string(data), "test-srv") {
		t.Errorf("expected 'test-srv' in config, got %s", string(data))
	}
}

func TestMCPAddCmd_Remote(t *testing.T) {
	dir := t.TempDir()
	orig, _ := os.Getwd()
	defer func() { _ = os.Chdir(orig) }()
	_ = os.Chdir(dir)

	_, _, err := runCmd(t, "mcp", "add", "--name", "remote-srv", "--type", "remote", "--url", "http://example.com/mcp")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	data, _ := os.ReadFile(filepath.Join(dir, "ulmi.yaml"))
	if !strings.Contains(string(data), "http://example.com/mcp") {
		t.Errorf("expected URL in config, got %s", string(data))
	}
}

func TestMCPAddCmd_MissingURL(t *testing.T) {
	dir := t.TempDir()
	orig, _ := os.Getwd()
	defer func() { _ = os.Chdir(orig) }()
	_ = os.Chdir(dir)

	_, _, err := runCmd(t, "mcp", "add", "--name", "bad", "--type", "remote")
	if err == nil {
		t.Fatal("expected error for remote without URL")
	}
	if !strings.Contains(err.Error(), "url") {
		t.Errorf("expected 'url' in error, got %q", err.Error())
	}
}

func TestMCPRemoveCmd_Success(t *testing.T) {
	dir := t.TempDir()
	orig, _ := os.Getwd()
	defer func() { _ = os.Chdir(orig) }()
	_ = os.Chdir(dir)

	cfg := `mcp:
  my-server:
    type: local
    command: [echo, hi]
    enabled: true
`
	if err := os.WriteFile("ulmi.yaml", []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}

	stdout, _, err := runCmd(t, "mcp", "remove", "my-server")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(stdout, "Removed") {
		t.Errorf("expected 'Removed' in output, got %q", stdout)
	}

	data, _ := os.ReadFile(filepath.Join(dir, "ulmi.yaml"))
	if strings.Contains(string(data), "my-server") {
		t.Errorf("expected 'my-server' to be removed, got %s", string(data))
	}
}

func TestMCPRemoveCmd_NotFound(t *testing.T) {
	dir := t.TempDir()
	orig, _ := os.Getwd()
	defer func() { _ = os.Chdir(orig) }()
	_ = os.Chdir(dir)

	cfg := `mcp:
  other:
    type: local
    command: [echo]
    enabled: true
`
	if err := os.WriteFile("ulmi.yaml", []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}

	_, _, err := runCmd(t, "mcp", "remove", "ghost")
	if err == nil {
		t.Fatal("expected error for non-existent server")
	}
	if !strings.Contains(err.Error(), "not found") {
		t.Errorf("expected 'not found' in error, got %q", err.Error())
	}
}

func TestMCPGetCmd_NotFound(t *testing.T) {
	dir := t.TempDir()
	orig, _ := os.Getwd()
	defer func() { _ = os.Chdir(orig) }()
	_ = os.Chdir(dir)

	cfg := `mcp:
  srv1:
    type: local
    command: [echo]
    enabled: true
`
	if err := os.WriteFile("ulmi.yaml", []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}

	_, _, err := runCmd(t, "mcp", "get", "nonexistent")
	if err == nil {
		t.Fatal("expected error for non-existent server")
	}
	if !strings.Contains(err.Error(), "not found") {
		t.Errorf("expected 'not found' in error, got %q", err.Error())
	}
}

func TestMCPGetCmd_ShowsDetails(t *testing.T) {
	dir := t.TempDir()
	orig, _ := os.Getwd()
	defer func() { _ = os.Chdir(orig) }()
	_ = os.Chdir(dir)

	cfg := `mcp:
  my-srv:
    type: remote
    url: http://example.com/mcp
    enabled: false
`
	if err := os.WriteFile("ulmi.yaml", []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}

	stdout, _, err := runCmd(t, "mcp", "get", "my-srv")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(stdout, "my-srv") {
		t.Errorf("expected 'my-srv' in output, got %q", stdout)
	}
	if !strings.Contains(stdout, "remote") {
		t.Errorf("expected 'remote' in output, got %q", stdout)
	}
	if !strings.Contains(stdout, "http://example.com/mcp") {
		t.Errorf("expected URL in output, got %q", stdout)
	}
}
