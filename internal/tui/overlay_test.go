package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/daniilperestoronin/ulmi/internal/customcmd"
	"github.com/daniilperestoronin/ulmi/internal/slash"
	tuioverlay "github.com/daniilperestoronin/ulmi/internal/tui/overlay"
	tuilist "github.com/daniilperestoronin/ulmi/internal/tui/ui/list"
)

func openHelp(a App) (tea.Model, tea.Cmd) {
	return overlayCmds.Help(a)
}

func TestApp_New_SeedsOverlayPickers(t *testing.T) {
	app := New(streamBufMockProvider{}, "ollama/qwen3", nil)
	if app.overlay == nil || app.bash == nil || app.perm == nil || app.turn == nil || app.turn.Stream == nil {
		t.Fatal("New must allocate overlay, bash, perm, turn, and stream")
	}
	if app.deps == nil {
		t.Fatal("New must allocate deps")
	}
	if app.overlay.Showing(tuioverlay.Help) {
		t.Fatal("new app must not open help")
	}
}

func TestApp_Update_SharesOverlayPointer(t *testing.T) {
	t.Parallel()

	app := New(streamBufMockProvider{}, "ollama/qwen3", nil)
	orig := app.overlay
	if orig == nil {
		t.Fatal("New must allocate overlay")
	}

	m, _ := openHelp(app)
	opened, ok := m.(App)
	if !ok {
		t.Fatal("openHelp must return App")
	}
	if opened.overlay != orig {
		t.Fatal("openHelp must mutate the same overlay pointer, not replace it")
	}
	if !opened.overlay.Showing(tuioverlay.Help) {
		t.Fatal("openHelp must set showHelp")
	}

	m2, _ := opened.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	next, ok := m2.(App)
	if !ok {
		t.Fatal("Update must return App")
	}
	if next.overlay != orig {
		t.Fatal("Update must keep the same overlay pointer across App copies")
	}
	if !next.overlay.Showing(tuioverlay.Help) {
		t.Fatal("overlay open state must survive a subsequent Update")
	}
}

func TestApp_openHelp_UsesInjectedSlashRegistry(t *testing.T) {
	reg := slash.NewRegistry([]customcmd.Command{{
		Name:        "zzhelp",
		Description: "from app registry",
	}})
	app := New(streamBufMockProvider{}, "ollama/qwen3", nil, WithSlashRegistry(reg))
	m, _ := openHelp(app)
	opened, ok := m.(App)
	if !ok {
		t.Fatal("openHelp must return App")
	}
	found := false
	for _, c := range opened.overlay.HelpView.Commands() {
		if c.Name == "zzhelp" {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("help overlay must list injected /zzhelp")
	}
}

func TestApp_applyOverlayOutcome_WritesHelp(t *testing.T) {
	t.Parallel()

	app := New(streamBufMockProvider{}, "ollama/qwen3", nil)
	hv := tuilist.NewHelpModel(nil)
	got, cmd := app.applyOverlayOutcome(OverlayOutcome{Help: &hv})
	if cmd != nil {
		t.Fatal("open help has no cmd")
	}
	if !got.overlay.Showing(tuioverlay.Help) {
		t.Fatal("applyOverlayOutcome must push help")
	}
}

func TestApp_ValueModel_AliasesPointerHeldSubstates(t *testing.T) {
	t.Parallel()

	app := New(streamBufMockProvider{}, "ollama/qwen3", nil)
	overlayPtr, bash, perm, stream, focus, chrome := app.overlay, app.bash, app.perm, app.turn.Stream, app.focus, app.chrome
	if overlayPtr == nil || bash == nil || perm == nil || stream == nil || focus == nil || chrome == nil {
		t.Fatal("New must allocate pointer-held substates")
	}

	m, _ := app.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	next, ok := m.(App)
	if !ok {
		t.Fatal("App stays a value tea.Model")
	}
	if next.overlay != overlayPtr || next.bash != bash || next.perm != perm || next.turn.Stream != stream || next.focus != focus || next.chrome != chrome {
		t.Fatal("Update must alias pointer-held substates, not clone them")
	}
	if next.deps == nil || next.deps != app.deps {
		t.Fatal("Update must alias deps")
	}
	if next.sess == nil || next.sess != app.sess {
		t.Fatal("Update must alias sess")
	}
	if next.turn == nil || next.turn != app.turn {
		t.Fatal("Update must alias turn")
	}
}
