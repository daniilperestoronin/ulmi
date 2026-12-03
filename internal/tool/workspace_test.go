package tool_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/tool"
)

func TestConfinePath(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	ctx := tool.WithWorkspace(context.Background(), root)
	outside := filepath.Join(t.TempDir(), "secret.txt")

	tests := []struct {
		name    string
		path    string
		want    string
		wantErr error
	}{
		{
			name: "relative joins workspace",
			path: "foo/bar",
			want: filepath.Join(root, "foo", "bar"),
		},
		{
			name:    "parent escape rejected",
			path:    "../outside",
			wantErr: tool.ErrOutsideWorkspace,
		},
		{
			name: "absolute inside workspace",
			path: filepath.Join(root, "nested", "file.txt"),
			want: filepath.Join(root, "nested", "file.txt"),
		},
		{
			name:    "absolute outside workspace",
			path:    outside,
			wantErr: tool.ErrOutsideWorkspace,
		},
		{
			name: "workspace root accepted",
			path: root,
			want: root,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := tool.ConfinePath(ctx, tt.path)
			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("ConfinePath(%q) err = %v; want %v", tt.path, err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("ConfinePath(%q): %v", tt.path, err)
			}
			if got != tt.want {
				t.Fatalf("ConfinePath(%q) = %q; want %q", tt.path, got, tt.want)
			}
		})
	}
}

func TestConfinePath_EmptyPathRejected(t *testing.T) {
	t.Parallel()

	ctx := tool.WithWorkspace(context.Background(), t.TempDir())
	if _, err := tool.ConfinePath(ctx, ""); err == nil {
		t.Fatal("expected error for empty path")
	}
}

func TestConfinePath_SiblingPrefixNotConfused(t *testing.T) {
	t.Parallel()

	parent := t.TempDir()
	root := filepath.Join(parent, "foo")
	if err := os.Mkdir(root, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	sibling := filepath.Join(parent, "foobar", "x")
	ctx := tool.WithWorkspace(context.Background(), root)

	_, err := tool.ConfinePath(ctx, sibling)
	if !errors.Is(err, tool.ErrOutsideWorkspace) {
		t.Fatalf("ConfinePath(sibling prefix) err = %v; want ErrOutsideWorkspace", err)
	}
}

func TestConfinePath_SymlinkEscapesWorkspace(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	outsideDir := t.TempDir()
	outsideFile := filepath.Join(outsideDir, "secret.txt")
	if err := os.WriteFile(outsideFile, []byte("secret"), 0o644); err != nil {
		t.Fatalf("write outside: %v", err)
	}
	link := filepath.Join(root, "escape")
	if err := os.Symlink(outsideFile, link); err != nil {
		t.Skipf("symlink: %v", err)
	}

	ctx := tool.WithWorkspace(context.Background(), root)
	_, err := tool.ConfinePath(ctx, link)
	if !errors.Is(err, tool.ErrOutsideWorkspace) {
		t.Fatalf("ConfinePath(escaping symlink) err = %v; want ErrOutsideWorkspace", err)
	}
}

func TestConfinePath_SymlinkInsideWorkspace(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	target := filepath.Join(root, "real.txt")
	if err := os.WriteFile(target, []byte("ok"), 0o644); err != nil {
		t.Fatalf("write target: %v", err)
	}
	link := filepath.Join(root, "alias.txt")
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlink: %v", err)
	}

	ctx := tool.WithWorkspace(context.Background(), root)
	got, err := tool.ConfinePath(ctx, link)
	if err != nil {
		t.Fatalf("ConfinePath(internal symlink): %v", err)
	}
	if got != link {
		t.Fatalf("ConfinePath() = %q; want lexical %q", got, link)
	}
}

func TestConfinePath_DirSymlinkEscapesWorkspace(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	outside := t.TempDir()
	link := filepath.Join(root, "out")
	if err := os.Symlink(outside, link); err != nil {
		t.Skipf("symlink: %v", err)
	}

	ctx := tool.WithWorkspace(context.Background(), root)
	_, err := tool.ConfinePath(ctx, filepath.Join(link, "new.txt"))
	if !errors.Is(err, tool.ErrOutsideWorkspace) {
		t.Fatalf("ConfinePath(dir symlink escape) err = %v; want ErrOutsideWorkspace", err)
	}
}

func TestResolvePath_AbsoluteUnchanged(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "foo")
	got := tool.ResolvePath(t.Context(), path)
	if got != path {
		t.Fatalf("ResolvePath() = %q; want %q", got, path)
	}
}
