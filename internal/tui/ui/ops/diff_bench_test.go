package ops_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/theme"

	tea "charm.land/bubbletea/v2"

	"github.com/daniilperestoronin/ulmi/internal/diff"
	"github.com/daniilperestoronin/ulmi/internal/tui/syntax"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/ops"
)

func largeDiff(n int) string {
	var b strings.Builder
	b.WriteString("@@ -1,1 +1,")
	fmt.Fprintf(&b, "%d @@\n", n*2)
	for i := 0; i < n; i++ {
		fmt.Fprintf(&b, "+    def handler_%d(self):\n", i)
		fmt.Fprintf(&b, "+        return %d\n", i)
	}
	return b.String()
}

func BenchmarkDiffModel_ScrollJ(b *testing.B) {
	syntax.ResetStyleCache()
	data := diff.ViewerData{
		Sources: []diff.Source{{Kind: diff.SourceGit, Label: "Git"}},
		Files:   []diff.FileChange{{Path: "server.py", Diff: largeDiff(500)}},
	}
	m := ops.NewDiffModel(data, "/tmp")
	m.SetSize(120, 40)
	_ = m.View(theme.CatppuccinMocha) // warm render cache
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		m, _ = m.Update(tea.KeyPressMsg{Text: "j"})
		_ = m.View(theme.CatppuccinMocha)
	}
}

func BenchmarkDiffModel_SwitchFile(b *testing.B) {
	syntax.ResetStyleCache()
	files := make([]diff.FileChange, 20)
	for i := range files {
		files[i] = diff.FileChange{Path: fmt.Sprintf("file_%d.py", i), Diff: largeDiff(200)}
	}
	data := diff.ViewerData{
		Sources: []diff.Source{{Kind: diff.SourceGit, Label: "Git"}},
		Files:   files,
	}
	m := ops.NewDiffModel(data, "/tmp")
	m.SetSize(120, 40)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		m, _ = m.Update(tea.KeyPressMsg{Text: "down"})
		_ = m.View(theme.CatppuccinMocha)
	}
}

func BenchmarkRenderDiffLines_500(b *testing.B) {
	syntax.ResetStyleCache()
	d := largeDiff(500)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = ops.RenderDiffLines(theme.CatppuccinMocha, "server.py", d)
	}
}

func BenchmarkDiffBodyLinesCallsPerView(b *testing.B) {
	syntax.ResetStyleCache()
	data := diff.ViewerData{
		Sources: []diff.Source{{Kind: diff.SourceGit, Label: "Git"}},
		Files:   []diff.FileChange{{Path: "server.py", Diff: largeDiff(500)}},
	}
	m := ops.NewDiffModel(data, "/tmp")
	m.SetSize(120, 40)
	_ = m.View(theme.CatppuccinMocha) // warm render cache
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = m.View(theme.CatppuccinMocha)
	}
}
