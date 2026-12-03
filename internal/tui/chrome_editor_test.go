package tui

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/tui/chrome"
)

func TestWriteTempEditorFile_FlushesContent(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "scratch.md")
	f, err := os.Create(path)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	const body = "hello from editor"
	if err := chrome.WriteTempEditorFile(f, body); err != nil {
		t.Fatalf("WriteTempEditorFile: %v", err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if string(got) != body {
		t.Fatalf("got %q, want %q", got, body)
	}
}

func TestWriteTempEditorFile_EmptyContent(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "empty.md")
	f, err := os.Create(path)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if err := chrome.WriteTempEditorFile(f, ""); err != nil {
		t.Fatalf("WriteTempEditorFile: %v", err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("got %q, want empty", got)
	}
}

func TestPrepareExternalEditorCmd_WritesSnapshot(t *testing.T) {
	t.Parallel()
	cmd := chrome.PrepareEditorCmd("vim", "draft body")
	msg := cmd()
	got, ok := msg.(chrome.EditorPrepared)
	if !ok {
		t.Fatalf("got %T, want chrome.EditorPrepared", msg)
	}
	if got.Err != nil {
		t.Fatalf("prepare: %v", got.Err)
	}
	t.Cleanup(func() { _ = os.Remove(got.TmpPath) })
	if got.Editor != "vim" {
		t.Fatalf("editor = %q, want vim", got.Editor)
	}
	body, err := os.ReadFile(got.TmpPath)
	if err != nil {
		t.Fatalf("read scratch: %v", err)
	}
	if string(body) != "draft body" {
		t.Fatalf("scratch %q, want draft body", body)
	}
}

func TestHandleEditorPrepared_ErrorIsChatMessage(t *testing.T) {
	t.Parallel()
	app := New(streamBufMockProvider{}, "ollama/qwen3", nil)
	got, cmd := handleEditorPrepared(app, editorPreparedMsg{Err: errors.New("disk full")})
	if cmd != nil {
		t.Fatal("error path must not start the editor")
	}
	a, ok := got.(App)
	if !ok {
		t.Fatalf("got %T, want App", got)
	}
	var body string
	for _, m := range a.chat.Messages() {
		body += m.Content
	}
	if !strings.Contains(body, "disk full") {
		t.Fatalf("chat missing editor error: %q", body)
	}
}

func TestUpdateThemeEditor_EditorPreparedError(t *testing.T) {
	t.Parallel()
	app := New(streamBufMockProvider{}, "ollama/qwen3", nil)
	got, cmd, ok := updateThemeEditor(app, editorPreparedMsg{Err: errors.New("no space")})
	if !ok {
		t.Fatal("updateThemeEditor must claim editorPreparedMsg")
	}
	if cmd != nil {
		t.Fatal("error path must not start the editor")
	}
	a, isApp := got.(App)
	if !isApp {
		t.Fatalf("got %T, want App", got)
	}
	var body string
	for _, m := range a.chat.Messages() {
		body += m.Content
	}
	if !strings.Contains(body, "no space") {
		t.Fatalf("chat missing editor error: %q", body)
	}
}

func TestHandleExternalEditor_StreamingNoCmd(t *testing.T) {
	t.Parallel()
	app := New(streamBufMockProvider{}, "ollama/qwen3", nil)
	app.turn.Stream.Streaming = true
	_, cmd := handleExternalEditor(app)
	if cmd != nil {
		t.Fatal("must not open editor while streaming")
	}
}

func TestHandleExternalEditor_ReturnsPrepareCmd(t *testing.T) {
	t.Parallel()
	app := New(streamBufMockProvider{}, "ollama/qwen3", nil)
	app.input.SetValue("from composer")
	_, cmd := handleExternalEditor(app)
	if cmd == nil {
		t.Fatal("want prepare cmd")
	}
	msg := cmd()
	got, ok := msg.(editorPreparedMsg)
	if !ok {
		t.Fatalf("got %T, want editorPreparedMsg", msg)
	}
	if got.Err != nil {
		t.Fatalf("prepare: %v", got.Err)
	}
	t.Cleanup(func() { _ = os.Remove(got.TmpPath) })
	body, err := os.ReadFile(got.TmpPath)
	if err != nil {
		t.Fatalf("read scratch: %v", err)
	}
	if string(body) != "from composer" {
		t.Fatalf("scratch %q, want from composer", body)
	}
}
