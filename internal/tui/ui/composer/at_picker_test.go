package composer_test

import (
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/theme"

	"github.com/daniilperestoronin/ulmi/internal/mention/index"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/composer"
)

func makeEntries(paths ...string) []index.Entry {
	entries := make([]index.Entry, len(paths))
	for i, p := range paths {
		entries[i] = index.Entry{Path: p, IsDir: false}
	}
	return entries
}

func TestAtPickerModel_Empty(t *testing.T) {
	m := composer.NewAtPickerModel()
	if !m.IsEmpty() {
		t.Error("new picker should be empty")
	}
	if m.Height() != 0 {
		t.Errorf("empty picker height should be 0, got %d", m.Height())
	}
	if m.View(theme.CatppuccinMocha) != "" {
		t.Error("empty picker View should return empty string")
	}
}

func TestAtPickerModel_SetMatches(t *testing.T) {
	m := composer.NewAtPickerModel()
	entries := makeEntries("main.go", "internal/app.go", "README.md")
	m.SetMatches(entries)

	if m.IsEmpty() {
		t.Error("picker should not be empty after SetMatches")
	}
	if m.Height() == 0 {
		t.Error("picker height should be > 0 after SetMatches")
	}
}

func TestAtPickerModel_Navigation(t *testing.T) {
	m := composer.NewAtPickerModel()
	m.SetMatches(makeEntries("a.go", "b.go", "c.go"))

	// Initial selection is index 0.
	e, ok := m.Selected()
	if !ok {
		t.Fatal("Selected() returned false")
	}
	if e.Path != "a.go" {
		t.Errorf("initial selection = %q, want %q", e.Path, "a.go")
	}

	m.MoveDown()
	e, _ = m.Selected()
	if e.Path != "b.go" {
		t.Errorf("after MoveDown = %q, want %q", e.Path, "b.go")
	}

	m.MoveDown()
	e, _ = m.Selected()
	if e.Path != "c.go" {
		t.Errorf("after MoveDown twice = %q, want %q", e.Path, "c.go")
	}

	// Wrap around.
	m.MoveDown()
	e, _ = m.Selected()
	if e.Path != "a.go" {
		t.Errorf("after wrap-around = %q, want %q", e.Path, "a.go")
	}
}

func TestAtPickerModel_MoveUpWraps(t *testing.T) {
	m := composer.NewAtPickerModel()
	m.SetMatches(makeEntries("a.go", "b.go"))

	m.MoveUp() // wrap from 0 → last
	e, _ := m.Selected()
	if e.Path != "b.go" {
		t.Errorf("MoveUp from start = %q, want %q", e.Path, "b.go")
	}
}

func TestAtPickerModel_CursorResetOnSetMatches(t *testing.T) {
	m := composer.NewAtPickerModel()
	m.SetMatches(makeEntries("a.go", "b.go", "c.go"))
	m.MoveDown()
	m.MoveDown()

	// Replacing matches resets cursor.
	m.SetMatches(makeEntries("x.go", "y.go"))
	e, _ := m.Selected()
	if e.Path != "x.go" {
		t.Errorf("after SetMatches cursor should reset, got %q", e.Path)
	}
}

func TestAtPickerModel_HeightCappedAtMax(t *testing.T) {
	m := composer.NewAtPickerModel()
	// Create more than maxAtPickerItems entries.
	paths := make([]string, 15)
	for i := range paths {
		paths[i] = "file.go"
	}
	m.SetMatches(makeEntries(paths...))
	// Height: maxInlinePickerItems + border + scroll indicator ("1 / N").
	const want = 8 + 2 + 1
	if m.Height() != want {
		t.Errorf("Height() = %d, want %d", m.Height(), want)
	}
}

func TestAtPickerModel_ViewRendersPath(t *testing.T) {
	m := composer.NewAtPickerModel()
	m.SetSize(80)
	m.SetMatches(makeEntries("internal/tui/app.go"))

	view := m.View(theme.CatppuccinMocha)
	if view == "" {
		t.Fatal("View should not be empty with matches")
	}
	if len(view) == 0 {
		t.Error("View() returned empty string for non-empty picker")
	}
}

func TestAtPickerModel_SelectedOnEmpty(t *testing.T) {
	m := composer.NewAtPickerModel()
	_, ok := m.Selected()
	if ok {
		t.Error("Selected() on empty picker should return false")
	}
}
