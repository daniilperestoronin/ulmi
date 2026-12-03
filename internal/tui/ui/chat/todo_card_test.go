package chat_test

import (
	"strings"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/theme"

	"github.com/charmbracelet/x/ansi"

	"github.com/daniilperestoronin/ulmi/internal/tui/ui/chat"
)

func TestChatModel_TodoCard_ShowsListWithIcons(t *testing.T) {
	t.Parallel()

	body := `[{"id":"1","content":"Fix login redirect","status":"completed"},` +
		`{"id":"2","content":"Implement auth middleware","status":"in_progress"},` +
		`{"id":"3","content":"Add rate limiting","status":"pending"}]`

	m := chat.NewChatModel()
	m.SetSize(80, 30)
	m.AddMessage("tool", "✓ todo_write:\n"+body)

	plain := ansi.Strip(m.View(theme.CatppuccinMocha))
	for _, want := range []string{
		"Todo · 1/3 done",
		"Fix login redirect",
		"Implement auth middleware",
		"Add rate limiting",
		"○",
		"●",
		"✓",
	} {
		if !strings.Contains(plain, want) {
			t.Errorf("todo card missing %q in:\n%s", want, plain)
		}
	}
	for _, border := range []string{"╭", "╰", "╯", "╮"} {
		if strings.Contains(plain, border) {
			t.Errorf("todo list should not have card border %q in:\n%s", border, plain)
		}
	}
}

func TestChatModel_TodoCard_EmptyList(t *testing.T) {
	t.Parallel()

	m := chat.NewChatModel()
	m.SetSize(80, 20)
	m.AddMessage("tool", "✓ todo_write:\n[]")

	plain := ansi.Strip(m.View(theme.CatppuccinMocha))
	if !strings.Contains(plain, "Todo list cleared") {
		t.Errorf("expected cleared header, got:\n%s", plain)
	}
	if !strings.Contains(plain, "(no items)") {
		t.Errorf("expected empty placeholder, got:\n%s", plain)
	}
}

func TestChatModel_TodoCard_CancelledItem(t *testing.T) {
	t.Parallel()

	body := `[{"id":"1","content":"Dropped feature","status":"cancelled"}]`
	m := chat.NewChatModel()
	m.SetSize(80, 20)
	m.AddMessage("tool", "✓ todo_write:\n"+body)

	plain := ansi.Strip(m.View(theme.CatppuccinMocha))
	if !strings.Contains(plain, "Dropped feature") {
		t.Errorf("expected cancelled item content, got:\n%s", plain)
	}
	if !strings.Contains(plain, "⊘") {
		t.Errorf("expected cancelled icon, got:\n%s", plain)
	}
}

func TestChatModel_TodoCard_ErrorFallback(t *testing.T) {
	t.Parallel()

	m := chat.NewChatModel()
	m.SetSize(80, 20)
	m.AddMessage("tool", "⚠ todo_write:\ninvalid status")

	plain := ansi.Strip(m.View(theme.CatppuccinMocha))
	if !strings.Contains(plain, "invalid status") {
		t.Errorf("expected error body, got:\n%s", plain)
	}
}
