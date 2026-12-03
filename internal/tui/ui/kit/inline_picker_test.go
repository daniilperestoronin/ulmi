package kit_test

import (
	"strings"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/theme"

	"charm.land/lipgloss/v2"

	"github.com/daniilperestoronin/ulmi/internal/tui/ui/kit"
)

func TestInlinePicker_TwoColumnRendersFullWidth(t *testing.T) {
	p := kit.NewInlinePicker()
	p.SetSize(120)
	p.SetItems([]kit.InlinePickerItem{
		{Label: "$artifact-archiver", Description: "Собирает безопасный zip-архив артефактов"},
		{Label: "$docs-reviewer", Description: "Проверяет пользовательскую документацию"},
	})

	out := p.View(theme.CatppuccinMocha)
	if out == "" {
		t.Fatal("expected non-empty view")
	}
	if strings.Contains(out, "\nСобирает") {
		t.Error("description should not wrap to a new line")
	}
	if !strings.Contains(out, "$artifact-archiver") {
		t.Error("expected skill label in view")
	}
}

func TestInlinePicker_SingleColumnForFiles(t *testing.T) {
	p := kit.NewInlinePicker()
	p.SetSize(80)
	p.SetItems([]kit.InlinePickerItem{
		{Label: "  Go internal/tui/app.go"},
	})

	out := p.View(theme.CatppuccinMocha)
	if !strings.Contains(out, "internal/tui/app.go") {
		t.Fatalf("view = %q", out)
	}
}

func TestInlinePicker_EmptyMessage(t *testing.T) {
	p := kit.NewInlinePicker()
	p.SetSize(80)
	p.SetEmptyMessage("No active skills")

	if p.Height() != 3 {
		t.Fatalf("Height() = %d, want 3", p.Height())
	}
	out := p.View(theme.CatppuccinMocha)
	if !strings.Contains(out, "No active skills") {
		t.Fatalf("view = %q", out)
	}
	if !p.IsEmpty() {
		t.Error("IsEmpty() should remain true with only an empty message")
	}
}

func TestInlinePicker_HeightMatchesView(t *testing.T) {
	cases := []struct {
		name  string
		items int
	}{
		{"empty", 0},
		{"one", 1},
		{"exactPage", maxInlinePickerItemsForTest()},
		{"scroll", maxInlinePickerItemsForTest() + 5},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := kit.NewInlinePicker()
			p.SetSize(100)
			if tc.items == 0 {
				p.SetEmptyMessage("No active skills")
			} else {
				items := make([]kit.InlinePickerItem, tc.items)
				for i := range items {
					items[i] = kit.InlinePickerItem{
						Label:       "/cmd",
						Description: "description",
					}
				}
				p.SetItems(items)
			}
			if got, want := p.Height(), lipgloss.Height(p.View(theme.CatppuccinMocha)); got != want {
				t.Fatalf("Height() = %d, lipgloss.Height(View()) = %d", got, want)
			}
		})
	}
}

func maxInlinePickerItemsForTest() int {
	// Keep in sync with kit.maxInlinePickerItems (unexported).
	return 8
}
