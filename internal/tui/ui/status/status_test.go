package status_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/theme"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/status"
)

func TestStatusModel_View_ContainsModel(t *testing.T) {
	m := status.NewStatusModel()
	m.SetSize(80)
	m.Model = "ollama/qwen3"

	v := m.View(theme.CatppuccinMocha)
	if !strings.Contains(v, "ollama/qwen3") {
		t.Errorf("expected model name in status view, got: %q", v)
	}
}

func TestStatusModel_View_UsesPassedPalette(t *testing.T) {
	t.Parallel()
	m := status.NewStatusModel()
	m.SetSize(80)
	m.Model = "ollama/qwen3"
	mocha := m.View(theme.CatppuccinMocha)
	nord := m.View(theme.Nord)
	if mocha == nord {
		t.Fatal("View(th) must use the passed palette, not a process-global Active()")
	}
}

func TestStatusModel_View_ContainsAgent(t *testing.T) {
	m := status.NewStatusModel()
	m.SetSize(80)
	m.Model = "test/model"
	m.Agent = "plan"

	v := m.View(theme.CatppuccinMocha)
	if !strings.Contains(v, "plan") {
		t.Errorf("expected agent name in status view, got: %q", v)
	}
}

func TestStatusModel_View_ShowsTokens(t *testing.T) {
	m := status.NewStatusModel()
	m.SetSize(80)
	m.Model = "test/model"
	m.Tokens = 12345

	v := m.View(theme.CatppuccinMocha)
	// 12345 → "12.3K"
	if !strings.Contains(v, "12.3K") {
		t.Errorf("expected formatted token count in status view, got: %q", v)
	}
}

func TestStatusModel_View_ShowsContextFillNotSessionTokens(t *testing.T) {
	m := status.NewStatusModel()
	m.SetSize(120)
	m.Model = "test/model"
	m.Tokens = 999_999 // cumulative session — must not drive ctx %
	m.ContextUsed = 12_345
	m.ContextWindow = 100_000

	v := m.View(theme.CatppuccinMocha)
	if !strings.Contains(v, "ctx:") {
		t.Fatalf("expected ctx indicator, got: %q", v)
	}
	if strings.Contains(v, "999") {
		t.Errorf("session total must not appear as ctx fill, got: %q", v)
	}
	if !strings.Contains(v, "12.3K") {
		t.Errorf("expected context-used in status view, got: %q", v)
	}
}

func TestStatusModel_View_EmptyWhenWidthZero(t *testing.T) {
	m := status.NewStatusModel()
	// SetSize NOT called → width = 0

	if got := m.View(theme.CatppuccinMocha); got != "" {
		t.Errorf("expected empty view when width=0, got %q", got)
	}
}

func TestStatusModel_View_ShowsDir(t *testing.T) {
	m := status.NewStatusModel()
	m.SetSize(120)
	m.Model = "test/model"
	m.Dir = "/home/user/projects/foo"
	m.DirDepth = 4

	v := m.View(theme.CatppuccinMocha)
	if !strings.Contains(v, "foo") {
		t.Errorf("expected directory in status view, got: %q", v)
	}
}

func TestStatusModel_View_TruncatesDeepDir(t *testing.T) {
	m := status.NewStatusModel()
	m.SetSize(160)
	m.Model = "test/model"
	m.Dir = filepath.Join(t.TempDir(), "a", "b", "c", "d", "e", "f", "g")
	m.DirDepth = 4

	v := m.View(theme.CatppuccinMocha)
	if !strings.Contains(v, "…") {
		t.Errorf("expected truncation ellipsis for deep path, got: %q", v)
	}
	// Last 4 segments must appear.
	for _, seg := range []string{"d", "e", "f", "g"} {
		if !strings.Contains(v, seg) {
			t.Errorf("expected segment %q in truncated path, got: %q", seg, v)
		}
	}
}

func TestStatusModel_View_HomeDirReplaced(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skip("cannot determine home dir")
	}
	m := status.NewStatusModel()
	m.SetSize(160)
	m.Model = "test/model"
	m.Dir = filepath.Join(home, "projects", "ulmi")
	m.DirDepth = 4

	v := m.View(theme.CatppuccinMocha)
	if strings.Contains(v, home) {
		t.Errorf("home dir should be replaced with ~, got: %q", v)
	}
	if !strings.Contains(v, "~") {
		t.Errorf("expected ~ in status view for home-relative dir, got: %q", v)
	}
}

func TestStatusModel_View_NoDirWhenEmpty(t *testing.T) {
	m := status.NewStatusModel()
	m.SetSize(80)
	m.Model = "test/model"
	// Dir intentionally left empty.

	v := m.View(theme.CatppuccinMocha)
	// No path separator should bleed in from the dir section.
	if strings.Contains(v, "…") {
		t.Errorf("unexpected ellipsis when Dir is empty, got: %q", v)
	}
}

func hintsState(opts ...func(*status.HintsState)) status.HintsState {
	s := status.HintsState{MouseEnabled: true, Width: 80}
	for _, o := range opts {
		o(&s)
	}
	return s
}

func TestHintsView_Streaming(t *testing.T) {
	hints := status.HintsView(hintsState(func(s *status.HintsState) { s.Streaming = true }), theme.CatppuccinMocha)
	if !strings.Contains(hints, "ctrl+c") {
		t.Errorf("hints should contain ctrl+c during streaming, got %q", hints)
	}
}

func TestHintsView_Normal(t *testing.T) {
	hints := status.HintsView(hintsState(), theme.CatppuccinMocha)
	for _, want := range []string{
		"ctrl+x: leader key",
		"ctrl+x h: help",
		"shift+tab: change mode",
		"ctrl+c: quit",
		"scroll: on",
	} {
		if !strings.Contains(hints, want) {
			t.Errorf("hints should contain %q when mouse is enabled, got %q", want, hints)
		}
	}
	leaderIdx := strings.Index(hints, "ctrl+x: leader key")
	scrollIdx := strings.Index(hints, "scroll: on")
	if leaderIdx < 0 || scrollIdx < 0 || leaderIdx > scrollIdx {
		t.Errorf("leader key should appear before scroll hints, got %q", hints)
	}
}

func TestHintsView_LeaderMode(t *testing.T) {
	hints := status.HintsView(hintsState(func(s *status.HintsState) { s.LeaderMode = true }), theme.CatppuccinMocha)
	if !strings.Contains(hints, "help") {
		t.Errorf("hints should show leader-mode bindings (h: help), got %q", hints)
	}
}

func TestHintsView_ShowModels(t *testing.T) {
	hints := status.HintsView(hintsState(func(s *status.HintsState) { s.ShowModels = true }), theme.CatppuccinMocha)
	if !strings.Contains(hints, "esc") {
		t.Errorf("hints should show esc when models picker is open, got %q", hints)
	}
}

func TestHintsView_ShowAgents(t *testing.T) {
	hints := status.HintsView(hintsState(func(s *status.HintsState) { s.ShowAgents = true }), theme.CatppuccinMocha)
	if !strings.Contains(hints, "esc") {
		t.Errorf("hints should show esc when agents picker is open, got %q", hints)
	}
}

func TestHintsView_Copied(t *testing.T) {
	hints := status.HintsView(hintsState(func(s *status.HintsState) { s.Copied = true }), theme.CatppuccinMocha)
	if !strings.Contains(hints, "copied") {
		t.Errorf("hints should show copied flash, got %q", hints)
	}
}

func TestHintsView_SelectMode(t *testing.T) {
	hints := status.HintsView(hintsState(func(s *status.HintsState) { s.MouseEnabled = false }), theme.CatppuccinMocha)
	for _, want := range []string{
		"ctrl+x: leader key",
		"ctrl+x h: help",
		"shift+tab: change mode",
		"ctrl+c: quit",
		"ctrl+s: scroll",
		"enter: send",
	} {
		if !strings.Contains(hints, want) {
			t.Errorf("hints should contain %q when mouse disabled, got %q", want, hints)
		}
	}
}

func TestHintsView_ExitConfirm(t *testing.T) {
	hints := status.HintsView(hintsState(func(s *status.HintsState) { s.ExitConfirm = true }), theme.CatppuccinMocha)
	if !strings.Contains(hints, "quit") {
		t.Errorf("hints should show quit confirmation prompt, got %q", hints)
	}
}

func TestHintsView_ShowRetry(t *testing.T) {
	hints := status.HintsView(hintsState(func(s *status.HintsState) { s.ShowRetry = true }), theme.CatppuccinMocha)
	if !strings.Contains(hints, "[r] retry") {
		t.Errorf("hints should show [r] retry when retry dialog is open, got %q", hints)
	}
}

func TestHintsView_ShowConfirm_ScrolledUp(t *testing.T) {
	hints := status.HintsView(hintsState(func(s *status.HintsState) {
		s.ShowConfirm = true
		s.ChatAtBottom = false
	}), theme.CatppuccinMocha)
	if !strings.Contains(hints, "scroll history") {
		t.Errorf("hints should mention scroll when confirm is open and chat is scrolled up, got %q", hints)
	}
}

func TestHintsView_ShowConfirm_AtBottom(t *testing.T) {
	hints := status.HintsView(hintsState(func(s *status.HintsState) {
		s.ShowConfirm = true
		s.ChatAtBottom = true
	}), theme.CatppuccinMocha)
	if strings.Contains(hints, "scroll history") {
		t.Errorf("hints should not mention scroll when chat is already at bottom, got %q", hints)
	}
}

func TestHintsView_Help(t *testing.T) {
	hints := status.HintsView(hintsState(func(s *status.HintsState) { s.ShowHelp = true }), theme.CatppuccinMocha)
	if !strings.Contains(hints, "esc") {
		t.Errorf("hints should show esc when help is open, got %q", hints)
	}
	if !strings.Contains(hints, "page") {
		t.Errorf("hints should mention page when help is open, got %q", hints)
	}
}

func TestHintsView_Details(t *testing.T) {
	hints := status.HintsView(hintsState(func(s *status.HintsState) { s.ShowDetails = true }), theme.CatppuccinMocha)
	if !strings.Contains(hints, "esc") {
		t.Errorf("hints should show esc when details is open, got %q", hints)
	}
}

func TestHintsView_ShowConfirm(t *testing.T) {
	hints := status.HintsView(hintsState(func(s *status.HintsState) { s.ShowConfirm = true }), theme.CatppuccinMocha)

	for _, want := range []string{"←→/tab", "enter: confirm", "y: allow", "n: deny"} {
		if !strings.Contains(hints, want) {
			t.Errorf("hints should contain %q when confirm is shown, got %q", want, hints)
		}
	}
}

func TestStatusModel_View_SubagentsRunning(t *testing.T) {
	m := status.NewStatusModel()
	m.SetSize(120)
	m.Model = "test/model"
	m.SubagentsRunning = 2

	v := m.View(theme.CatppuccinMocha)
	if !strings.Contains(v, "tasks:") || !strings.Contains(v, "2") {
		t.Errorf("expected sub-agent indicator, got: %q", v)
	}

	m.TickSpinner("⠋")
	v = m.View(theme.CatppuccinMocha)
	if !strings.Contains(v, "⠋ 2") {
		t.Errorf("expected spinner glyph in tasks indicator, got: %q", v)
	}

	m.SubagentsQueued = 3
	v = m.View(theme.CatppuccinMocha)
	if !strings.Contains(v, "2r/3q") {
		t.Errorf("expected running/queued breakdown, got: %q", v)
	}
}

func TestHintsView_BashRunning(t *testing.T) {
	hints := status.HintsView(hintsState(func(s *status.HintsState) {
		s.BashRunning = true
	}), theme.CatppuccinMocha)
	if !strings.Contains(hints, "/ps") {
		t.Errorf("hints should mention /ps, got %q", hints)
	}
	if strings.Contains(hints, "esc: abort") {
		t.Errorf("detached shells should not hint esc abort, got %q", hints)
	}
}

func TestHintsView_ToolRunning(t *testing.T) {
	hints := status.HintsView(hintsState(func(s *status.HintsState) {
		s.ToolRunning = true
		s.QueuedMessages = 2
	}), theme.CatppuccinMocha)
	if !strings.Contains(hints, "/tasks") {
		t.Errorf("hints should mention /tasks, got %q", hints)
	}
	if !strings.Contains(hints, "2 queued") {
		t.Errorf("hints should mention queued count, got %q", hints)
	}
	if !strings.Contains(hints, "↑ edit queue") {
		t.Errorf("hints should mention edit queue, got %q", hints)
	}
}

func TestHintsView_StreamingQueued(t *testing.T) {
	hints := status.HintsView(hintsState(func(s *status.HintsState) {
		s.Streaming = true
		s.QueuedMessages = 1
	}), theme.CatppuccinMocha)
	if !strings.Contains(hints, "1 queued") {
		t.Errorf("hints should mention queued count while streaming, got %q", hints)
	}
	if !strings.Contains(hints, "↑ edit queue") {
		t.Errorf("hints should mention edit queue while streaming, got %q", hints)
	}
	if !strings.Contains(hints, "tab: focus panels") {
		t.Errorf("hints should mention tab focus panels, got %q", hints)
	}
}

func TestHintsView_TaskPanelTabHint(t *testing.T) {
	hints := status.HintsView(hintsState(func(s *status.HintsState) {
		s.ShowTaskPanel = true
		s.Width = 160
	}), theme.CatppuccinMocha)
	if !strings.Contains(hints, "tab: focus panels") {
		t.Errorf("hints should mention tab focus when task panel open, got %q", hints)
	}
}

func TestStatusModel_View_MCPIndicator(t *testing.T) {
	m := status.NewStatusModel()
	m.SetSize(120)
	m.Model = "test/model"
	m.MCPTotal = 3
	m.MCPConnected = 2

	v := m.View(theme.CatppuccinMocha)
	if !strings.Contains(v, "mcp") {
		t.Errorf("expected 'mcp' in status view, got: %q", v)
	}
	if !strings.Contains(v, "2/3") {
		t.Errorf("expected '2/3' in status view, got: %q", v)
	}
}

func TestStatusModel_View_MCPIndicator_Hidden(t *testing.T) {
	m := status.NewStatusModel()
	m.SetSize(120)
	m.Model = "test/model"
	m.MCPTotal = 0
	m.MCPConnected = 0

	v := m.View(theme.CatppuccinMocha)
	if strings.Contains(v, "mcp") {
		t.Errorf("should not show MCP indicator when no servers, got: %q", v)
	}
}

func TestStatusModel_View_UsesPassedTheme(t *testing.T) {
	orig := theme.Active()
	theme.Set(theme.Nord)
	t.Cleanup(func() { theme.Set(orig) })

	m := status.NewStatusModel()
	m.SetSize(80)
	m.Model = "probe-model"

	dracula := m.View(theme.Dracula)
	nordView := m.View(theme.Nord)
	if dracula == nordView {
		t.Fatal("View must use the passed palette, not theme.Active()")
	}
	if theme.Active().Name != "nord" {
		t.Fatalf("View must not mutate Active: got %q", theme.Active().Name)
	}
}

func TestStatusModel_View_TwoPalettesParallel(t *testing.T) {
	t.Parallel()
	m := status.NewStatusModel()
	m.SetSize(80)
	m.Model = "probe-model"
	a := m.View(theme.Dracula)
	b := m.View(theme.Nord)
	if a == b {
		t.Fatal("two palettes must not produce identical status views")
	}
}
