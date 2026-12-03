package fileopener_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/tui/fileopener"
)

func TestResolvePath_Absolute(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "foo.go")
	got, err := fileopener.ResolvePath(path, t.TempDir())
	if err != nil {
		t.Fatalf("ResolvePath: %v", err)
	}
	if got != path {
		t.Errorf("got %q, want %q", got, path)
	}
}

func TestResolvePath_Relative(t *testing.T) {
	t.Parallel()
	cwd := t.TempDir()
	got, err := fileopener.ResolvePath("internal/chat.go", cwd)
	if err != nil {
		t.Fatalf("ResolvePath: %v", err)
	}
	if want := filepath.Join(cwd, "internal", "chat.go"); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestOpenCommand_CustomTemplate(t *testing.T) {
	t.Parallel()
	cfg := fileopener.Config{Command: "cd {cwd} && cursor --goto {file}:{line}"}
	cwd := t.TempDir()
	cmd, err := cfg.OpenCommand(t.Context(), "main.go", cwd, 42)
	if err != nil {
		t.Fatalf("OpenCommand: %v", err)
	}
	if cmd.Args[0] != "sh" {
		t.Errorf("Path: got %q, want sh", cmd.Path)
	}
	if len(cmd.Args) < 3 {
		t.Fatalf("Args: %v", cmd.Args)
	}
	script := cmd.Args[len(cmd.Args)-1]
	if !strings.Contains(script, "cd '"+cwd+"'") {
		t.Errorf("script missing cwd: %q", script)
	}
	if !strings.Contains(script, "cursor --goto") {
		t.Errorf("script missing cursor: %q", script)
	}
	if !strings.Contains(script, ":42") {
		t.Errorf("script missing line: %q", script)
	}
	if !strings.Contains(script, filepath.Join(cwd, "main.go")) {
		t.Errorf("script missing file path: %q", script)
	}
}

func TestOpenCommand_ConfiguredEditor(t *testing.T) {
	t.Setenv("EDITOR", "vi")
	cfg := fileopener.Config{Editor: "nvim"}
	path := filepath.Join(t.TempDir(), "x.go")
	cmd, err := cfg.OpenCommand(t.Context(), path, "", 1)
	if err != nil {
		t.Fatalf("OpenCommand: %v", err)
	}
	if cmd.Args[0] != "nvim" {
		t.Errorf("Path: got %q, want nvim", cmd.Path)
	}
}

func TestOpenCommand_IgnoresVISUAL(t *testing.T) {
	t.Setenv("EDITOR", "")
	t.Setenv("VISUAL", "helix")
	cfg := fileopener.Config{}
	path := filepath.Join(t.TempDir(), "x.go")
	cmd, err := cfg.OpenCommand(t.Context(), path, "", 1)
	if err != nil {
		t.Fatalf("OpenCommand: %v", err)
	}
	if cmd.Args[0] == "helix" {
		t.Fatal("fileopener must not read VISUAL; that belongs in config.Load")
	}
	if cmd.Args[0] != "vi" {
		t.Errorf("Path: got %q, want vi", cmd.Path)
	}
}

func TestOpenCommand_DefaultEditor(t *testing.T) {
	t.Setenv("EDITOR", "nvim")
	cfg := fileopener.Config{}
	path := filepath.Join(t.TempDir(), "x.go")
	cmd, err := cfg.OpenCommand(t.Context(), path, "", 1)
	if err != nil {
		t.Fatalf("OpenCommand: %v", err)
	}
	if cmd.Args[0] != "nvim" {
		t.Errorf("Path: got %q, want nvim", cmd.Path)
	}
	if len(cmd.Args) != 2 || cmd.Args[1] != path {
		t.Errorf("Args: got %v", cmd.Args)
	}
}

func TestOpenCommand_DefaultEditor_WithLine(t *testing.T) {
	t.Setenv("EDITOR", "vim")
	cfg := fileopener.Config{}
	path := filepath.Join(t.TempDir(), "x.go")
	cmd, err := cfg.OpenCommand(t.Context(), path, "", 10)
	if err != nil {
		t.Fatalf("OpenCommand: %v", err)
	}
	if cmd.Args[0] != "vim" {
		t.Errorf("Path: got %q, want vim", cmd.Path)
	}
	if len(cmd.Args) != 3 || cmd.Args[1] != "+10" || cmd.Args[2] != path {
		t.Errorf("Args: got %v", cmd.Args)
	}
}

func TestOpenCommand_ComplexEditorUsesShell(t *testing.T) {
	t.Setenv("EDITOR", "code --wait")
	cfg := fileopener.Config{}
	path := filepath.Join(t.TempDir(), "x.go")
	cmd, err := cfg.OpenCommand(t.Context(), path, "", 1)
	if err != nil {
		t.Fatalf("OpenCommand: %v", err)
	}
	if cmd.Args[0] != "sh" {
		t.Errorf("Path: got %q, want sh", cmd.Path)
	}
	script := cmd.Args[len(cmd.Args)-1]
	if !strings.Contains(script, "code --wait") {
		t.Errorf("script: got %q", script)
	}
}

func TestOpenCommand_NilContext(t *testing.T) {
	t.Parallel()
	cfg := fileopener.Config{Editor: "vi"}
	//nolint:staticcheck // SA1012: this test is the nil-ctx guard
	_, err := cfg.OpenCommand(nil, "/tmp/x.go", "", 1)
	if err == nil {
		t.Fatal("expected error for nil context")
	}
}
