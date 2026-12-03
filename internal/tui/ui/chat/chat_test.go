package chat_test

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lucasb-eyer/go-colorful"

	"github.com/daniilperestoronin/ulmi/internal/theme"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/daniilperestoronin/ulmi/internal/tui/ui/chat"
)

func TestChatModel_View_UsesArgumentThemeNotActive(t *testing.T) {
	theme.Set(theme.Nord)
	t.Cleanup(func() { theme.Set(theme.CatppuccinMocha) })

	m := chat.NewChatModel()
	m.SetSize(80, 20)
	m.AddMessage("user", "Hello!")

	view := m.View(theme.CatppuccinMocha)
	mocha := chatTruecolorFg(theme.CatppuccinMocha.Primary)
	nord := chatTruecolorFg(theme.Nord.Primary)
	if !strings.Contains(view, mocha) {
		t.Fatalf("View(Mocha) must use mocha primary, got:\n%s", view)
	}
	if strings.Contains(view, nord) {
		t.Fatal("View(Mocha) must not paint Nord from theme.Active()")
	}
}

func chatTruecolorFg(hex string) string {
	c, err := colorful.Hex(hex)
	if err != nil {
		return ""
	}
	r, g, b := c.RGB255()
	return fmt.Sprintf("38;2;%d;%d;%d", r, g, b)
}

func TestChatModel_AddMessage_UserAndAssistant(t *testing.T) {
	m := chat.NewChatModel()
	m.SetSize(80, 20)

	m.AddMessage("user", "Hello!")
	m.AddMessage("assistant", "Hi there!")

	v := m.View(theme.CatppuccinMocha)
	if !strings.Contains(v, "You") {
		t.Errorf("expected 'You' label in chat view, got: %q", v)
	}
	if !strings.Contains(v, "Assistant") {
		t.Errorf("expected 'Assistant' label in chat view, got: %q", v)
	}
}

func TestChatModel_SetLastAssistantUsage_RendersFooter(t *testing.T) {
	m := chat.NewChatModel()
	m.SetSize(80, 20)
	m.AddMessage("assistant", "Done.")
	m.SetLastAssistantUsage("tokens: 1.2k↑ 300↓ · $0.0042")

	plain := ansi.Strip(m.View(theme.CatppuccinMocha))
	if !strings.Contains(plain, "tokens: 1.2k↑") || !strings.Contains(plain, "$0.0042") {
		t.Errorf("expected usage footer in view, got: %q", plain)
	}
}

func TestChatModel_ApplyTurnUsageLines_Ordered(t *testing.T) {
	m := chat.NewChatModel()
	m.SetSize(80, 20)
	m.AddMessage("assistant", "first")
	m.AddMessage("tool", "✓ bash")
	m.AddMessage("assistant", "second")
	m.ApplyTurnUsageLines([]string{"10↑ 1↓", "20↑ 2↓"})

	plain := ansi.Strip(m.View(theme.CatppuccinMocha))
	if !strings.Contains(plain, "10↑") || !strings.Contains(plain, "20↑") {
		t.Errorf("expected both footers, got: %q", plain)
	}
}

func TestChatModel_SetLastAssistantUsage_NoAssistantNoPanic(_ *testing.T) {
	m := chat.NewChatModel()
	m.SetLastAssistantUsage("noop")
}

func TestChatModel_ExitTranscript_Empty(t *testing.T) {
	m := chat.NewChatModel()
	if got := m.ExitTranscript(); got != "" {
		t.Errorf("ExitTranscript(): want empty, got %q", got)
	}
}

func TestChatModel_ExitTranscript_IncludesMessages(t *testing.T) {
	m := chat.NewChatModel()
	m.SetSize(80, 20)
	m.AddMessage("user", "Hello!")
	m.AddMessage("assistant", "Hi there!")
	m.AddMessage("tool", "✓ ls: .\nREADME.md")

	plain := ansi.Strip(m.ExitTranscript())
	for _, want := range []string{"You", "Hello!", "Assistant", "Hi there!", "README.md"} {
		if !strings.Contains(plain, want) {
			t.Errorf("ExitTranscript(): missing %q in %q", want, plain)
		}
	}
}

func TestChatModel_ExitTranscript_OmitsSpinnerAndConfirm(t *testing.T) {
	m := chat.NewChatModel()
	m.SetSize(80, 20)
	m.AddMessage("user", "Hello!")
	m.SetSpinning(true)
	m.SetInlineConfirm("Allow write? [y/n]")

	plain := ansi.Strip(m.ExitTranscript())
	if !strings.Contains(plain, "Hello!") {
		t.Errorf("ExitTranscript(): missing user message, got %q", plain)
	}
	if strings.Contains(plain, "Allow write?") {
		t.Errorf("ExitTranscript(): must omit inline confirm, got %q", plain)
	}
	if strings.Contains(plain, "waiting") {
		t.Errorf("ExitTranscript(): must omit spinner waiting text, got %q", plain)
	}
}

func TestChatModel_LabeledMessages_HasBlankLineBefore(t *testing.T) {
	tests := []struct {
		name  string
		label string
		setup func(*chat.ChatModel)
	}{
		{
			name:  "assistant after user",
			label: "Assistant",
			setup: func(m *chat.ChatModel) {
				m.AddMessage("user", "Hello!")
				m.AddMessage("assistant", "Hi!")
			},
		},
		{
			name:  "assistant after tool",
			label: "Assistant",
			setup: func(m *chat.ChatModel) {
				m.AddMessage("tool", "✓ ls: .\nREADME.md")
				m.AddMessage("assistant", "Done")
			},
		},
		{
			name:  "user after assistant",
			label: "You",
			setup: func(m *chat.ChatModel) {
				m.AddMessage("assistant", "Any questions?")
				m.AddMessage("user", "Thanks!")
			},
		},
		{
			name:  "user after tool",
			label: "You",
			setup: func(m *chat.ChatModel) {
				m.AddMessage("tool", "✦ Theme: ayu-dark")
				m.AddMessage("user", "Thanks!")
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Helper()
			m := chat.NewChatModel()
			m.SetSize(80, 20)
			tt.setup(&m)

			lines := strings.Split(ansi.Strip(m.View(theme.CatppuccinMocha)), "\n")
			labelIdx := -1
			for i, line := range lines {
				if strings.Contains(line, tt.label) {
					labelIdx = i
					break
				}
			}
			if labelIdx <= 0 {
				t.Fatalf("expected %q label in view, got lines: %q", tt.label, lines)
			}
			if strings.TrimSpace(lines[labelIdx-1]) != "" {
				t.Errorf("expected blank line before %q, got %q", tt.label, lines[labelIdx-1])
			}
		})
	}
}

func TestChatModel_AppendToLast_AccumulatesTokens(t *testing.T) {
	m := chat.NewChatModel()
	m.SetSize(80, 20)

	m.AddMessage("assistant", "")
	m.AppendToLast("Hello")
	m.AppendToLast(" World")

	v := m.View(theme.CatppuccinMocha)
	plain := ansi.Strip(v)
	if !strings.Contains(plain, "Hello World") {
		t.Errorf("expected accumulated content in chat view, got: %q", plain)
	}
}

func TestChatModel_AppendThinkingToLast_RendersThinkingBlock(t *testing.T) {
	m := chat.NewChatModel()
	m.SetSize(80, 20)

	m.AddMessage("assistant", "")
	m.AppendThinkingToLast("step one")
	m.AppendToLast("Final answer")

	v := ansi.Strip(m.View(theme.CatppuccinMocha))
	if !strings.Contains(v, "Thinking") {
		t.Errorf("expected Thinking label, got: %q", v)
	}
	if !strings.Contains(v, "step one") {
		t.Errorf("expected thinking content, got: %q", v)
	}
	if !strings.Contains(v, "Final answer") {
		t.Errorf("expected answer content, got: %q", v)
	}
}

func TestChatModel_EmptyState_ShowsPlaceholder(t *testing.T) {
	m := chat.NewChatModel()
	m.SetSize(80, 20)

	v := ansi.Strip(m.View(theme.CatppuccinMocha))
	if !strings.Contains(v, "Start a conversation") {
		t.Fatalf("expected empty-state placeholder, got: %q", v)
	}
	if !strings.Contains(v, "terminal AI agent") {
		t.Fatalf("expected splash tagline, got: %q", v)
	}
}

func TestChatModel_View_EmptyStateShowsLogo(t *testing.T) {
	m := chat.NewChatModel()
	m.SetSize(80, 20)

	view := ansi.Strip(m.View(theme.CatppuccinMocha))
	var logoLines []string
	for _, line := range strings.Split(view, "\n") {
		line = strings.TrimSpace(line)
		if strings.ContainsAny(line, "╻┃┗") {
			logoLines = append(logoLines, line)
		}
	}
	const want = "╻ ╻╻  ┏┳┓╻\n┃ ┃┃  ┃┃┃┃\n┗━┛┗━╸╹ ╹╹"
	if got := strings.Join(logoLines, "\n"); got != want {
		t.Fatalf("logo = %q, want %q", got, want)
	}
}

func TestChatModel_EmptyState_CentersSplash(t *testing.T) {
	m := chat.NewChatModel()
	const width, height = 80, 24
	m.SetSize(width, height)

	lines := strings.Split(ansi.Strip(m.View(theme.CatppuccinMocha)), "\n")
	if len(lines) < height {
		t.Fatalf("expected at least %d lines, got %d", height, len(lines))
	}

	var contentLines []int
	for i, line := range lines {
		if strings.TrimSpace(line) != "" {
			contentLines = append(contentLines, i)
		}
	}
	if len(contentLines) == 0 {
		t.Fatal("expected non-empty splash content")
	}

	first, last := contentLines[0], contentLines[len(contentLines)-1]
	topPad := first
	bottomPad := height - 1 - last
	if topPad < 2 || bottomPad < 2 {
		t.Fatalf("expected vertical centering, topPad=%d bottomPad=%d", topPad, bottomPad)
	}
	if absInt(topPad-bottomPad) > 1 {
		t.Fatalf("vertical padding imbalance: top=%d bottom=%d", topPad, bottomPad)
	}

	// Block left edge is the minimum leading pad across content lines.
	blockLeft := -1
	maxRight := 0
	for _, i := range contentLines {
		runes := []rune(strings.TrimRight(lines[i], " "))
		left := len(runes) - len([]rune(strings.TrimLeft(string(runes), " ")))
		if blockLeft < 0 || left < blockLeft {
			blockLeft = left
		}
		if len(runes) > maxRight {
			maxRight = len(runes)
		}
	}
	rightPad := width - maxRight
	if blockLeft < 2 || rightPad < 2 {
		t.Fatalf("expected horizontal centering, left=%d right=%d", blockLeft, rightPad)
	}
	if absInt(blockLeft-rightPad) > 2 {
		t.Fatalf("horizontal padding imbalance: left=%d right=%d", blockLeft, rightPad)
	}
}

func absInt(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

func TestChatModel_ScrollPercent_StartAtBottom(t *testing.T) {
	m := chat.NewChatModel()
	m.SetSize(80, 20)

	m.AddMessage("user", "hello")
	// after adding, viewport should be at bottom (100%)
	pct := m.ScrollPercent()
	if pct < 0.99 {
		t.Errorf("expected scroll at bottom (≥ 0.99), got %v", pct)
	}
}

func TestChatModel_Update_PgUpScrollsAwayFromBottom(t *testing.T) {
	m := chat.NewChatModel()
	m.SetSize(80, 8)
	for range 30 {
		m.AddMessage("user", strings.Repeat("history line ", 8))
	}
	if !m.AtBottom() {
		t.Fatal("expected at bottom after filling the viewport")
	}
	m = scrollChatPageUp(m)
	if m.AtBottom() {
		t.Fatal("Update(PgUp) must scroll the viewport away from the bottom")
	}
}

func TestChatModel_TickSpinner_PreservesScrollWhenNotAtBottom(t *testing.T) {
	t.Helper()

	m := chat.NewChatModel()
	m.SetSize(80, 8)

	for i := 0; i < 30; i++ {
		m.AddMessage("user", strings.Repeat("history line ", 8))
	}

	m.SetSpinning(true)

	for range 5 {
		m = scrollChatPageUp(m)
	}

	before := m.ScrollPercent()
	if before >= 0.99 {
		t.Fatalf("expected scroll away from bottom before spinner tick, got %v", before)
	}

	m.TickSpinner("|")

	after := m.ScrollPercent()
	if after >= 0.99 {
		t.Errorf("spinner tick should not force scroll to bottom, before=%v after=%v", before, after)
	}
}

func scrollChatPageUp(m chat.ChatModel) chat.ChatModel {
	msg := tea.KeyPressMsg(tea.Key{Code: tea.KeyPgUp})
	updated, _ := m.Update(msg)
	return updated
}

func TestChatModel_ToolRunningShowsProgress(t *testing.T) {
	m := chat.NewChatModel()
	m.SetSize(100, 20)
	m.AddMessage("tool", "⚒ task implementer · grade-test")
	m.SetToolRunning(true, "implementing · round 1/2")
	m.TickSpinner("⠋")
	out := m.View(theme.CatppuccinMocha)
	plain := ansi.Strip(out)
	if !strings.Contains(plain, "implementing") {
		t.Fatalf("expected progress in view, got %q", plain)
	}
	if !strings.Contains(plain, "task implementer") {
		t.Fatalf("expected tool label in view, got %q", plain)
	}
}

func TestChatModel_TickSpinner_RefreshesToolRunningLine(t *testing.T) {
	m := chat.NewChatModel()
	m.SetSize(100, 20)
	m.AddMessage("tool", "⚒ task explore · Explore package")
	m.SetToolRunning(true, "running…")
	// spinning stays false during tool runs (see beginToolRun).
	m.TickSpinner("AAA")
	if !strings.Contains(ansi.Strip(m.View(theme.CatppuccinMocha)), "AAA") {
		t.Fatal("tool-running spinner frame should appear after TickSpinner")
	}
	m.TickSpinner("BBB")
	plain := ansi.Strip(m.View(theme.CatppuccinMocha))
	if !strings.Contains(plain, "BBB") {
		t.Fatalf("expected updated spinner frame BBB, got %q", plain)
	}
	if strings.Contains(plain, "AAA") {
		t.Fatal("stale spinner frame AAA should be gone after next tick")
	}
}

func TestChatModel_ToolMessage(t *testing.T) {
	m := chat.NewChatModel()
	m.SetSize(80, 20)

	m.AddMessage("tool", "⚠ Error occurred")

	v := m.View(theme.CatppuccinMocha)
	if !strings.Contains(v, "Error occurred") {
		t.Errorf("expected tool error content in chat view, got: %q", v)
	}
	if strings.Contains(v, "Tool") {
		t.Errorf("tool messages should not show a Tool label, got: %q", v)
	}
}

func TestChatModel_BashCard_UsesConfiguredShell(t *testing.T) {
	m := chat.NewChatModel()
	m.SetShellName("fish")
	m.SetSize(80, 20)
	m.AddMessage("tool", "✓ bash: echo test\nok")

	plain := ansi.Strip(m.View(theme.CatppuccinMocha))
	if !strings.Contains(plain, "fish") {
		t.Errorf("expected configured shell in bash card, got: %q", plain)
	}
}

func TestChatModel_BashCard_ShowsFullOutput(t *testing.T) {
	m := chat.NewChatModel()
	m.SetToolOutputCompact(false)
	m.SetSize(80, 40)

	lines := make([]string, 30)
	for i := range lines {
		lines[i] = fmt.Sprintf("line-%d", i+1)
	}
	body := strings.Join(lines, "\n")
	m.AddMessage("tool", "✓ bash: echo test\n"+body)

	plain := ansi.Strip(m.View(theme.CatppuccinMocha))
	if !strings.Contains(plain, "line-1") {
		t.Errorf("expected first line in bash card, output appears truncated")
	}
	if !strings.Contains(plain, "line-30") {
		t.Errorf("expected last line in full-mode bash card")
	}
	if strings.Contains(plain, "more lines") {
		t.Errorf("bash card should not truncate output in full mode")
	}
}

func TestChatModel_BashCard_CompactTruncates(t *testing.T) {
	m := chat.NewChatModel()
	m.SetSize(80, 40)

	lines := make([]string, 30)
	for i := range lines {
		lines[i] = fmt.Sprintf("line-%d", i+1)
	}
	body := strings.Join(lines, "\n")
	m.AddMessage("tool", "✓ bash: echo test\n"+body)

	plain := ansi.Strip(m.View(theme.CatppuccinMocha))
	if !strings.Contains(plain, "line-1") {
		t.Fatalf("expected preview start in compact bash card, got: %q", plain)
	}
	if strings.Contains(plain, "line-30") {
		t.Errorf("compact bash card should hide later lines")
	}
	if !strings.Contains(plain, "more lines") {
		t.Errorf("expected truncation footer in compact bash card")
	}
}

func TestChatModel_BashCard_ExpandShowsFull(t *testing.T) {
	m := chat.NewChatModel()
	m.SetSize(80, 40)

	lines := make([]string, 20)
	for i := range lines {
		lines[i] = fmt.Sprintf("line-%d", i+1)
	}
	m.AddMessage("tool", "✓ bash: echo test\n"+strings.Join(lines, "\n"))

	if !m.ExpandVisibleOrLast() {
		t.Fatal("expected ExpandVisibleOrLast to succeed")
	}
	plain := ansi.Strip(m.View(theme.CatppuccinMocha))
	if !strings.Contains(plain, "line-20") {
		t.Errorf("expanded bash card should show full output, got: %q", plain)
	}
}

func TestChatModel_BashCard_ErrorNotTruncated(t *testing.T) {
	m := chat.NewChatModel()
	m.SetSize(80, 40)

	lines := make([]string, 20)
	for i := range lines {
		lines[i] = fmt.Sprintf("err-%d", i+1)
	}
	m.AddMessage("tool", "⚠ bash: bad\n"+strings.Join(lines, "\n"))

	plain := ansi.Strip(m.View(theme.CatppuccinMocha))
	if !strings.Contains(plain, "err-20") {
		t.Errorf("error bash output should not be truncated, got: %q", plain)
	}
	if strings.Contains(plain, "more lines") {
		t.Errorf("error bash card should not show truncation footer")
	}
}

func TestChatModel_ReadCard_SyntaxHighlight(t *testing.T) {
	m := chat.NewChatModel()
	m.SetSize(80, 24)

	body := "1|#!/bin/bash\n2|if [ -d \"venv\" ]; then\n3|  echo \"hello\"\n4|fi"
	m.AddMessage("tool", "✓ read: run_app.sh\n"+body)

	v := m.View(theme.CatppuccinMocha)
	plain := ansi.Strip(v)
	if !strings.Contains(plain, "#!/bin/bash") {
		t.Fatalf("expected bash content in read card, got: %q", plain)
	}
	if v == plain {
		t.Fatal("expected syntax highlighting ANSI codes in read card")
	}
}

func TestChatModel_EditCard_SyntaxHighlightWithBackground(t *testing.T) {
	m := chat.NewChatModel()
	m.SetSize(80, 24)

	diff := "--- run_app.sh\n+++ run_app.sh\n" +
		"- info \"Запуск приложения ($APP_MODULE)...\"\n" +
		"+ info \"Запуск приложения ($APP_MODULE)...\"\n" +
		"+ \n"
	m.AddMessage("tool", "✓ edit: run_app.sh\n"+diff)

	v := m.View(theme.CatppuccinMocha)
	plain := ansi.Strip(v)
	if !strings.Contains(plain, "+ info") || !strings.Contains(plain, "- info") {
		t.Fatalf("expected diff lines in view, got: %q", plain)
	}
	if v == plain {
		t.Fatal("expected syntax highlighting ANSI codes in edit diff card")
	}
	if !strings.Contains(v, "\x1b[48;") {
		t.Fatal("expected diff background ANSI codes in edit diff card")
	}
}

func TestChatModel_EditCard_ShowsOpenHint(t *testing.T) {
	m := chat.NewChatModel()
	m.SetCwd(t.TempDir())
	m.SetSize(80, 24)

	diff := "--- internal/foo.go\n+++ internal/foo.go\n@@ -1,1 +1,2 @@\n line\n+added\n"
	m.AddMessage("tool", "✓ edit: internal/foo.go\n"+diff)

	v := m.View(theme.CatppuccinMocha)
	if !strings.Contains(ansi.Strip(v), "open in editor") {
		t.Errorf("expected open in editor hint in edit card, got: %q", ansi.Strip(v))
	}

	path, line, ok := m.VisibleOpenTarget()
	if !ok {
		t.Fatal("expected a visible open target")
	}
	if !strings.HasSuffix(path, filepath.Join("internal", "foo.go")) {
		t.Errorf("path: got %q", path)
	}
	if line != 1 {
		t.Errorf("line: got %d, want 1", line)
	}
}

// TestChatModel_OpenTarget_OffsetAcrossMessages guards the block cache's
// relative→absolute line-offset stitching: an open target on a card that is not
// the first message must still hit-test correctly.
func TestChatModel_OpenTarget_OffsetAcrossMessages(t *testing.T) {
	m := chat.NewChatModel()
	m.SetCwd(t.TempDir())
	m.SetSize(80, 40)

	m.AddMessage("user", "Please edit the file")
	m.AddMessage("assistant", "Sure, here is the change:\n\nIt updates the handler.")
	m.AddMessage("tool", "⚒ edit internal/foo.go")
	diff := "--- internal/foo.go\n+++ internal/foo.go\n@@ -10,1 +10,2 @@\n line\n+added\n"
	m.AddMessage("tool", "✓ edit: internal/foo.go\n"+diff)

	path, line, ok := m.VisibleOpenTarget()
	if !ok {
		t.Fatal("expected a visible open target on the later card")
	}
	if !strings.HasSuffix(path, filepath.Join("internal", "foo.go")) {
		t.Errorf("path: got %q", path)
	}

	var hit bool
	for y := 1; y < 1+40; y++ {
		for x := 30; x < 78; x++ {
			if p, l, ok := m.HitOpenFile(x, y); ok {
				hit = true
				if p != path || l != line {
					t.Errorf("hit mismatch: got (%q,%d) want (%q,%d)", p, l, path, line)
				}
			}
		}
	}
	if !hit {
		t.Fatal("expected a mouse hit on the open-in-editor hint of a non-first message")
	}
}

// TestChatModel_SetLastAssistantText_InvalidatesCache verifies that editing a
// cached message re-renders it rather than serving stale content.
func TestChatModel_SetLastAssistantText_InvalidatesCache(t *testing.T) {
	m := chat.NewChatModel()
	m.SetSize(80, 20)

	m.AddMessage("assistant", "original answer")
	_ = m.View(theme.CatppuccinMocha) // populate the block cache
	m.SetLastAssistantText("revised answer")

	plain := ansi.Strip(m.View(theme.CatppuccinMocha))
	if !strings.Contains(plain, "revised answer") {
		t.Errorf("expected revised text after edit, got: %q", plain)
	}
	if strings.Contains(plain, "original answer") {
		t.Errorf("stale cached text should be gone, got: %q", plain)
	}
}

// TestChatModel_StreamFinalizeThenTick keeps a finalized reply stable across a
// non-streaming spinner tick (cached), preserving its full content.
func TestChatModel_StreamFinalizeThenTick(t *testing.T) {
	m := chat.NewChatModel()
	m.SetSize(80, 20)

	m.AddMessage("assistant", "")
	m.SetSpinning(true)
	m.AppendToLast("Hello ")
	m.AppendToLast("world")
	m.SetSpinning(false)

	before := ansi.Strip(m.View(theme.CatppuccinMocha))
	m.TickSpinner("|")
	after := ansi.Strip(m.View(theme.CatppuccinMocha))

	if before != after {
		t.Errorf("finalized reply changed on idle tick:\nbefore=%q\nafter=%q", before, after)
	}
	if !strings.Contains(after, "Hello world") {
		t.Errorf("expected full finalized reply, got: %q", after)
	}
}

// TestChatModel_ExpandInvalidatesSingleMessage checks that expanding one tool
// card does not corrupt a neighbouring card's open target (offset stitching).
func TestChatModel_ExpandInvalidatesSingleMessage(t *testing.T) {
	m := chat.NewChatModel()
	m.SetCwd(t.TempDir())
	m.SetSize(80, 40)

	lines := make([]string, 20)
	for i := range lines {
		lines[i] = fmt.Sprintf("out-%d", i+1)
	}
	m.AddMessage("tool", "✓ bash: echo test\n"+strings.Join(lines, "\n"))
	diff := "--- internal/foo.go\n+++ internal/foo.go\n@@ -1,1 +1,2 @@\n line\n+added\n"
	m.AddMessage("tool", "✓ edit: internal/foo.go\n"+diff)
	_ = m.View(theme.CatppuccinMocha) // warm cache

	if !m.ExpandVisibleOrLast() { // expands the bash card, shifting later lines
		t.Fatal("expected expand to succeed")
	}

	path, _, ok := m.VisibleOpenTarget()
	if !ok || !strings.HasSuffix(path, filepath.Join("internal", "foo.go")) {
		t.Fatalf("edit card open target lost after expanding neighbour: ok=%v path=%q", ok, path)
	}
	if !strings.Contains(ansi.Strip(m.View(theme.CatppuccinMocha)), "out-20") {
		t.Errorf("expected expanded bash output to show all lines")
	}
}

func leadingSpaces(s string) int {
	plain := ansi.Strip(s)
	for i, r := range plain {
		if r != ' ' && r != '\t' {
			return i
		}
	}
	return len(plain)
}

func TestChatModel_AssistantText_AlignsWithToolOutput(t *testing.T) {
	m := chat.NewChatModel()
	m.SetSize(80, 24)

	long := "I'll help you create a Python HTTP server with the following features: routing, middleware, static files, and graceful shutdown handling."
	m.AddMessage("assistant", long+"\n\nLet me first create the file with the provided code:")
	m.AddMessage("tool", "⚒ write server.py")
	m.AddMessage("tool", "✓ write: server.py\nWritten 3612 bytes to server.py")

	const wantIndent = 2
	plainLines := strings.Split(ansi.Strip(m.View(theme.CatppuccinMocha)), "\n")

	var sawAssistantText, sawToolCall bool
	for _, line := range plainLines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || trimmed == "Assistant" {
			continue
		}
		switch {
		case strings.HasPrefix(trimmed, "I'll help") ||
			strings.HasPrefix(trimmed, "routing,") ||
			strings.HasPrefix(trimmed, "Let me first"):
			sawAssistantText = true
			if indent := leadingSpaces(line); indent != wantIndent {
				t.Errorf("assistant line %q indent=%d, want %d", trimmed, indent, wantIndent)
			}
		case strings.HasPrefix(trimmed, "⚒ write"):
			sawToolCall = true
			if indent := leadingSpaces(line); indent != wantIndent {
				t.Errorf("tool call indent=%d, want %d", indent, wantIndent)
			}
		case strings.HasPrefix(trimmed, "╭"):
			if indent := leadingSpaces(line); indent != wantIndent {
				t.Errorf("tool card indent=%d, want %d", indent, wantIndent)
			}
		}
	}

	if !sawAssistantText {
		t.Fatal("expected wrapped assistant text in view")
	}
	if !sawToolCall {
		t.Fatal("expected tool call in view")
	}
}

func TestChatModel_HitOpenFile_OnHint(t *testing.T) {
	m := chat.NewChatModel()
	m.SetCwd(t.TempDir())
	m.SetSize(80, 24)

	diff := "--- internal/foo.go\n+++ internal/foo.go\n@@ -10,1 +10,2 @@\n line\n+added\n"
	m.AddMessage("tool", "✓ edit: internal/foo.go\n"+diff)

	path, line, ok := m.VisibleOpenTarget()
	if !ok {
		t.Fatal("expected visible target")
	}

	for y := 1; y < 1+8; y++ {
		for x := 40; x < 78; x++ {
			if p, l, hit := m.HitOpenFile(x, y); hit {
				if p != path {
					t.Errorf("hit path: got %q, want %q", p, path)
				}
				if l != line {
					t.Errorf("hit line: got %d, want %d", l, line)
				}
				return
			}
		}
	}
	t.Fatal("expected mouse hit on open in editor hint")
}
