// Package fileopener launches an external editor or custom command to open
// workspace files from the TUI.
package fileopener

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

// Config holds the file-opener settings from tui.file_opener.
type Config struct {
	// Command is an optional shell command template.  Supported placeholders:
	//   {file} — absolute path to the file
	//   {cwd}  — ulmi working directory (project root)
	//   {line} — 1-based line number (defaults to 1 when unknown)
	// When empty, Editor (then $EDITOR, then vi) is used.
	Command string
	// Editor is the resolved editor from config (YAML, then $EDITOR / $VISUAL).
	Editor string
}

// DefaultEditor returns configured, then $EDITOR (AGENTS.md exception), then "vi".
// $VISUAL is resolved into Config.Editor by config.Load, not read here.
func DefaultEditor(configured string) string {
	if v := strings.TrimSpace(configured); v != "" {
		return v
	}
	if v := strings.TrimSpace(os.Getenv("EDITOR")); v != "" {
		return v
	}
	return "vi"
}

// OpenLog is the editor command and file location LogOpen records.
type OpenLog struct {
	Command string
	Editor  string
	Path    string
	CWD     string
	Line    int
}

// LogOpen writes a debug line for an external editor or custom open command.
func LogOpen(ctx context.Context, in OpenLog) {
	if in.Command != "" {
		slog.DebugContext(ctx, "open file in editor", "command", in.Command, "path", in.Path, "cwd", in.CWD, "line", in.Line)
		return
	}
	slog.DebugContext(ctx, "open file in editor", "editor", in.Editor, "path", in.Path, "line", in.Line)
}

// ResolvePath returns an absolute path for file, joining cwd when needed.
func ResolvePath(file, cwd string) (string, error) {
	file = strings.TrimSpace(file)
	if file == "" {
		return "", fmt.Errorf("empty file path")
	}
	if filepath.IsAbs(file) {
		return filepath.Clean(file), nil
	}
	if cwd == "" {
		return "", fmt.Errorf("relative path %q requires a working directory", file)
	}
	return filepath.Clean(filepath.Join(cwd, file)), nil
}

// OpenCommand builds the process that opens file at line in an external editor.
// ctx must be non-nil (exec.CommandContext panics on nil). The TUI passes
// App.Context so quit stops the editor; use context.WithoutCancel only when
// the process must outlive the TUI.
// Simple single-binary editors (e.g. "vim", "nvim") are invoked directly via
// exec.Command so Bubble Tea can hand off the TTY cleanly.  Complex $EDITOR
// values and custom templates run through sh -c.
func (c Config) OpenCommand(ctx context.Context, file, cwd string, line int) (*exec.Cmd, error) {
	if ctx == nil {
		return nil, fmt.Errorf("open command: nil context")
	}
	abs, err := ResolvePath(file, cwd)
	if err != nil {
		return nil, err
	}
	if line <= 0 {
		line = 1
	}

	if tmpl := strings.TrimSpace(c.Command); tmpl != "" {
		script := expand(tmpl, abs, cwd, line)
		return exec.CommandContext(ctx, "sh", "-c", script), nil //nolint:gosec // G204: sh is fixed; script is the user-configured opener template
	}

	return execEditorCommand(ctx, DefaultEditor(c.Editor), abs, line), nil
}

func execEditorCommand(ctx context.Context, editor, file string, line int) *exec.Cmd {
	editor = strings.TrimSpace(editor)
	if editor == "" {
		editor = "vi"
	}

	// Shell-style $EDITOR (e.g. "code --wait", "emacsclient -c") needs sh -c.
	if strings.ContainsAny(editor, " \t") {
		arg := shellQuote(file)
		var script string
		if line > 1 {
			script = fmt.Sprintf("%s +%d %s", editor, line, arg)
		} else {
			script = fmt.Sprintf("%s %s", editor, arg)
		}
		return exec.CommandContext(ctx, "sh", "-c", script) //nolint:gosec // G204: $EDITOR script is user-controlled
	}

	args := []string{file}
	if line > 1 {
		args = []string{fmt.Sprintf("+%d", line), file}
	}
	return exec.CommandContext(ctx, editor, args...) //nolint:gosec // G204: editor binary is user-configured; args are the resolved file path
}

func expand(tmpl, file, cwd string, line int) string {
	if strings.TrimSpace(cwd) == "" {
		cwd = "."
	}
	replacer := strings.NewReplacer(
		"{file}", shellQuote(file),
		"{cwd}", shellQuote(cwd),
		"{line}", strconv.Itoa(line),
	)
	return replacer.Replace(tmpl)
}

func shellQuote(s string) string {
	if s == "" {
		return "''"
	}
	return "'" + strings.ReplaceAll(s, "'", `'"'"'`) + "'"
}
