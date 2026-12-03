package tui

import (
	"context"
	"errors"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/config"
	"github.com/daniilperestoronin/ulmi/internal/diff"
	"github.com/daniilperestoronin/ulmi/internal/prompthistory"
	"github.com/daniilperestoronin/ulmi/internal/session"
)

func TestApp_Context_CancelStopsPromptListAndDiffGit(t *testing.T) {
	t.Parallel()
	app := New(streamBufMockProvider{}, "ollama/qwen3", nil)

	ph, err := prompthistory.OpenContext(t.Context(), config.PromptHistoryConfig{
		Storage: "sqlite",
		Path:    filepath.Join(t.TempDir(), "prompt-history.db"),
	})
	if err != nil {
		t.Fatalf("prompt history: %v", err)
	}
	t.Cleanup(func() { _ = ph.Close() })
	app = applyOpt(app, WithPromptHistory(ph, config.PromptHistoryConfig{}))

	sess, err := session.OpenContext(t.Context(), config.SessionsConfig{
		Storage: "sqlite",
		Path:    filepath.Join(t.TempDir(), "sessions.db"),
	})
	if err != nil {
		t.Fatalf("session store: %v", err)
	}
	t.Cleanup(func() { _ = sess.Close() })
	app = applyOpt(app, WithSessionStore(sess))

	cancelLifetime(app)
	ctx := app.Context()

	_, err = ph.List(ctx, prompthistory.ListOptions{})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("prompt List: %v", err)
	}

	_, err = sess.List(ctx, session.ListOptions{})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("session List: %v", err)
	}

	if _, lookErr := exec.LookPath("git"); lookErr != nil {
		t.Skip("git not on PATH")
	}
	gp := &diff.GitProvider{Root: t.TempDir()}
	_, err = gp.WorkingTreeChanges(ctx)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("WorkingTreeChanges: %v", err)
	}
}
