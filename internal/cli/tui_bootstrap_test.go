package cli

import (
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/logger"
	"github.com/daniilperestoronin/ulmi/internal/logger/logtest"
	"github.com/daniilperestoronin/ulmi/internal/tool"
)

func TestLoadCustomCommands_ReturnsRegistryWithoutGlobal(t *testing.T) {
	dir := t.TempDir()
	cmdDir := filepath.Join(dir, ".ulmi", "commands")
	if err := os.MkdirAll(cmdDir, 0o755); err != nil {
		t.Fatal(err)
	}
	body := "---\ndescription: Ship it\n---\nShip {{args}}\n"
	if err := os.WriteFile(filepath.Join(cmdDir, "ship.md"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}

	reg := loadCustomCommands(t.Context(), dir)
	if reg == nil {
		t.Fatal("loadCustomCommands must return a registry")
	}
	if _, ok := reg.Parse("/help"); !ok {
		t.Fatal("registry must include builtins")
	}
	c, ok := reg.Custom("ship")
	if !ok || c.Description != "Ship it" {
		t.Fatalf("custom ship = %+v ok=%v", c, ok)
	}
}

func TestMaybeStartLSP_WarnUsesCtxAttrs(t *testing.T) {
	t.Setenv("ULMI_EXPERIMENTAL_LSP", "1")
	buf := logtest.Capture(t)
	ctx := logger.WithAttrs(t.Context(), slog.String(logger.AttrSessionID, "sess-lsp"))
	mgr := maybeStartLSP(ctx, t.TempDir(), tool.NewRegistry())
	if mgr != nil {
		t.Cleanup(func() { mgr.Close(t.Context()) })
	}
	rec := logtest.Find(t, logtest.Records(t, buf), "lsp: no LSP server found for workspace; skipping")
	if rec[logger.AttrSessionID] != "sess-lsp" {
		t.Errorf("session_id = %v, want sess-lsp", rec[logger.AttrSessionID])
	}
}

func TestLoadCustomCommands_InfoUsesCtxAttrs(t *testing.T) {
	dir := t.TempDir()
	cmdDir := filepath.Join(dir, ".ulmi", "commands")
	if err := os.MkdirAll(cmdDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cmdDir, "ship.md"), []byte("---\ndescription: x\n---\nHi\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	buf := logtest.Capture(t)
	ctx := logger.WithAttrs(t.Context(), slog.String(logger.AttrSessionID, "sess-cmd"))
	_ = loadCustomCommands(ctx, dir)
	rec := logtest.Find(t, logtest.Records(t, buf), "custom slash commands loaded")
	if rec[logger.AttrSessionID] != "sess-cmd" {
		t.Errorf("session_id = %v, want sess-cmd", rec[logger.AttrSessionID])
	}
}
