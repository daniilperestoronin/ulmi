package ops_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/theme"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/daniilperestoronin/ulmi/internal/diff"
	"github.com/daniilperestoronin/ulmi/internal/tui/syntax"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/ops"
)

func TestDiffModel_switchSourceEmitsMessage(t *testing.T) {
	t.Parallel()

	data := diff.ViewerData{
		Sources: []diff.Source{
			{Kind: diff.SourceGit, Label: "Git"},
			{Kind: diff.SourceTurn, Turn: 1, Label: "Turn 1"},
		},
		SourceIndex: 0,
		Files:       []diff.FileChange{{Path: "a.go", Diff: "@@\n-old\n+new"}},
	}
	m := ops.NewDiffModel(data, "/tmp")
	m.SetSize(100, 40)

	_, cmd := m.Update(tea.KeyPressMsg{Text: "right"})
	if cmd == nil {
		t.Fatal("expected source change command")
	}
	msg := cmd()
	changed, ok := msg.(ops.DiffSourceChangedMsg)
	if !ok || changed.SourceIndex != 1 {
		t.Fatalf("msg = %#v", msg)
	}
}

func TestDiffModel_nextFileWraps(t *testing.T) {
	t.Parallel()

	data := diff.ViewerData{
		Sources:     []diff.Source{{Kind: diff.SourceGit, Label: "Git"}},
		SourceIndex: 0,
		Files: []diff.FileChange{
			{Path: "a.go"},
			{Path: "b.go"},
		},
	}
	m := ops.NewDiffModel(data, "/tmp")
	m.SetSize(100, 40)

	m, _ = m.Update(tea.KeyPressMsg{Text: "down"})
	if m.Data().FileIndex != 1 {
		t.Fatalf("file index = %d; want 1", m.Data().FileIndex)
	}
}

func TestDiffModel_jScrollsDiffContent(t *testing.T) {
	t.Parallel()

	var diffLines strings.Builder
	for i := 0; i < 50; i++ {
		diffLines.WriteString("+line\n")
	}
	data := diff.ViewerData{
		Sources:     []diff.Source{{Kind: diff.SourceGit, Label: "Git"}},
		SourceIndex: 0,
		Files:       []diff.FileChange{{Path: "big.go", Diff: diffLines.String()}},
	}
	m := ops.NewDiffModel(data, "/tmp")
	m.SetSize(100, 40)

	m, _ = m.Update(tea.KeyPressMsg{Text: "j"})
	view := m.View(theme.CatppuccinMocha)
	if !strings.Contains(view, "lines 2-") {
		t.Fatalf("expected scroll position after j; view snippet:\n%s", view[:min(400, len(view))])
	}
}

func TestDiffModel_kDoesNotChangeFile(t *testing.T) {
	t.Parallel()

	data := diff.ViewerData{
		Sources:     []diff.Source{{Kind: diff.SourceGit, Label: "Git"}},
		SourceIndex: 0,
		Files: []diff.FileChange{
			{Path: "a.go", Diff: "+a\n"},
			{Path: "b.go", Diff: "+b\n"},
		},
	}
	m := ops.NewDiffModel(data, "/tmp")
	m.SetSize(100, 40)

	m, _ = m.Update(tea.KeyPressMsg{Text: "k"})
	if m.Data().FileIndex != 0 {
		t.Fatalf("file index = %d; want 0 (k should scroll, not change file)", m.Data().FileIndex)
	}
}

func TestDiffModel_SyntaxHighlight(t *testing.T) {
	t.Parallel()
	syntax.ResetStyleCache()

	diffText := "--- server.py\n+++ server.py\n" +
		"@@ -1,3 +1,4 @@\n" +
		"-def old():\n" +
		"+def new():\n" +
		"+    return True\n" +
		" context\n"
	data := diff.ViewerData{
		Sources:     []diff.Source{{Kind: diff.SourceGit, Label: "Git"}},
		SourceIndex: 0,
		Files:       []diff.FileChange{{Path: "server.py", Diff: diffText, Additions: 2, Deletions: 1}},
	}
	m := ops.NewDiffModel(data, "/tmp")
	m.SetSize(120, 40)
	v := m.View(theme.CatppuccinMocha)
	plain := ansi.Strip(v)
	if !strings.Contains(plain, "def new") {
		t.Fatalf("expected diff content, got: %q", plain[:min(500, len(plain))])
	}
	if v == plain {
		t.Fatal("expected syntax highlighting ANSI codes in diff overlay")
	}
	if !strings.Contains(v, "\x1b[38;") {
		t.Fatal("expected foreground color codes from chroma")
	}
}

func TestDiffModel_SyntaxHighlightLargeDiff(t *testing.T) {
	t.Parallel()
	syntax.ResetStyleCache()

	var b strings.Builder
	b.WriteString("@@ -1,1 +1,201 @@\n")
	for i := 0; i < 100; i++ {
		fmt.Fprintf(&b, "+    def handler_%d(self):\n", i)
		fmt.Fprintf(&b, "+        return %d\n", i)
	}
	data := diff.ViewerData{
		Sources: []diff.Source{{Kind: diff.SourceGit, Label: "Git"}},
		Files:   []diff.FileChange{{Path: "server.py", Diff: b.String(), Additions: 200}},
	}
	m := ops.NewDiffModel(data, "/tmp")
	m.SetSize(120, 40)
	v := m.View(theme.CatppuccinMocha)
	if v == ansi.Strip(v) {
		t.Fatal("expected syntax highlighting ANSI codes in large diff overlay")
	}
}

func TestDiffModel_SyntaxHighlightNarrowWidth(t *testing.T) {
	t.Parallel()
	syntax.ResetStyleCache()

	diffText := "@@ -1,2 +1,3 @@\n" +
		"-old_value = \"short\"\n" +
		"+new_value = \"this is a very long string that should not break syntax highlighting when rendered\"\n"
	data := diff.ViewerData{
		Sources: []diff.Source{{Kind: diff.SourceGit, Label: "Git"}},
		Files:   []diff.FileChange{{Path: "server.py", Diff: diffText, Additions: 1, Deletions: 1}},
	}
	m := ops.NewDiffModel(data, "/tmp")
	m.SetSize(60, 30)
	v := m.View(theme.CatppuccinMocha)
	if !strings.Contains(v, "\x1b[38;") {
		t.Fatal("expected foreground color codes with narrow layout")
	}
}
