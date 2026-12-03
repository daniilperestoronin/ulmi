package question_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/permission"
	"github.com/daniilperestoronin/ulmi/internal/tool/tools/question"
)

type stubBridge struct {
	answers []permission.QuestionAnswer
	err     error
}

func (s stubBridge) Ask(context.Context, string, string, []permission.QuestionItem) ([]permission.QuestionAnswer, error) {
	return s.answers, s.err
}

func TestTool_Name(t *testing.T) {
	if question.New(nil).Name() != "question" {
		t.Fatal("bad name")
	}
}

func TestTool_DescriptionPrefersToolOverTextOptions(t *testing.T) {
	desc := question.New(nil).Description()
	for _, want := range []string{
		"When to use:", "When not to use:", "Behavior and limits:",
		"Prefer this tool over listing options as plain text",
	} {
		if !strings.Contains(desc, want) {
			t.Errorf("description missing %q", want)
		}
	}
}

func TestTool_Run_NoBridge(t *testing.T) {
	_, err := question.New(nil).Run(context.Background(), []byte(`{"questions":[{"question":"q","options":[{"label":"a"},{"label":"b"}]}]}`))
	if err == nil || !strings.Contains(err.Error(), "no interactive user") {
		t.Fatalf("got %v", err)
	}
}

func TestTool_Run_FormatsAnswers(t *testing.T) {
	tool := question.New(stubBridge{
		answers: []permission.QuestionAnswer{{Selected: []string{"A"}, Other: "note"}},
	})
	out, err := tool.Run(context.Background(), mustJSON(t, map[string]any{
		"questions": []map[string]any{{
			"header":   "Choice",
			"question": "Which?",
			"options":  []map[string]string{{"label": "A"}, {"label": "B"}},
		}},
	}))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "Selected: A") || !strings.Contains(out, "Other: note") {
		t.Fatalf("got %q", out)
	}
}

func TestTool_Run_ValidatesOptions(t *testing.T) {
	tool := question.New(stubBridge{})
	_, err := tool.Run(context.Background(), mustJSON(t, map[string]any{
		"questions": []map[string]any{{
			"question": "q",
			"options":  []map[string]string{{"label": "only"}},
		}},
	}))
	if err == nil {
		t.Fatal("expected validation error")
	}
}

func TestTool_Run_AcceptsStringEncodedQuestions(t *testing.T) {
	tool := question.New(stubBridge{
		answers: []permission.QuestionAnswer{{Selected: []string{"A"}}},
	})
	inner := `[{"question":"Which?","options":[{"label":"A"},{"label":"B"}]}]`
	out, err := tool.Run(context.Background(), mustJSON(t, map[string]any{"questions": inner}))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "Selected: A") {
		t.Fatalf("got %q", out)
	}
}

func TestTool_Run_AcceptsFlatQuestion(t *testing.T) {
	tool := question.New(stubBridge{
		answers: []permission.QuestionAnswer{{Selected: []string{"Yes"}}},
	})
	out, err := tool.Run(context.Background(), mustJSON(t, map[string]any{
		"question": "Proceed?",
		"options":  []string{"Yes", "No"},
	}))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "Selected: Yes") {
		t.Fatalf("got %q", out)
	}
}

func TestTool_Run_AcceptsStringOptions(t *testing.T) {
	tool := question.New(stubBridge{
		answers: []permission.QuestionAnswer{{Selected: []string{"B"}}},
	})
	out, err := tool.Run(context.Background(), mustJSON(t, map[string]any{
		"questions": []map[string]any{{
			"question": "Pick",
			"options":  []string{"A", "B"},
		}},
	}))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "Selected: B") {
		t.Fatalf("got %q", out)
	}
}

func TestTool_Run_RejectsPlainStringQuestions(t *testing.T) {
	tool := question.New(stubBridge{})
	_, err := tool.Run(context.Background(), mustJSON(t, map[string]any{
		"questions": "What should we do next?",
	}))
	if err == nil {
		t.Fatal("expected error for plain-string questions")
	}
	if !strings.Contains(err.Error(), "questions string is not a valid JSON") {
		t.Fatalf("got %v", err)
	}
}

func mustJSON(t *testing.T, v any) json.RawMessage {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}
