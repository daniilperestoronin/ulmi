package cli_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/cli"
	"github.com/daniilperestoronin/ulmi/internal/config"
	"github.com/daniilperestoronin/ulmi/internal/session"
)

// isolateSessionStore points ULMI_CONFIG and XDG at a temp sqlite file so
// session/tasks commands do not touch the developer's real store.
func isolateSessionStore(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("HOME", dir)

	dbPath := filepath.Join(dir, "sessions.db")
	cfgPath := filepath.Join(dir, "ulmi.yaml")
	content := fmt.Sprintf("sessions:\n  storage: sqlite\n  path: %s\n", dbPath)
	if err := os.WriteFile(cfgPath, []byte(content), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}
	t.Setenv("ULMI_CONFIG", cfgPath)
	return dbPath
}

func TestSessionListCmd_CanceledContext(t *testing.T) {
	dbPath := isolateSessionStore(t)
	store, err := session.OpenContext(t.Context(), config.SessionsConfig{Storage: "sqlite", Path: dbPath})
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	if err := store.Save(t.Context(), &session.Session{Title: "listed", Model: "mock"}); err != nil {
		t.Fatalf("save: %v", err)
	}

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	cmd := cli.NewRootCmd()
	cmd.SetOut(&bytes.Buffer{})
	cmd.SetErr(&bytes.Buffer{})
	cmd.SetArgs([]string{"--trust-project", "session", "list", "--json"})
	err = cmd.ExecuteContext(ctx)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("session list: %v, want context.Canceled", err)
	}
}

func TestTasksListCmd_CanceledContext(t *testing.T) {
	_ = isolateSessionStore(t)

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	cmd := cli.NewRootCmd()
	cmd.SetOut(&bytes.Buffer{})
	cmd.SetErr(&bytes.Buffer{})
	cmd.SetArgs([]string{"--trust-project", "tasks", "list", "--json"})
	err := cmd.ExecuteContext(ctx)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("tasks list: %v, want context.Canceled", err)
	}
}
