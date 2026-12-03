package skill_test

import (
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/skill"
)

func TestParseMentions_Single(t *testing.T) {
	got := skill.ParseMentions("$go-testing review tests")
	if len(got) != 1 || got[0] != "go-testing" {
		t.Fatalf("ParseMentions = %v", got)
	}
}

func TestParseMentions_Multiple(t *testing.T) {
	got := skill.ParseMentions("Use $api and $go-testing please")
	if len(got) != 2 {
		t.Fatalf("ParseMentions = %v, want 2", got)
	}
}

func TestParseMentions_None(t *testing.T) {
	if got := skill.ParseMentions("no skills here"); len(got) != 0 {
		t.Fatalf("ParseMentions = %v, want empty", got)
	}
}

func TestParseMentions_Dedup(t *testing.T) {
	got := skill.ParseMentions("$lint fix $lint again")
	if len(got) != 1 || got[0] != "lint" {
		t.Fatalf("ParseMentions = %v", got)
	}
}

func TestDollarQuery_Active(t *testing.T) {
	text := "hello $go-te"
	query, ok := skill.DollarQuery(text, 0, len([]rune(text)))
	if !ok || query != "go-te" {
		t.Fatalf("DollarQuery = (%q, %v)", query, ok)
	}
}

func TestDollarQuery_EmptyAfterDollar(t *testing.T) {
	text := "$"
	query, ok := skill.DollarQuery(text, 0, len([]rune(text)))
	if !ok {
		t.Fatal("expected active dollar query for bare $")
	}
	if query != "" {
		t.Fatalf("query = %q, want empty", query)
	}
}

func TestDollarQuery_NotActive(t *testing.T) {
	text := "price is $5"
	_, ok := skill.DollarQuery(text, 0, len([]rune(text)))
	if ok {
		t.Error("expected no active dollar query for $5")
	}
}

func TestDollarQuery_StartOfLine(t *testing.T) {
	text := "$dep"
	query, ok := skill.DollarQuery(text, 0, len([]rune(text)))
	if !ok || query != "dep" {
		t.Fatalf("DollarQuery = (%q, %v)", query, ok)
	}
}
