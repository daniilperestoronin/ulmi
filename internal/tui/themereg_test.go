package tui

import (
	"context"
	"strings"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/theme"
	tuioverlay "github.com/daniilperestoronin/ulmi/internal/tui/overlay"
	tuilist "github.com/daniilperestoronin/ulmi/internal/tui/ui/list"
)

func restoreActiveTheme(t *testing.T) {
	t.Helper()
	orig := theme.Active()
	t.Cleanup(func() { theme.Set(orig) })
}

func TestApp_New_SetsThemeDefault(t *testing.T) {
	restoreActiveTheme(t)
	app := New(streamBufMockProvider{}, "ollama/qwen3", nil)
	if app.Theme().Name != "catppuccin-mocha" {
		t.Fatalf("New theme = %q; want catppuccin-mocha", app.Theme().Name)
	}
}

func TestApp_New_DoesNotWriteProcessTheme(t *testing.T) {
	restoreActiveTheme(t)
	theme.Set(theme.Nord)
	app := New(streamBufMockProvider{}, "ollama/qwen3", nil, WithTheme("dracula"))
	if app.Theme().Name != "dracula" {
		t.Fatalf("WithTheme = %q; want dracula", app.Theme().Name)
	}
	if theme.Active().Name != "nord" {
		t.Fatalf("New wrote process Active = %q; want nord", theme.Active().Name)
	}
}

func TestApp_WithTheme_SetsInstance(t *testing.T) {
	restoreActiveTheme(t)
	app := New(streamBufMockProvider{}, "ollama/qwen3", nil, WithTheme("nord"))
	if app.Theme().Name != "nord" {
		t.Fatalf("WithTheme = %q; want nord", app.Theme().Name)
	}
}

func TestApp_WithTheme_UnknownFallsBackToDefault(t *testing.T) {
	restoreActiveTheme(t)
	app := New(streamBufMockProvider{}, "ollama/qwen3", nil, WithTheme("does-not-exist"))
	if app.Theme().Name != "catppuccin-mocha" {
		t.Fatalf("unknown WithTheme = %q; want catppuccin-mocha", app.Theme().Name)
	}
}

func TestApp_Theme_ZeroValueFallsBack(t *testing.T) {
	var app App
	if app.Theme().Name != "catppuccin-mocha" {
		t.Fatalf("zero App.Theme = %q; want catppuccin-mocha", app.Theme().Name)
	}
}

func TestApp_TwoInstances_IndependentThemes(t *testing.T) {
	restoreActiveTheme(t)
	theme.Set(theme.CatppuccinMocha)
	a := New(streamBufMockProvider{}, "ollama/qwen3", nil, WithTheme("nord"))
	b := New(streamBufMockProvider{}, "ollama/qwen3", nil, WithTheme("dracula"))
	if a.Theme().Name != "nord" {
		t.Fatalf("app A theme = %q; want nord", a.Theme().Name)
	}
	if b.Theme().Name != "dracula" {
		t.Fatalf("app B theme = %q; want dracula", b.Theme().Name)
	}
	if theme.Active().Name != "catppuccin-mocha" {
		t.Fatalf("process Active = %q; New must not last-write the shim", theme.Active().Name)
	}
}

func TestApp_ThemePreview_WritesInstance(t *testing.T) {
	restoreActiveTheme(t)
	theme.Set(theme.Nord)
	app := New(streamBufMockProvider{}, "ollama/qwen3", nil, WithTheme("nord"))
	m, _, ok := updateThemeEditor(app, tuilist.ThemePreviewMsg{Name: "dracula"})
	if !ok {
		t.Fatal("ThemePreviewMsg must be handled")
	}
	got, ok := m.(App)
	if !ok {
		t.Fatalf("model type %T", m)
	}
	if got.Theme().Name != "dracula" {
		t.Fatalf("preview App.th = %q; want dracula", got.Theme().Name)
	}
	if theme.Active().Name != "nord" {
		t.Fatalf("preview wrote process Active = %q; want nord", theme.Active().Name)
	}
}

func TestApp_WithParentContext_CancelsWhenParentDone(t *testing.T) {
	t.Parallel()
	parent, cancel := context.WithCancel(t.Context())
	app := New(streamBufMockProvider{}, "ollama/qwen3", nil, WithParentContext(parent))
	if err := app.Context().Err(); err != nil {
		t.Fatalf("live ctx: %v", err)
	}
	cancel()
	if err := app.Context().Err(); err == nil {
		t.Fatal("parent cancel must cancel App.Context")
	}
}

func TestApp_WithThemes_PickerUsesInjectedCatalog(t *testing.T) {
	custom := theme.Theme{Name: "only-mine", Primary: "#aabbcc", StatusBarBg: "#111111"}
	catalog := theme.Catalog([]theme.Theme{custom})
	app := New(streamBufMockProvider{}, "ollama/qwen3", nil, WithThemes(catalog), WithTheme("only-mine"))
	app.width, app.height = 80, 24
	if app.Theme().Name != "only-mine" {
		t.Fatalf("WithTheme = %q; want only-mine from catalog", app.Theme().Name)
	}
	next, _ := overlayCmds.Themes(app)
	got, ok := next.(App)
	if !ok {
		t.Fatalf("model type %T", next)
	}
	if !got.overlay.Showing(tuioverlay.Themes) {
		t.Fatal("themes overlay must open")
	}
	view := got.overlay.ThemesPicker.View(got.Theme())
	if !strings.Contains(view, "only-mine") {
		t.Fatalf("picker view missing injected theme:\n%s", view)
	}
}

func TestApp_ThemePickerClosed_RestoresInstance(t *testing.T) {
	restoreActiveTheme(t)
	theme.Set(theme.Dracula)
	app := New(streamBufMockProvider{}, "ollama/qwen3", nil, WithTheme("dracula"))
	m, _, ok := updateThemeEditor(app, tuilist.ThemePickerClosedMsg{OriginalName: "nord"})
	if !ok {
		t.Fatal("ThemePickerClosedMsg must be handled")
	}
	got, ok := m.(App)
	if !ok {
		t.Fatalf("model type %T", m)
	}
	if got.Theme().Name != "nord" {
		t.Fatalf("restore App.th = %q; want nord", got.Theme().Name)
	}
	if theme.Active().Name != "dracula" {
		t.Fatalf("restore wrote process Active = %q; want dracula", theme.Active().Name)
	}
}
