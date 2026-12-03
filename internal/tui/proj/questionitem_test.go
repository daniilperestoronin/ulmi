package proj_test

import (
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/permission"
	"github.com/daniilperestoronin/ulmi/internal/tui/proj"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/strip"
)

func TestQuestionItemsFrom_CopiesLabels(t *testing.T) {
	t.Parallel()
	got := proj.QuestionItemsFrom([]permission.QuestionItem{{
		Header:      "H",
		Question:    "Q?",
		MultiSelect: true,
		Options:     []permission.QuestionOption{{Label: "A", Description: "alpha"}},
	}})
	if len(got) != 1 || got[0].Header != "H" || got[0].Question != "Q?" || !got[0].MultiSelect {
		t.Fatalf("item = %+v", got)
	}
	if len(got[0].Options) != 1 || got[0].Options[0].Label != "A" || got[0].Options[0].Description != "alpha" {
		t.Fatalf("options = %+v", got[0].Options)
	}
	if proj.QuestionItemsFrom(nil) != nil {
		t.Fatal("nil must map to nil")
	}
}

func TestQuestionAnswersTo_CopiesSelectedAndOther(t *testing.T) {
	t.Parallel()
	got := proj.QuestionAnswersTo([]strip.QuestionAnswer{{Selected: []string{"A"}, Other: "note"}})
	if len(got) != 1 || len(got[0].Selected) != 1 || got[0].Selected[0] != "A" || got[0].Other != "note" {
		t.Fatalf("got %+v", got)
	}
	if proj.QuestionAnswersTo(nil) != nil {
		t.Fatal("nil must map to nil")
	}
}
