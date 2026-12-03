package agent

import (
	"context"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/taskmgr"
)

type gradeProgressStub struct {
	answer string
}

func (s gradeProgressStub) Run(_ context.Context, _ string) (string, error) {
	return s.answer, nil
}

func TestGradedRun_ReportsProgress(t *testing.T) {
	var phases []string
	ctx := taskmgr.WithProgress(context.Background(), func(phase, _ string) {
		phases = append(phases, phase)
	})

	impl := gradeProgressStub{answer: "implemented"}
	ver := gradeProgressStub{answer: "PASS\nlooks good"}

	if _, err := GradedRun(ctx, impl, ver, "do task", "tests pass", 1); err != nil {
		t.Fatalf("GradedRun: %v", err)
	}
	if len(phases) < 2 {
		t.Fatalf("expected progress phases, got %v", phases)
	}
	if phases[0] != "implementing" {
		t.Errorf("first phase = %q", phases[0])
	}
}
