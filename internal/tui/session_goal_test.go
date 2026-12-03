package tui_test

import (
	"strings"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/tui"
)

func TestGoalSystemPreamble_Empty(t *testing.T) {
	if got := tui.GoalSystemPreambleForTest(""); got != "" {
		t.Errorf("empty goal should yield empty preamble, got %q", got)
	}
	if got := tui.GoalSystemPreambleForTest("   "); got != "" {
		t.Errorf("whitespace goal should yield empty preamble, got %q", got)
	}
}

func TestGoalSystemPreamble_ContainsGoal(t *testing.T) {
	got := tui.GoalSystemPreambleForTest("Ship the auth refactor")
	if !strings.Contains(got, "Ship the auth refactor") {
		t.Errorf("preamble missing goal text: %q", got)
	}
	if !strings.Contains(got, "session goal") {
		t.Errorf("preamble missing session goal heading: %q", got)
	}
}

func TestIsClearGoalArgs(t *testing.T) {
	tests := []struct {
		args string
		want bool
	}{
		{"clear", true},
		{"CLEAR", true},
		{"none", true},
		{"--clear", true},
		{"-c", true},
		{" clear ", true},
		{"do the thing", false},
		{"", false},
		{"clearly", false},
	}
	for _, tt := range tests {
		t.Run(tt.args, func(t *testing.T) {
			if got := tui.IsClearGoalArgsForTest(tt.args); got != tt.want {
				t.Errorf("IsClearGoalArgs(%q) = %v; want %v", tt.args, got, tt.want)
			}
		})
	}
}
