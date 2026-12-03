package ops_test

import (
	"bytes"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/tui/ui/ops"
)

func TestShellTitle_SourceAndTruncation(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		item ops.ShellItem
		max  int
		want string
	}{
		{
			name: "user with shell and command",
			item: ops.ShellItem{Shell: "zsh", Command: "sleep 60", Source: ops.ShellSourceUser},
			want: "! zsh · sleep 60",
		},
		{
			name: "agent command only",
			item: ops.ShellItem{Command: "go test ./...", Source: ops.ShellSourceAgent},
			want: "bash go test ./...",
		},
		{
			name: "truncates command",
			item: ops.ShellItem{Shell: "zsh", Command: "abcdefghij", Source: ops.ShellSourceUser},
			max:  5,
			want: "! zsh · abcd…",
		},
		{
			name: "shell only",
			item: ops.ShellItem{Shell: "bash"},
			want: "bash bash",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := ops.ShellTitle(tc.item, tc.max); got != tc.want {
				t.Fatalf("got %q want %q", got, tc.want)
			}
		})
	}
}

func TestShellRecentOutputLines_TrailingNonEmpty(t *testing.T) {
	t.Parallel()
	item := ops.ShellItem{Output: "a\n\nb\r\nc\n"}
	got := ops.ShellRecentOutputLines(item, 2)
	if len(got) != 2 || got[0] != "b" || got[1] != "c" {
		t.Fatalf("got %#v", got)
	}
	if ops.ShellRecentOutputLines(item, 0) != nil {
		t.Fatal("n<=0 must be nil")
	}
	if ops.ShellRecentOutputLines(ops.ShellItem{}, 3) != nil {
		t.Fatal("empty output must be nil")
	}
}

func TestEncodePtyKey_KnownAndIgnored(t *testing.T) {
	t.Parallel()
	if !bytes.Equal(ops.EncodePtyKey("ctrl+c"), []byte{0x03}) {
		t.Fatal("ctrl+c")
	}
	if !bytes.Equal(ops.EncodePtyKey("enter"), []byte{'\n'}) {
		t.Fatal("enter")
	}
	if !bytes.Equal(ops.EncodePtyKey("a"), []byte("a")) {
		t.Fatal("printable")
	}
	if ops.EncodePtyKey("f1") != nil {
		t.Fatal("unknown multi-rune keys must be ignored")
	}
}
