package sess

import (
	"fmt"
	"strings"

	"github.com/daniilperestoronin/ulmi/internal/agent"
	"github.com/daniilperestoronin/ulmi/internal/permission"
	"github.com/daniilperestoronin/ulmi/internal/tokencounter"
)

// GoalPreamble is the system-prompt block for a sticky session goal.
func GoalPreamble(goal string) string {
	goal = strings.TrimSpace(goal)
	if goal == "" {
		return ""
	}
	return strings.TrimSpace(fmt.Sprintf(`
You have an active **session goal**. Prioritize it on every turn until it is fully complete or the user clears it with /goal clear.

Goal:
%s

Rules:
- Keep working toward this goal across turns; do not treat a partial answer as done.
- If blocked, say what is blocking you and propose the next concrete step.
- When the goal is complete, state that clearly and summarize what changed.
`, goal))
}

// IsClearGoalArgs reports whether /goal args mean "clear".
func IsClearGoalArgs(args string) bool {
	switch strings.ToLower(strings.TrimSpace(args)) {
	case "clear", "none", "--clear", "-c":
		return true
	default:
		return false
	}
}

// DynamicSystem joins mode, goal, and skill prompt blocks.
func DynamicSystem(mode permission.SessionMode, goal, skillBlock string) string {
	var parts []string
	if preamble := permission.ModeSystemPreamble(mode); preamble != "" {
		parts = append(parts, preamble)
	}
	if preamble := GoalPreamble(goal); preamble != "" {
		parts = append(parts, preamble)
	}
	if block := strings.TrimSpace(skillBlock); block != "" {
		parts = append(parts, block)
	}
	return strings.Join(parts, "\n\n")
}

// ShouldAutoCompact reports whether history is past the compact threshold
// and a summary is not already in flight or circuit-broken.
func ShouldAutoCompact(contextWindow, autoCompactAt, contextUsed, compactFailures, historyLen int, compacting bool) bool {
	if compacting || historyLen == 0 {
		return false
	}
	thresh := tokencounter.AutoCompactThreshold(contextWindow, autoCompactAt)
	if thresh <= 0 || contextUsed < thresh {
		return false
	}
	return !agent.CompactBreaker{Failures: compactFailures}.Tripped()
}

// GoalSlash applies /goal args and returns the next goal plus a chat notice.
func GoalSlash(current, args string) (goal, notice string, refreshPrompt bool) {
	args = strings.TrimSpace(args)
	if args == "" {
		if current == "" {
			return current, "✦ No session goal set. Usage: /goal <text> · /goal clear", false
		}
		return current, fmt.Sprintf("✦ Session goal: %s", current), false
	}
	if IsClearGoalArgs(args) {
		if current == "" {
			return current, "✦ No session goal to clear", false
		}
		return "", "✦ Session goal cleared", true
	}
	return args, fmt.Sprintf("✦ Session goal set: %s", args), true
}
