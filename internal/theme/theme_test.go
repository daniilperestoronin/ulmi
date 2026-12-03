package theme_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/theme"
)

// ── Built-in themes ───────────────────────────────────────────────────────────

func TestAll_ReturnsNineBuiltins(t *testing.T) {
	themes := theme.All()
	if len(themes) < 9 {
		t.Errorf("All() returned %d themes; want at least 9", len(themes))
	}
}

func TestAll_NamesAreUnique(t *testing.T) {
	seen := make(map[string]bool)
	for _, th := range theme.All() {
		if seen[th.Name] {
			t.Errorf("duplicate theme name: %q", th.Name)
		}
		seen[th.Name] = true
	}
}

func TestBuiltins_AllHaveRequiredFields(t *testing.T) {
	for _, th := range theme.All() {
		if th.Name == "" {
			t.Error("theme with empty name")
		}
		if th.Primary == "" {
			t.Errorf("theme %q missing Primary color", th.Name)
		}
		if th.StatusBarBg == "" {
			t.Errorf("theme %q missing StatusBarBg", th.Name)
		}
	}
}

// ── Load by name ──────────────────────────────────────────────────────────────

func TestLoad_Found(t *testing.T) {
	th, ok := theme.Load("catppuccin-mocha")
	if !ok {
		t.Fatal("Load(catppuccin-mocha) returned false")
	}
	if th.Name != "catppuccin-mocha" {
		t.Errorf("name = %q; want catppuccin-mocha", th.Name)
	}
}

func TestLoad_CaseInsensitive(t *testing.T) {
	_, ok := theme.Load("DRACULA")
	if !ok {
		t.Error("Load should be case-insensitive")
	}
}

func TestLoad_NotFound(t *testing.T) {
	_, ok := theme.Load("nonexistent-theme")
	if ok {
		t.Error("Load should return false for unknown theme")
	}
}

// ── Active theme ──────────────────────────────────────────────────────────────

func TestActive_DefaultIsCatppuccinMocha(t *testing.T) {
	// Reset to default between tests (best-effort; tests may run concurrently).
	theme.Set(theme.CatppuccinMocha)
	if theme.Active().Name != "catppuccin-mocha" {
		t.Errorf("default active theme = %q; want catppuccin-mocha", theme.Active().Name)
	}
}

func TestSet_ChangesActive(t *testing.T) {
	orig := theme.Active()
	t.Cleanup(func() { theme.Set(orig) })
	theme.Set(theme.Dracula)
	if theme.Active().Name != "dracula" {
		t.Errorf("active = %q after Set; want dracula", theme.Active().Name)
	}
}

func TestSet_IsProcessWide(t *testing.T) {
	orig := theme.Active()
	t.Cleanup(func() { theme.Set(orig) })
	theme.Set(theme.Nord)
	// Views call Active() at render time; App does not hold a private copy.
	if theme.Active().Name != theme.Nord.Name {
		t.Fatalf("Active = %q, want %q", theme.Active().Name, theme.Nord.Name)
	}
	theme.Set(theme.Dracula)
	if theme.Active().Name != theme.Dracula.Name {
		t.Fatalf("second Set not visible process-wide: %q", theme.Active().Name)
	}
}

func TestSetByName_Known(t *testing.T) {
	orig := theme.Active()
	if err := theme.SetByName("nord"); err != nil {
		t.Fatalf("SetByName(nord): %v", err)
	}
	if theme.Active().Name != "nord" {
		t.Errorf("active = %q; want nord", theme.Active().Name)
	}
	theme.Set(orig)
}

func TestSetByName_Unknown(t *testing.T) {
	if err := theme.SetByName("does-not-exist"); err == nil {
		t.Error("SetByName with unknown name should return error")
	}
}

func TestLoadOrDefault(t *testing.T) {
	cases := []struct {
		name string
		want string
	}{
		{name: "", want: "catppuccin-mocha"},
		{name: "   ", want: "catppuccin-mocha"},
		{name: "nord", want: "nord"},
		{name: "DRACULA", want: "dracula"},
		{name: "does-not-exist", want: "catppuccin-mocha"},
	}
	for _, tc := range cases {
		label := tc.name
		if label == "" {
			label = "empty"
		}
		t.Run(label, func(t *testing.T) {
			got := theme.LoadOrDefault(tc.name)
			if got.Name != tc.want {
				t.Errorf("LoadOrDefault(%q).Name = %q; want %q", tc.name, got.Name, tc.want)
			}
			if got.Primary == "" {
				t.Errorf("LoadOrDefault(%q) missing Primary", tc.name)
			}
		})
	}
}

// ── YAML loading ──────────────────────────────────────────────────────────────

func TestLoadFromFile_Valid(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "my-theme.yaml")
	content := `
name: my-theme
description: A test theme
status_bar_bg: "#1a1a2e"
normal: "#e0e0e0"
muted: "#888888"
primary: "#7b68ee"
success: "#50c878"
warning: "#ffd700"
error: "#ff4500"
info: "#00bcd4"
accent: "#da70d6"
border: "#333366"
border_focused: "#7b68ee"
`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}

	th, err := theme.LoadFromFile(path)
	if err != nil {
		t.Fatalf("LoadFromFile: %v", err)
	}
	if th.Name != "my-theme" {
		t.Errorf("name = %q; want my-theme", th.Name)
	}
	if th.Primary != "#7b68ee" {
		t.Errorf("primary = %q; want #7b68ee", th.Primary)
	}
}

func TestLoadFromFile_Missing(t *testing.T) {
	_, err := theme.LoadFromFile("/nonexistent/path/theme.yaml")
	if err == nil {
		t.Error("LoadFromFile should fail for missing file")
	}
}

func TestLoadFromFile_MissingName(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "bad.yaml")
	_ = os.WriteFile(path, []byte("primary: \"#ff0000\"\n"), 0o644)
	_, err := theme.LoadFromFile(path)
	if err == nil {
		t.Error("LoadFromFile should fail when name is missing")
	}
}

func TestLoadCustomThemes_Dir(t *testing.T) {
	dir := t.TempDir()
	// Write two valid themes + one invalid file.
	valid1 := `name: custom-a
primary: "#aabbcc"
status_bar_bg: "#111111"
`
	valid2 := `name: custom-b
primary: "#ddeeff"
status_bar_bg: "#222222"
`
	_ = os.WriteFile(filepath.Join(dir, "a.yaml"), []byte(valid1), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "b.yaml"), []byte(valid2), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "not-a-theme.txt"), []byte("hello"), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "broken.yaml"), []byte(":::invalid yaml::"), 0o644)

	themes, err := theme.LoadCustomThemes(dir)
	if err != nil {
		t.Fatalf("LoadCustomThemes: %v", err)
	}
	if len(themes) != 2 {
		t.Errorf("loaded %d themes; want 2", len(themes))
	}
}

func TestLoadCustomThemes_EmptyDir(t *testing.T) {
	themes, err := theme.LoadCustomThemes(t.TempDir())
	if err != nil {
		t.Fatalf("empty dir: %v", err)
	}
	if len(themes) != 0 {
		t.Errorf("expected 0 themes, got %d", len(themes))
	}
}

func TestCatalog_AppendsCustomWithoutGlobal(t *testing.T) {
	t.Parallel()
	custom := theme.Theme{Name: "only-mine", Primary: "#aabbcc", StatusBarBg: "#111111"}
	got := theme.Catalog([]theme.Theme{custom})
	if _, ok := theme.Lookup(got, "only-mine"); !ok {
		t.Fatal("Catalog must include custom theme")
	}
	if _, ok := theme.Load("only-mine"); ok {
		t.Fatal("Catalog must not RegisterCustom")
	}
}

func TestLookup_CaseInsensitive(t *testing.T) {
	t.Parallel()
	th, ok := theme.Lookup(theme.Catalog(nil), "Dracula")
	if !ok || th.Name != "dracula" {
		t.Fatalf("Lookup Dracula = %+v ok=%v", th, ok)
	}
	if _, ok := theme.Lookup(nil, "dracula"); ok {
		t.Fatal("Lookup on nil must miss")
	}
}

func TestLoadCustomThemes_MissingDir(t *testing.T) {
	themes, err := theme.LoadCustomThemes("/nonexistent/path")
	if err != nil {
		t.Fatalf("missing dir should not error: %v", err)
	}
	if len(themes) != 0 {
		t.Errorf("expected 0 themes for missing dir, got %d", len(themes))
	}
}
