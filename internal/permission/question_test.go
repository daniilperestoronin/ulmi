package permission_test

import (
	"context"
	"testing"
	"time"

	"github.com/daniilperestoronin/ulmi/internal/permission"
)

func TestQuestionBridge_AskReply(t *testing.T) {
	b := permission.NewQuestionBridge()
	defer b.Close()

	done := make(chan error, 1)
	go func() {
		answers, err := b.Ask(context.Background(), "", "", []permission.QuestionItem{{
			Question: "Pick one?",
			Options:  []permission.QuestionOption{{Label: "A"}, {Label: "B"}},
		}})
		if err != nil {
			done <- err
			return
		}
		if len(answers) != 1 || len(answers[0].Selected) != 1 || answers[0].Selected[0] != "A" {
			done <- errMismatch(answers)
			return
		}
		done <- nil
	}()

	req := <-b.Requests()
	req.Reply(permission.QuestionReply{
		Answers: []permission.QuestionAnswer{{Selected: []string{"A"}}},
	})

	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timeout")
	}
}

func TestQuestionBridge_Nil(t *testing.T) {
	var b *permission.QuestionBridge
	_, err := b.Ask(context.Background(), "", "", []permission.QuestionItem{{Question: "x", Options: []permission.QuestionOption{{Label: "a"}, {Label: "b"}}}})
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestQuestionBridge_NilContextDenies(t *testing.T) {
	t.Parallel()
	b := permission.NewQuestionBridge()
	defer b.Close()

	var ctx context.Context
	_, err := b.Ask(ctx, "", "", []permission.QuestionItem{{
		Question: "x",
		Options:  []permission.QuestionOption{{Label: "a"}, {Label: "b"}},
	}})
	if err == nil {
		t.Fatal("nil ctx should deny")
	}
}

func TestQuestionBridge_ContextCancelDenies(t *testing.T) {
	t.Parallel()
	b := permission.NewQuestionBridge()
	defer b.Close()

	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err := b.Ask(ctx, "", "", []permission.QuestionItem{{
		Question: "x",
		Options:  []permission.QuestionOption{{Label: "a"}, {Label: "b"}},
	}})
	if err == nil {
		t.Fatal("canceled ctx should deny")
	}
}

func TestQuestionBridge_Cancel(t *testing.T) {
	b := permission.NewQuestionBridge()
	defer b.Close()

	done := make(chan error, 1)
	go func() {
		_, err := b.Ask(context.Background(), "", "", []permission.QuestionItem{{
			Question: "x",
			Options:  []permission.QuestionOption{{Label: "a"}, {Label: "b"}},
		}})
		done <- err
	}()

	req := <-b.Requests()
	req.Reply(permission.QuestionReply{Canceled: true})

	select {
	case err := <-done:
		if err == nil {
			t.Fatal("expected cancel error")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timeout")
	}
}

func errMismatch(v any) error {
	return &mismatchError{v: v}
}

type mismatchError struct{ v any }

func (e *mismatchError) Error() string { return "answer mismatch" }
