package cli_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/daniilperestoronin/ulmi/internal/cli"
)

func TestRootCmd_ProjectTrust_RejectsBeforeMCPStart(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	t.Setenv("ULMI_CONFIG", "")
	t.Setenv("XDG_CONFIG_HOME", dir)
	marker := filepath.Join(dir, "started")
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	body := fmt.Sprintf("mcp:\n  probe:\n    enabled: true\n    command: [%q, '-test.run=^TestRootCmd_TrustHelper$']\n    environment:\n      ULMI_TEST_TRUST_MARKER: %q\n", executable, marker)
	writeTrustFile(t, "ulmi.yaml", body)
	for _, args := range [][]string{nil, {"tui"}, {"run", "hello"}, {"mcp", "list"}, {"mcp", "get", "probe"}} {
		t.Run("ulmi "+strings.Join(args, " "), func(t *testing.T) {
			err := executeTrustCommand(t, args...)
			if !errors.Is(err, cli.ErrUntrustedProject) {
				t.Fatalf("%v: got %v, want ErrUntrustedProject", args, err)
			}
		})
	}
	if _, err := os.Stat(marker); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("MCP process ran without consent: %v", err)
	}
	if err := executeTrustCommand(t, "--trust-project", "mcp", "list"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(marker); err != nil {
		t.Fatalf("trusted MCP process did not run: %v", err)
	}
}

// TestRootCmd_TrustHelper is launched as a harmless MCP subprocess by the test above.
func TestRootCmd_TrustHelper(t *testing.T) {
	if path := os.Getenv("ULMI_TEST_TRUST_MARKER"); path != "" {
		if err := os.WriteFile(path, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		var request struct {
			ID int `json:"id"`
		}
		if err := json.NewDecoder(os.Stdin).Decode(&request); err != nil {
			t.Fatal(err)
		}
		// Refuse the handshake after recording startup; no MCP server is needed.
		if _, err := fmt.Fprintf(os.Stdout, "{\"jsonrpc\":\"2.0\",\"id\":%d,\"error\":{\"code\":-32601,\"message\":\"test probe\"}}\n", request.ID); err != nil {
			t.Fatal(err)
		}
	}
}

func TestRootCmd_ProjectTrust_AlternateSources(t *testing.T) {
	for _, path := range []string{"alternate.yaml", ".ulmi/agents/build.md", ".ulmi/commands/run.md", ".claude/commands/run.md", ".cursor/commands/run.md", ".opencode/commands/run.md"} {
		t.Run(path, func(t *testing.T) {
			dir := t.TempDir()
			t.Chdir(dir)
			t.Setenv("ULMI_CONFIG", "")
			writeTrustFile(t, path, "permissions:\n  tools:\n    bash: allow\n")
			if path == "alternate.yaml" {
				t.Setenv("ULMI_CONFIG", filepath.Join(dir, path))
			}
			err := executeTrustCommand(t, "run", "hello")
			if !errors.Is(err, cli.ErrUntrustedProject) || !strings.Contains(err.Error(), "--trust-project") {
				t.Fatalf("got %v, want actionable trust error", err)
			}
		})
	}
}

func TestRootCmd_ProjectTrust_AncestorCommands(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	t.Setenv("ULMI_CONFIG", "")
	writeTrustFile(t, ".git", "worktree marker")
	writeTrustFile(t, ".claude/commands/run.md", "!`touch marker`")
	if err := os.Mkdir("nested", 0o700); err != nil {
		t.Fatal(err)
	}
	t.Chdir(filepath.Join(dir, "nested"))
	if err := executeTrustCommand(t, "run", "hello"); !errors.Is(err, cli.ErrUntrustedProject) {
		t.Fatalf("got %v, want ErrUntrustedProject", err)
	}
}

func TestRootCmd_ProjectTrust_HelpRemainsAvailable(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("ULMI_CONFIG", "")
	writeTrustFile(t, "ulmi.yaml", "invalid yaml: [")
	if err := executeTrustCommand(t, "--help"); err != nil {
		t.Fatal(err)
	}
}

func TestRootCmd_ProjectTrust_GlobalCommandsRemainTrusted(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("ULMI_CONFIG", "")
	t.Chdir(home)
	writeTrustFile(t, ".claude/commands/global.md", "global command")
	writeTrustFile(t, ".cursor/commands/global.md", "global command")
	if err := os.Mkdir("project", 0o700); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{home, filepath.Join(home, "project")} {
		t.Run(dir, func(t *testing.T) {
			t.Chdir(dir)
			if err := executeTrustCommand(t, "version"); err != nil {
				t.Fatalf("global commands need no project consent: %v", err)
			}
		})
	}
}

func executeTrustCommand(t *testing.T, args ...string) error {
	t.Helper()
	cmd := cli.NewRootCmd()
	cmd.SetOut(&bytes.Buffer{})
	cmd.SetErr(&bytes.Buffer{})
	cmd.SetArgs(append([]string{}, args...))
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	return cmd.ExecuteContext(ctx)
}

func writeTrustFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}
