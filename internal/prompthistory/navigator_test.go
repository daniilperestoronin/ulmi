package prompthistory_test

import (
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/prompthistory"
)

func TestNavigator_UpDownDraft(t *testing.T) {
	n := prompthistory.NewNavigator()
	n.SetEntries([]string{"newest", "older", "oldest"})

	text, ok := n.Up("draft here")
	if !ok || text != "newest" {
		t.Fatalf("first up: text=%q ok=%v", text, ok)
	}
	if !n.Browsing() {
		t.Fatal("expected browsing")
	}

	text, ok = n.Up("ignored")
	if !ok || text != "older" {
		t.Fatalf("second up: text=%q ok=%v", text, ok)
	}

	text, ok = n.Down()
	if !ok || text != "newest" {
		t.Fatalf("down: text=%q ok=%v", text, ok)
	}

	text, ok = n.Down()
	if !ok || text != "draft here" {
		t.Fatalf("restore draft: text=%q ok=%v", text, ok)
	}
	if n.Browsing() {
		t.Fatal("expected not browsing after draft restore")
	}
}

func TestNavigator_PushDedupe(t *testing.T) {
	n := prompthistory.NewNavigator()
	n.Push("a")
	n.Push("a")
	n.Push("b")
	got := n.Entries()
	if len(got) != 2 || got[0] != "b" || got[1] != "a" {
		t.Fatalf("got %#v", got)
	}
}

func TestSearch_DedupeAndQuery(t *testing.T) {
	entries := []string{"fix auth", "refactor", "fix auth", "Fix Auth"}
	got := prompthistory.Search(entries, "auth")
	if len(got) != 2 {
		t.Fatalf("len=%d, want 2: %#v", len(got), got)
	}
	if got[0] != "fix auth" || got[1] != "Fix Auth" {
		t.Fatalf("got %#v", got)
	}
}
