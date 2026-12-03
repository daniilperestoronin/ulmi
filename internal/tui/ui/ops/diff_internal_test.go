package ops

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/daniilperestoronin/ulmi/internal/theme"

	tea "charm.land/bubbletea/v2"

	"github.com/daniilperestoronin/ulmi/internal/diff"
	"github.com/daniilperestoronin/ulmi/internal/tui/syntax"
)

func largeDiffText(lines int) string {
	var b strings.Builder
	b.WriteString("@@ -1,1 +1,")
	fmt.Fprintf(&b, "%d @@\n", lines*2)
	for i := 0; i < lines; i++ {
		fmt.Fprintf(&b, "+    def handler_%d(self):\n", i)
		fmt.Fprintf(&b, "+        return %d\n", i)
	}
	return b.String()
}

func TestDiffModel_diffBodyLinesCachesPerFile(t *testing.T) {
	t.Parallel()
	syntax.ResetStyleCache()

	data := diff.ViewerData{
		Sources: []diff.Source{{Kind: diff.SourceGit, Label: "Git"}},
		Files: []diff.FileChange{
			{Path: "a.py", Diff: "+a\n"},
			{Path: "b.py", Diff: "+b\n"},
		},
	}
	m := NewDiffModel(data, "/tmp")

	first := m.diffBodyLines(theme.CatppuccinMocha)
	if len(first) == 0 {
		t.Fatal("expected rendered diff lines")
	}
	second := m.diffBodyLines(theme.CatppuccinMocha)
	if &first[0] != &second[0] {
		t.Fatal("expected cached slice to be reused on second call")
	}

	m.nextFile()
	third := m.diffBodyLines(theme.CatppuccinMocha)
	if &first[0] == &third[0] {
		t.Fatal("expected cache miss after switching file")
	}
}

func TestDiffModel_scrollReusesBodyCache(t *testing.T) {
	t.Parallel()
	syntax.ResetStyleCache()

	data := diff.ViewerData{
		Sources: []diff.Source{{Kind: diff.SourceGit, Label: "Git"}},
		Files:   []diff.FileChange{{Path: "server.py", Diff: largeDiffText(300)}},
	}
	m := NewDiffModel(data, "/tmp")
	m.SetSize(120, 40)

	before := m.diffBodyLines(theme.CatppuccinMocha)
	for range 20 {
		m, _ = m.Update(tea.KeyPressMsg{Text: "j"})
		_ = m.View(theme.CatppuccinMocha)
	}
	after := m.diffBodyLines(theme.CatppuccinMocha)
	if &before[0] != &after[0] {
		t.Fatal("expected same cached lines while scrolling within a file")
	}
}

func TestDiffModel_SetDataPreserveNavInvalidatesCache(t *testing.T) {
	t.Parallel()
	syntax.ResetStyleCache()

	data := diff.ViewerData{
		Sources: []diff.Source{{Kind: diff.SourceGit, Label: "Git"}},
		Files:   []diff.FileChange{{Path: "a.py", Diff: "+a\n"}},
	}
	m := NewDiffModel(data, "/tmp")
	before := m.diffBodyLines(theme.CatppuccinMocha)

	updated := data
	updated.Files = []diff.FileChange{{Path: "a.py", Diff: "+b\n"}}
	m = m.SetDataPreserveNav(updated)
	after := m.diffBodyLines(theme.CatppuccinMocha)

	if len(after) == 0 || after[0] == before[0] {
		t.Fatalf("expected refreshed lines after data update, before=%q after=%q", before, after)
	}
}

func TestDiffModel_scrollLatencyRegression(t *testing.T) {
	t.Parallel()
	syntax.ResetStyleCache()

	data := diff.ViewerData{
		Sources: []diff.Source{{Kind: diff.SourceGit, Label: "Git"}},
		Files:   []diff.FileChange{{Path: "server.py", Diff: largeDiffText(400)}},
	}
	m := NewDiffModel(data, "/tmp")
	m.SetSize(120, 40)

	// Warm cache once.
	_ = m.View(theme.CatppuccinMocha)

	start := time.Now()
	for range 30 {
		m, _ = m.Update(tea.KeyPressMsg{Text: "j"})
		_ = m.View(theme.CatppuccinMocha)
	}
	elapsed := time.Since(start)
	// Cached scroll should stay orders of magnitude below uncached Chroma renders
	// (~300ms per frame). Keep the bound loose enough for parallel CI load.
	if elapsed > 2*time.Second {
		t.Fatalf("30 scroll redraws took %v; expected cached scroll to stay well under 2s", elapsed)
	}
}
