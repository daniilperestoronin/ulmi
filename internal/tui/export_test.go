package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/daniilperestoronin/ulmi/internal/llm"
	tuisess "github.com/daniilperestoronin/ulmi/internal/tui/sess"
)

// GoalSystemPreambleForTest exports goalSystemPreamble for black-box tests.
func GoalSystemPreambleForTest(goal string) string {
	return tuisess.GoalPreamble(goal)
}

// IsClearGoalArgsForTest exports isClearGoalArgs for black-box tests.
func IsClearGoalArgsForTest(args string) bool {
	return tuisess.IsClearGoalArgs(args)
}

// HasForkableHistoryForTest exports hasForkableHistory for black-box tests.
func HasForkableHistoryForTest(history []llm.Message) bool {
	return hasForkableHistory(history)
}

// HandleForkSlashForTest exports handleForkSlash for black-box tests.
func HandleForkSlashForTest(a App) (tea.Model, tea.Cmd) {
	return handleForkSlash(a)
}
