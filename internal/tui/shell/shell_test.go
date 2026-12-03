package shell_test

import (
	"strings"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/tui/shell"
)

func TestIsShell(t *testing.T) {
	t.Parallel()
	tests := []struct {
		text string
		want bool
	}{
		{"! git status", true},
		{"!git status", true},
		{"  ! ls", true},
		{"!", true},
		{"hello", false},
		{"/help", false},
		{"not ! here", false},
	}
	for _, tt := range tests {
		t.Run(tt.text, func(t *testing.T) {
			t.Parallel()
			if got := shell.IsShell(tt.text); got != tt.want {
				t.Errorf("IsShell(%q) = %v, want %v", tt.text, got, tt.want)
			}
		})
	}
}

func TestParse(t *testing.T) {
	t.Parallel()
	tests := []struct {
		text    string
		wantCmd string
		wantOK  bool
	}{
		{"! git status", "git status", true},
		{"!git status", "git status", true},
		{"  !  ls -la", "ls -la", true},
		{"!", "", true},
		{"! ", "", true},
		{"hello", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.text, func(t *testing.T) {
			t.Parallel()
			cmd, ok := shell.Parse(tt.text)
			if ok != tt.wantOK {
				t.Fatalf("Parse(%q) ok = %v, want %v", tt.text, ok, tt.wantOK)
			}
			if cmd != tt.wantCmd {
				t.Errorf("Parse(%q) cmd = %q, want %q", tt.text, cmd, tt.wantCmd)
			}
		})
	}
}

func TestIsBareShell(t *testing.T) {
	t.Parallel()
	if !shell.IsBareShell("!") {
		t.Error("expected bare shell for '!'")
	}
	if shell.IsBareShell("! ls") {
		t.Error("expected not bare shell for '! ls'")
	}
}

func TestParseHistoryEntry(t *testing.T) {
	t.Parallel()
	entry := shell.FormatHistoryEntry("echo hi", "hi\n", 0, false)
	got, ok := shell.ParseHistoryEntry(entry)
	if !ok {
		t.Fatal("ParseHistoryEntry returned false")
	}
	if got.Command != "echo hi" {
		t.Errorf("Command = %q, want %q", got.Command, "echo hi")
	}
	if got.Output != "hi\n" {
		t.Errorf("Output = %q, want %q", got.Output, "hi\n")
	}
	if got.ExitCode != 0 {
		t.Errorf("ExitCode = %d, want 0", got.ExitCode)
	}
	if got.IsError {
		t.Error("IsError should be false")
	}
}

func TestFormatHistoryEntry(t *testing.T) {
	t.Parallel()
	entry := shell.FormatHistoryEntry("echo hi", "hi\n", 0, false)
	for _, want := range []string{"<user_shell>", "Command: echo hi", "Exit code: 0", "hi", "</user_shell>"} {
		if !strings.Contains(entry, want) {
			t.Errorf("FormatHistoryEntry missing %q in:\n%s", want, entry)
		}
	}
}

func TestTruncateOutput(t *testing.T) {
	t.Parallel()
	input := strings.Join([]string{"1", "2", "3", "4", "5"}, "\n")
	got := shell.TruncateOutput(input, 2)
	if !strings.Contains(got, "3 lines truncated") {
		t.Errorf("expected truncation marker, got %q", got)
	}
	if !strings.HasSuffix(got, "4\n5") {
		t.Errorf("expected tail lines preserved, got %q", got)
	}
	if shell.TruncateOutput("one line", 5) != "one line" {
		t.Error("short output should be unchanged")
	}
}

func TestTruncateOutput_ZeroDisables(t *testing.T) {
	t.Parallel()
	input := strings.Join([]string{"1", "2", "3", "4", "5"}, "\n")
	if got := shell.TruncateOutput(input, 0); got != input {
		t.Errorf("maxLines=0 should preserve output, got %q", got)
	}
}
