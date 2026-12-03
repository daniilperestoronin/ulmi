package tui

import (
	"testing"
	"time"

	"github.com/daniilperestoronin/ulmi/internal/llm"
	"github.com/daniilperestoronin/ulmi/internal/session"
	"github.com/daniilperestoronin/ulmi/internal/tui/proj"
	tuilist "github.com/daniilperestoronin/ulmi/internal/tui/ui/list"
)

func TestSessionItemFrom_CopiesDisplayFields(t *testing.T) {
	t.Parallel()
	updated := time.Date(2026, 8, 1, 12, 0, 0, 0, time.UTC)
	got := proj.SessionItemFrom(&session.Session{
		ID:        "sess-1",
		Title:     "Fix overlay",
		Model:     "mock/model",
		Agent:     "coder",
		UpdatedAt: updated,
		Messages:  []llm.Message{{Role: llm.RoleUser, Content: "hi"}, {Role: llm.RoleAssistant, Content: "ok"}},
	})
	if got.ID != "sess-1" || got.Title != "Fix overlay" || got.Model != "mock/model" || got.Agent != "coder" {
		t.Fatalf("got %+v", got)
	}
	if !got.UpdatedAt.Equal(updated) {
		t.Fatalf("UpdatedAt = %v", got.UpdatedAt)
	}
	if got.MessageCount != 2 {
		t.Fatalf("MessageCount = %d", got.MessageCount)
	}
}

func TestSessionItemFrom_Nil(t *testing.T) {
	t.Parallel()
	if got := proj.SessionItemFrom(nil); got != (tuilist.SessionItem{}) {
		t.Fatalf("nil session = %+v", got)
	}
}

func TestSessionItemsFrom_SkipsNil(t *testing.T) {
	t.Parallel()
	got := proj.SessionItemsFrom([]*session.Session{nil, {ID: "a", Title: "t"}})
	if len(got) != 1 || got[0].ID != "a" {
		t.Fatalf("got %+v", got)
	}
	if proj.SessionItemsFrom(nil) != nil {
		t.Fatal("nil slice must map to nil")
	}
}
