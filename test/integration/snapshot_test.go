package integration

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/snapshot"
	"github.com/daniilperestoronin/ulmi/internal/snapshot/cas"
)

func TestSnapshot_WriteThenUndo(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name          string
		initial       string
		createInitial bool
		wantRemoved   bool
	}{
		{name: "restores existing file", initial: "before\n", createInitial: true},
		{name: "removes newly created file", wantRemoved: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			workspace := t.TempDir()
			target := filepath.Join(workspace, "state.txt")
			if tt.createInitial {
				if err := os.WriteFile(target, []byte(tt.initial), 0o600); err != nil {
					t.Fatalf("write initial file: %v", err)
				}
			}

			store, err := cas.Open(filepath.Join(t.TempDir(), "snapshots"))
			if err != nil {
				t.Fatalf("open snapshot store: %v", err)
			}
			mgr := snapshot.New(store, snapshot.ManagerConfig{
				WorkspaceRoot: workspace,
				MaxFileSize:   1 << 20,
			})
			t.Cleanup(func() {
				if err := mgr.Close(); err != nil {
					t.Errorf("close snapshot manager: %v", err)
				}
			})

			ctx := snapshot.WithManager(context.Background(), mgr)
			runToolContext(ctx, t, toolsRegistry(), "write", map[string]any{
				"path":    target,
				"content": "after\n",
			})

			history, err := mgr.History(snapshot.ListOptions{})
			if err != nil {
				t.Fatalf("read snapshot history: %v", err)
			}
			if len(history) != 1 {
				t.Fatalf("snapshot history length: want 1, got %d", len(history))
			}
			entry := history[0]
			if entry.Op != snapshot.OpWrite || entry.Path != target {
				t.Errorf("snapshot entry: want write of %q, got %+v", target, entry)
			}
			if entry.ToolMessageID != "call-write" {
				t.Errorf("tool message ID: want %q, got %q", "call-write", entry.ToolMessageID)
			}

			if _, err := mgr.Undo(); err != nil {
				t.Fatalf("undo write: %v", err)
			}
			data, err := os.ReadFile(target)
			if tt.wantRemoved {
				if !os.IsNotExist(err) {
					t.Fatalf("new file after undo: want removed, content=%q error=%v", data, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("read restored file: %v", err)
			}
			if string(data) != tt.initial {
				t.Errorf("restored content: want %q, got %q", tt.initial, data)
			}
		})
	}
}
