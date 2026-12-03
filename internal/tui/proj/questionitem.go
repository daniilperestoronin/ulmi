package proj

import (
	"github.com/daniilperestoronin/ulmi/internal/permission"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/strip"
)

// QuestionItemsFrom maps engine data to a widget DTO.
func QuestionItemsFrom(items []permission.QuestionItem) []strip.QuestionItem {
	if len(items) == 0 {
		return nil
	}
	out := make([]strip.QuestionItem, len(items))
	for i, q := range items {
		out[i] = strip.QuestionItem{
			Header:      q.Header,
			Question:    q.Question,
			Options:     QuestionOptionsFrom(q.Options),
			MultiSelect: q.MultiSelect,
		}
	}
	return out
}

// QuestionOptionsFrom maps engine data to a widget DTO.
func QuestionOptionsFrom(opts []permission.QuestionOption) []strip.QuestionOption {
	if len(opts) == 0 {
		return nil
	}
	out := make([]strip.QuestionOption, len(opts))
	for i, o := range opts {
		out[i] = strip.QuestionOption{Label: o.Label, Description: o.Description}
	}
	return out
}

// QuestionAnswersTo maps engine data to a widget DTO.
func QuestionAnswersTo(answers []strip.QuestionAnswer) []permission.QuestionAnswer {
	if len(answers) == 0 {
		return nil
	}
	out := make([]permission.QuestionAnswer, len(answers))
	for i, a := range answers {
		out[i] = permission.QuestionAnswer{Selected: a.Selected, Other: a.Other}
	}
	return out
}
