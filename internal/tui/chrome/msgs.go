package chrome

import (
	"context"
	"fmt"
	"os"
	"os/exec"

	tea "charm.land/bubbletea/v2"

	"github.com/daniilperestoronin/ulmi/internal/snapshot"
	"github.com/daniilperestoronin/ulmi/internal/tui/fileopener"
)

// CopiedClearMsg resets the "copied" flash after its timeout.
type CopiedClearMsg struct{}

// EditorPrepared is emitted after the $EDITOR scratch file is written.
type EditorPrepared struct {
	TmpPath string
	Editor  string
	Err     error
}

// EditorDone is emitted when $EDITOR exits.
type EditorDone struct {
	Content string
	Err     error
}

// FileOpenDone is emitted when an external editor opened from a file card exits.
type FileOpenDone struct {
	Path string
	Err  error
}

// MCPActionDone signals that an MCP action (reconnect/enable/disable) finished.
type MCPActionDone struct {
	Server string
	Action string
	Err    error
}

// PrepareEditorCmd writes composer content to a scratch file for $EDITOR.
func PrepareEditorCmd(editor, content string) tea.Cmd {
	return func() tea.Msg {
		tmpPath, err := PrepareTempEditor(content)
		if err != nil {
			return EditorPrepared{Err: err}
		}
		return EditorPrepared{TmpPath: tmpPath, Editor: editor}
	}
}

// ExecEditorCmd runs $EDITOR on tmpPath and reads the result.
func ExecEditorCmd(ctx context.Context, editor, tmpPath string) tea.Cmd {
	c := exec.CommandContext(ctx, editor, tmpPath) //nolint:gosec // G204: editor is user-configured; tmpPath is a local scratch file
	return tea.ExecProcess(c, func(execErr error) tea.Msg {
		defer func() { _ = os.Remove(tmpPath) }()
		if execErr != nil {
			return EditorDone{Err: execErr}
		}
		content, readErr := ReadTempEditor(tmpPath)
		if readErr != nil {
			return EditorDone{Err: readErr}
		}
		return EditorDone{Content: content}
	})
}

// UndoDone is emitted when an undo or redo operation completes.
type UndoDone struct {
	Result *snapshot.UndoResult
	IsRedo bool
	Err    error
}

// UndoCmd runs snapshot undo or redo.
func UndoCmd(mgr *snapshot.Manager, redo bool) tea.Cmd {
	return func() tea.Msg {
		var (
			result *snapshot.UndoResult
			err    error
		)
		if redo {
			result, err = mgr.Redo()
		} else {
			result, err = mgr.Undo()
		}
		return UndoDone{Result: result, IsRedo: redo, Err: err}
	}
}

// OpenFileCmd launches an external editor for a file card.
func OpenFileCmd(ctx context.Context, cfg fileopener.Config, path, cwd string, line int) (tea.Cmd, string) {
	cmd, err := cfg.OpenCommand(ctx, path, cwd, line)
	if err != nil {
		return nil, fmt.Sprintf("⚠  open: %v", err)
	}
	fileopener.LogOpen(ctx, fileopener.OpenLog{
		Command: cfg.Command,
		Editor:  fileopener.DefaultEditor(cfg.Editor),
		Path:    path,
		CWD:     cwd,
		Line:    line,
	})
	abs := path
	if resolved, rerr := fileopener.ResolvePath(path, cwd); rerr == nil {
		abs = resolved
	}
	return tea.ExecProcess(cmd, func(execErr error) tea.Msg {
		return FileOpenDone{Path: abs, Err: execErr}
	}), ""
}

// PrepareComposer is $EDITOR for the composer, skipped while streaming.
func PrepareComposer(streaming bool, editor, content string) (tea.Cmd, bool) {
	if streaming {
		return nil, true
	}
	return PrepareEditorCmd(fileopener.DefaultEditor(editor), content), false
}

// OpenPath launches an editor for a file card, skipped while streaming.
func OpenPath(ctx context.Context, streaming bool, cfg fileopener.Config, path, cwd string, line int) (cmd tea.Cmd, notice string, skip bool) {
	if streaming {
		return nil, "", true
	}
	cmd, notice = OpenFileCmd(ctx, cfg, path, cwd, line)
	return cmd, notice, false
}
