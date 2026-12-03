package chat

import (
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/lucasb-eyer/go-colorful"

	"github.com/daniilperestoronin/ulmi/internal/theme"
	"github.com/daniilperestoronin/ulmi/internal/tui/syntax"
)

func TestRenderDiffLines_ChangeRowHasFullBackground(t *testing.T) {
	t.Parallel()
	syntax.ResetStyleCache()

	const rowWidth = 36
	out := renderDiffLinesWithGutter(theme.CatppuccinMocha, "f.go", "@@ -8,1 +8,1 @@\n-old_line\n+new_line\n", 0, rowWidth)
	found := 0
	for _, line := range strings.Split(strings.TrimRight(out, "\n"), "\n") {
		plain := ansi.Strip(line)
		var tint string
		switch {
		case strings.Contains(plain, "old_line"):
			tint = diffBgANSI(diffRemoveBackground(theme.CatppuccinMocha))
		case strings.Contains(plain, "new_line"):
			tint = diffBgANSI(diffAddBackground(theme.CatppuccinMocha))
		default:
			continue
		}
		found++
		body := strings.TrimPrefix(line, ansi.ResetStyle)
		if !strings.HasPrefix(body, tint) {
			t.Fatalf("change row should start with tint, got %q", plain)
		}
		if w := lipgloss.Width(line); w != rowWidth {
			t.Fatalf("row width = %d; want %d (%q)", w, rowWidth, plain)
		}
	}
	if found != 2 {
		t.Fatalf("expected 2 change lines, found %d in %q", found, ansi.Strip(out))
	}
}

func TestRenderDiffLines_TabIndentedRowKeepsFullBackground(t *testing.T) {
	t.Parallel()
	syntax.ResetStyleCache()

	const rowWidth = 48
	diff := "@@ -9,1 +9,1 @@\n" +
		"-\tfmt.Fprintf(w, \"Hello world\")\n" +
		"+\tfmt.Fprintf(w, \"Hello world\")\n"
	out := renderDiffLinesWithGutter(theme.CatppuccinMocha, "main.go", diff, 0, rowWidth)
	found := 0
	for _, line := range strings.Split(strings.TrimRight(out, "\n"), "\n") {
		plain := ansi.Strip(line)
		if !strings.Contains(plain, "fmt.Fprintf") {
			continue
		}
		found++
		if strings.Contains(line, "\t") {
			t.Fatalf("tabs should be expanded before padding: %q", plain)
		}
		if w := lipgloss.Width(line); w != rowWidth {
			t.Fatalf("indented row width = %d; want %d (%q)", w, rowWidth, plain)
		}
		if !strings.HasSuffix(plain, " ") {
			t.Fatalf("expected trailing padding on indented row: %q", plain)
		}
	}
	if found != 2 {
		t.Fatalf("expected 2 indented change lines, found %d in %q", found, ansi.Strip(out))
	}
}

func TestRenderDiffLines_ContextSyntaxHighlight(t *testing.T) {
	t.Parallel()
	syntax.ResetStyleCache()

	diff := "@@ -10,3 +10,4 @@\n" +
		" class Handler:\n" +
		"-    def old(self):\n" +
		"+    def new(self):\n" +
		"+        return True\n"

	out := renderDiffLines(theme.CatppuccinMocha, "server.py", diff)
	if out == ansi.Strip(out) {
		t.Fatal("expected syntax highlighting in diff lines")
	}
	if !strings.Contains(out, "\x1b[38;") {
		t.Fatal("expected foreground color codes in context/change lines")
	}
}

func TestRenderDiffLines_GutterAlignsDigitWidthChange(t *testing.T) {
	t.Parallel()
	syntax.ResetStyleCache()

	tests := []struct {
		name string
		diff string
	}{
		{
			name: "9 to 10",
			diff: "@@ -9,2 +9,3 @@\n-alpha\n+bravo\n+charlie\n",
		},
		{
			name: "99 to 100",
			diff: "@@ -99,2 +99,3 @@\n-alpha\n+bravo\n+charlie\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out := ansi.Strip(renderDiffLines(theme.CatppuccinMocha, "f.go", tt.diff))
			cols := changeMarkerColumns(out)
			if len(cols) < 2 {
				t.Fatalf("expected change lines, got %q", out)
			}
			for i := 1; i < len(cols); i++ {
				if cols[i] != cols[0] {
					t.Fatalf("change text shifted: columns %v\n%s", cols, out)
				}
			}
		})
	}
}

func TestRenderDiffLines_NoGutterWithoutHunkHeader(t *testing.T) {
	t.Parallel()
	syntax.ResetStyleCache()

	out := ansi.Strip(renderDiffLines(theme.CatppuccinMocha, "f.go", "-alpha\n+bravo\n"))
	for _, line := range strings.Split(out, "\n") {
		plain := strings.TrimLeft(strings.TrimRight(line, "\n"), " ")
		if plain == "" {
			continue
		}
		if plain[0] >= '0' && plain[0] <= '9' {
			t.Fatalf("unexpected gutter without hunk header: %q", out)
		}
	}
}

func TestRenderDiffLinesWithGutter_KeepsWidthFromFullDiff(t *testing.T) {
	t.Parallel()
	syntax.ResetStyleCache()

	full := "@@ -1,100 +1,100 @@\n" + strings.Repeat("+line\n", 100)
	shown := "@@ -1,100 +1,100 @@\n+line\n+line\n"
	width := diffGutterWidth(full)
	if width != 3 {
		t.Fatalf("gutter width = %d; want 3", width)
	}

	out := ansi.Strip(renderDiffLinesWithGutter(theme.CatppuccinMocha, "f.go", shown, width, 0))
	cols := changeMarkerColumns(out)
	if len(cols) < 1 {
		t.Fatalf("expected change lines, got %q", out)
	}
	// Width 3 plus a space: "+ " starts at column 4.
	for _, col := range cols {
		if col != 4 {
			t.Fatalf("marker column = %d; want 4 (3-digit gutter)\n%s", col, out)
		}
	}
}

func TestParseDiffHunkHeader(t *testing.T) {
	t.Parallel()

	tests := []struct {
		line             string
		oldStart, oldLen int
		newStart, newLen int
		ok               bool
	}{
		{"@@ -9,2 +10,3 @@", 9, 2, 10, 3, true},
		{"@@ -99,1 +100,2 @@ func Foo", 99, 1, 100, 2, true},
		{"@@ -10 +12 @@", 10, 1, 12, 1, true},
		{"@@ -0,0 +1,3 @@", 0, 0, 1, 3, true},
		{"@@", 0, 0, 0, 0, false},
	}
	for _, tt := range tests {
		oldStart, oldLen, newStart, newLen, ok := parseDiffHunkHeader(tt.line)
		if ok != tt.ok || oldStart != tt.oldStart || oldLen != tt.oldLen ||
			newStart != tt.newStart || newLen != tt.newLen {
			t.Errorf("%q: got %d,%d %d,%d ok=%v", tt.line, oldStart, oldLen, newStart, newLen, ok)
		}
	}
}

func changeMarkerColumns(plain string) []int {
	var cols []int
	for _, line := range strings.Split(plain, "\n") {
		trimmed := strings.TrimRight(line, "\n")
		if trimmed == "" || strings.HasPrefix(strings.TrimSpace(trimmed), "@@") {
			continue
		}
		idx := strings.Index(trimmed, "- ")
		if plus := strings.Index(trimmed, "+ "); plus >= 0 && (idx < 0 || plus < idx) {
			idx = plus
		}
		if idx >= 0 {
			cols = append(cols, idx)
		}
	}
	return cols
}

func TestChatModel_EditCard_GutterWidthFromFullDiff(t *testing.T) {
	syntax.ResetStyleCache()
	m := NewChatModel()
	m.SetSize(80, 24)

	var b strings.Builder
	b.WriteString("--- f.go\n+++ f.go\n@@ -1,100 +1,100 @@\n")
	for i := 1; i <= 100; i++ {
		fmt.Fprintf(&b, "+line_%d\n", i)
	}
	m.AddMessage("tool", "✓ edit: f.go\n"+b.String())

	plain := ansi.Strip(m.View(theme.CatppuccinMocha))
	found := false
	for _, line := range strings.Split(plain, "\n") {
		if !strings.Contains(line, "line_1") || strings.Contains(line, "line_10") {
			continue
		}
		found = true
		idx := strings.Index(line, "+ ")
		if idx < 4 || line[idx-4:idx] != "  1 " {
			t.Fatalf("expected 3-digit gutter before line_1, got %q", line)
		}
	}
	if !found {
		t.Fatalf("expected truncated line_1 in card, got: %q", plain)
	}
}

func TestRenderDiffLines_GutterUsesChangeBackground(t *testing.T) {
	t.Parallel()
	syntax.ResetStyleCache()

	out := renderDiffLines(theme.CatppuccinMocha, "main.go", "@@ -8,1 +8,1 @@\n-old_line\n+new_line\n")
	errFg := truecolorFg(theme.CatppuccinMocha.Error)
	okFg := truecolorFg(theme.CatppuccinMocha.Success)
	found := 0
	for _, line := range strings.Split(out, "\n") {
		plain := ansi.Strip(line)
		var tint, changeFg string
		switch {
		case strings.Contains(plain, "old_line"):
			tint = diffBgANSI(diffRemoveBackground(theme.CatppuccinMocha))
			changeFg = errFg
		case strings.Contains(plain, "new_line"):
			tint = diffBgANSI(diffAddBackground(theme.CatppuccinMocha))
			changeFg = okFg
		default:
			continue
		}
		found++
		marker := strings.Index(plain, "- ")
		if marker < 0 {
			marker = strings.Index(plain, "+ ")
		}
		if marker < 0 {
			t.Fatalf("no +/- marker in %q", plain)
		}
		gutter := line[:rawIndexAfterVisible(line, marker)]
		if !strings.Contains(gutter, tint) {
			t.Fatalf("gutter missing background tint in %q", plain)
		}
		if strings.Contains(gutter, changeFg) {
			t.Fatalf("gutter digits should stay neutral, got change fg in %q", ansi.Strip(gutter))
		}
	}
	if found != 2 {
		t.Fatalf("expected 2 change lines, found %d", found)
	}
}

func rawIndexAfterVisible(s string, visible int) int {
	n := 0
	i := 0
	for i < len(s) {
		if n >= visible {
			return i
		}
		if s[i] == '\x1b' {
			i++
			if i < len(s) && s[i] == '[' {
				i++
				for i < len(s) && (s[i] < 0x40 || s[i] > 0x7E) {
					i++
				}
				if i < len(s) {
					i++
				}
			}
			continue
		}
		_, size := utf8.DecodeRuneInString(s[i:])
		i += size
		n++
	}
	return i
}

func truecolorFg(hex string) string {
	c, err := colorful.Hex(hex)
	if err != nil {
		return ""
	}
	r, g, b := c.RGB255()
	return fmt.Sprintf("38;2;%d;%d;%d", r, g, b)
}

func TestChatModel_EditCard_ChangeRowTinted(t *testing.T) {
	syntax.ResetStyleCache()
	m := NewChatModel()
	m.SetSize(80, 24)
	diff := "--- main.go\n+++ main.go\n@@ -3,1 +3,1 @@\n-old_line\n+new_line\n"
	m.AddMessage("tool", "✓ edit: main.go\n"+diff)

	found := 0
	for _, line := range strings.Split(m.View(theme.CatppuccinMocha), "\n") {
		plain := ansi.Strip(line)
		var tint string
		switch {
		case strings.Contains(plain, "old_line"):
			tint = diffBgANSI(diffRemoveBackground(theme.CatppuccinMocha))
		case strings.Contains(plain, "new_line"):
			tint = diffBgANSI(diffAddBackground(theme.CatppuccinMocha))
		default:
			continue
		}
		found++
		if !strings.Contains(line, tint) {
			t.Fatalf("expected full-row tint on %q", plain)
		}
	}
	if found != 2 {
		t.Fatalf("expected 2 change lines in edit card, found %d", found)
	}
}

func TestApplyDiffBackground_ReappliesAfterReset(t *testing.T) {
	t.Parallel()

	bg := diffBgANSI(diffRemoveBackground(theme.CatppuccinMocha))
	highlighted := "\x1b[38;2;255;0;0mhello\x1b[0m world"
	got := applyDiffBackground(highlighted, bg)

	if !strings.HasPrefix(got, bg) {
		t.Fatalf("expected bg prefix, got %q", got)
	}
	if strings.Count(got, "\x1b[48;") < 2 {
		t.Fatalf("expected bg re-applied after reset, got %q", got)
	}
}
