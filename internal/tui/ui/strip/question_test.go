package strip_test

import (
	"strings"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/theme"

	tea "charm.land/bubbletea/v2"

	"github.com/daniilperestoronin/ulmi/internal/tui/ui/strip"
)

func focusOther(t *testing.T, m strip.QuestionModel, optionCount int) strip.QuestionModel {
	t.Helper()
	for i := 0; i < optionCount; i++ {
		m, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyDown, Text: "down"})
	}
	return m
}

func mustSubmit(t *testing.T, cmd tea.Cmd) strip.QuestionSubmittedMsg {
	t.Helper()
	if cmd == nil {
		t.Fatal("expected submit cmd")
	}
	msg := cmd()
	sub, ok := msg.(strip.QuestionSubmittedMsg)
	if !ok {
		t.Fatalf("got %T", msg)
	}
	return sub
}

func TestQuestionModel_SubmitSingle(t *testing.T) {
	m := strip.NewQuestionModel([]strip.QuestionItem{{
		Header:   "H",
		Question: "Q?",
		Options:  []strip.QuestionOption{{Label: "A"}, {Label: "B"}},
	}}, "", 80)

	_, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter, Text: "enter"})
	if cmd == nil {
		t.Fatal("expected submit cmd")
	}
	msg := cmd()
	sub, ok := msg.(strip.QuestionSubmittedMsg)
	if !ok {
		t.Fatalf("got %T", msg)
	}
	if len(sub.Answers) != 1 || len(sub.Answers[0].Selected) != 1 || sub.Answers[0].Selected[0] != "A" {
		t.Fatalf("answers=%+v", sub.Answers)
	}
}

func TestQuestionModel_DownAndEnterSelectsSecond(t *testing.T) {
	m := strip.NewQuestionModel([]strip.QuestionItem{{
		Question: "Q?",
		Options:  []strip.QuestionOption{{Label: "A"}, {Label: "B"}},
	}}, "", 80)

	m, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	_, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if cmd == nil {
		t.Fatal("expected submit after enter on focused option")
	}
	msg := cmd()
	sub, ok := msg.(strip.QuestionSubmittedMsg)
	if !ok {
		t.Fatalf("got %T", msg)
	}
	if len(sub.Answers[0].Selected) != 1 || sub.Answers[0].Selected[0] != "B" {
		t.Fatalf("answers=%+v", sub.Answers)
	}
}

func TestQuestionModel_SpaceDoesNotSelect(t *testing.T) {
	m := strip.NewQuestionModel([]strip.QuestionItem{{
		Question: "Q?",
		Options:  []strip.QuestionOption{{Label: "A"}, {Label: "B"}},
	}}, "", 80)

	m, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeySpace, Text: "space"})
	if cmd != nil {
		t.Fatal("space must not submit")
	}
	if strings.Contains(m.View(theme.CatppuccinMocha), "(•)") {
		t.Fatal("space must not select an option")
	}
}

func TestQuestionModel_MultiSelect_EnterToggleThenConfirm(t *testing.T) {
	m := strip.NewQuestionModel([]strip.QuestionItem{{
		Question:    "Q?",
		MultiSelect: true,
		Options:     []strip.QuestionOption{{Label: "A"}, {Label: "B"}},
	}}, "", 80)

	m, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter, Text: "enter"})
	if cmd != nil {
		t.Fatal("first enter on multi-select should toggle, not submit")
	}
	m, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyDown, Text: "down"})
	m, cmd = m.Update(tea.KeyPressMsg{Code: tea.KeyEnter, Text: "enter"})
	if cmd != nil {
		t.Fatal("selecting second option should not submit yet")
	}
	_, cmd = m.Update(tea.KeyPressMsg{Code: tea.KeyEnter, Text: "enter"})
	sub := mustSubmit(t, cmd)
	if len(sub.Answers[0].Selected) != 2 {
		t.Fatalf("answers=%+v", sub.Answers)
	}
}

func TestQuestionModel_Cancel(t *testing.T) {
	m := strip.NewQuestionModel([]strip.QuestionItem{{
		Question: "Q?",
		Options:  []strip.QuestionOption{{Label: "A"}, {Label: "B"}},
	}}, "", 80)
	_, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEscape, Text: "esc"})
	if cmd == nil {
		t.Fatal("expected cmd")
	}
	if _, ok := cmd().(strip.QuestionCanceledMsg); !ok {
		t.Fatal("expected cancel")
	}
}

func TestQuestionModel_Other_CyrillicAndEnterSubmits(t *testing.T) {
	m := strip.NewQuestionModel([]strip.QuestionItem{{
		Question: "Q?",
		Options:  []strip.QuestionOption{{Label: "A"}, {Label: "B"}},
	}}, "", 80)
	m = focusOther(t, m, 2)

	for _, r := range "сервер" {
		m, _ = m.Update(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
	if !strings.Contains(m.View(theme.CatppuccinMocha), "сервер") {
		t.Fatalf("view missing cyrillic other text:\n%s", m.View(theme.CatppuccinMocha))
	}

	_, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter, Text: "enter"})
	sub := mustSubmit(t, cmd)
	if sub.Answers[0].Other != "сервер" {
		t.Fatalf("other=%q", sub.Answers[0].Other)
	}
}

func TestQuestionModel_Other_EnterSubmitsExistingText(t *testing.T) {
	m := strip.NewQuestionModel([]strip.QuestionItem{{
		Question: "Q?",
		Options:  []strip.QuestionOption{{Label: "A"}, {Label: "B"}},
	}}, "", 80)
	m = focusOther(t, m, 2)

	m, _ = m.Update(tea.KeyPressMsg{Code: 'x', Text: "x"})
	m, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEscape, Text: "esc"}) // leave typing, keep text
	_, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter, Text: "enter"})
	sub := mustSubmit(t, cmd)
	if sub.Answers[0].Other != "x" {
		t.Fatalf("other=%q", sub.Answers[0].Other)
	}
}

func TestQuestionModel_Other_BackspaceRemovesRune(t *testing.T) {
	m := strip.NewQuestionModel([]strip.QuestionItem{{
		Question: "Q?",
		Options:  []strip.QuestionOption{{Label: "A"}},
	}}, "", 80)
	m = focusOther(t, m, 1)

	m, _ = m.Update(tea.KeyPressMsg{Code: 'п', Text: "п"})
	m, _ = m.Update(tea.KeyPressMsg{Code: 'а', Text: "а"})
	m, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyBackspace, Text: "backspace"})
	if !strings.Contains(m.View(theme.CatppuccinMocha), "Other: п") || strings.Contains(m.View(theme.CatppuccinMocha), "па") {
		t.Fatalf("expected single cyrillic rune after backspace:\n%s", m.View(theme.CatppuccinMocha))
	}
}

func TestQuestionModel_Other_EmptyEnterStartsTypingNotSubmit(t *testing.T) {
	m := strip.NewQuestionModel([]strip.QuestionItem{{
		Question: "Q?",
		Options:  []strip.QuestionOption{{Label: "A"}},
	}}, "", 80)
	m = focusOther(t, m, 1)

	m, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter, Text: "enter"})
	if cmd != nil {
		t.Fatal("empty Other enter must not submit")
	}
	if !strings.Contains(m.View(theme.CatppuccinMocha), "▌") {
		t.Fatal("expected typing cursor after enter on empty Other")
	}
}
