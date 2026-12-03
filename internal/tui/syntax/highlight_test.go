package syntax_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/daniilperestoronin/ulmi/internal/theme"
	"github.com/daniilperestoronin/ulmi/internal/tui/syntax"
)

func TestHighlight_Bash_AddsANSI(t *testing.T) {
	t.Helper()
	syntax.ResetStyleCache()

	src := "#!/bin/bash\nif [ -d \"venv\" ]; then\n  echo \"hello\"\nfi"
	out := syntax.Highlight("run_app.sh", src, theme.CatppuccinMocha)
	plain := ansi.Strip(out)

	if plain != src {
		t.Fatalf("plain text mismatch:\ngot:  %q\nwant: %q", plain, src)
	}
	if out == plain {
		t.Fatal("expected ANSI color codes in highlighted bash output")
	}
	if !strings.Contains(out, "#!/bin/bash") {
		t.Fatalf("expected shebang in output, got %q", out)
	}
}

func TestHighlight_Go_MatchesLexer(t *testing.T) {
	t.Helper()
	if got := syntax.LexerName("main.go"); got != "Go" {
		t.Fatalf("lexer: got %q, want Go", got)
	}

	syntax.ResetStyleCache()
	src := "package main\n\nfunc main() {}"
	out := syntax.Highlight("main.go", src, theme.CatppuccinMocha)
	if out == src {
		t.Fatal("expected highlighted Go output")
	}
}

func TestHighlight_Empty_ReturnsUnchanged(t *testing.T) {
	t.Helper()
	if got := syntax.Highlight("x.go", "", theme.CatppuccinMocha); got != "" {
		t.Fatalf("got %q, want empty", got)
	}
	if got := syntax.Highlight("x.go", "   \n  ", theme.CatppuccinMocha); got != "   \n  " {
		t.Fatalf("got %q, want whitespace unchanged", got)
	}
}

func TestHighlightLines_PreservesLineCount(t *testing.T) {
	t.Helper()
	syntax.ResetStyleCache()

	lines := []string{
		"#!/bin/bash",
		"echo \"hello\"",
	}
	got := syntax.HighlightLines("run_app.sh", lines, theme.CatppuccinMocha)
	if len(got) != len(lines) {
		t.Fatalf("line count: got %d, want %d", len(got), len(lines))
	}
	if got[0] == lines[0] {
		t.Fatal("expected highlighted first line")
	}
}

func TestHighlightLines_ChunkedLargeInput(t *testing.T) {
	t.Helper()
	syntax.ResetStyleCache()

	lines := make([]string, 200)
	for i := range lines {
		lines[i] = fmt.Sprintf("def handler_%d():", i)
	}
	got := syntax.HighlightLines("server.py", lines, theme.CatppuccinMocha)
	if len(got) != len(lines) {
		t.Fatalf("line count: got %d, want %d", len(got), len(lines))
	}
	highlighted := 0
	for i, l := range got {
		if l != lines[i] {
			highlighted++
		}
	}
	if highlighted == 0 {
		t.Fatal("expected at least some lines highlighted")
	}
}

func TestValidateThemeStyle_Builtins(t *testing.T) {
	t.Helper()
	for _, th := range theme.All() {
		t.Run(th.Name, func(t *testing.T) {
			t.Helper()
			if err := syntax.ValidateThemeStyle(th); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestStyleName_UsesThemeName(t *testing.T) {
	t.Helper()
	syntax.ResetStyleCache()

	name, err := syntax.StyleName(theme.CatppuccinMocha)
	if err != nil {
		t.Fatal(err)
	}
	if name != "ulmi-catppuccin-mocha" {
		t.Fatalf("got %q, want ulmi-catppuccin-mocha", name)
	}
}

func TestHighlight_UsesPassedPaletteNotActive(t *testing.T) {
	syntax.ResetStyleCache()
	orig := theme.Active()
	theme.Set(theme.Nord)
	t.Cleanup(func() { theme.Set(orig) })

	src := "package main\n\nfunc main() {}"
	mocha := syntax.Highlight("main.go", src, theme.CatppuccinMocha)
	dracula := syntax.Highlight("main.go", src, theme.Dracula)
	if mocha == src || dracula == src {
		t.Fatal("expected highlighted output")
	}
	if mocha == dracula {
		t.Fatal("Highlight must use the passed palette, not theme.Active()")
	}
	if theme.Active().Name != "nord" {
		t.Fatalf("Highlight must not mutate Active: got %q", theme.Active().Name)
	}
}

func TestHighlight_TwoPalettesParallel(t *testing.T) {
	t.Parallel()
	src := "package main\n\nfunc main() {}"
	mocha := syntax.Highlight("main.go", src, theme.CatppuccinMocha)
	dracula := syntax.Highlight("main.go", src, theme.Dracula)
	if mocha == src || dracula == src {
		t.Fatal("expected highlighted output")
	}
	if mocha == dracula {
		t.Fatal("Highlight must key chroma styles by the passed palette")
	}
}
