package agent

import (
	"context"
	"fmt"
	"strings"

	"github.com/daniilperestoronin/ulmi/internal/taskmgr"
)

const (
	defaultGraderRounds = 2
	graderPassPrefix    = "PASS"
	graderFailPrefix    = "FAIL"
)

// PromptRunner executes a sub-agent prompt and returns the final answer.
type PromptRunner interface {
	Run(ctx context.Context, prompt string) (string, error)
}

// GradedRun executes an implementer sub-agent, optionally followed by a
// verifier sub-agent in a loop until PASS or maxRounds is reached.
func GradedRun(
	ctx context.Context,
	implementer PromptRunner,
	verifier PromptRunner,
	prompt string,
	rubric string,
	maxRounds int,
) (string, error) {
	if maxRounds <= 0 {
		maxRounds = defaultGraderRounds
	}
	if rubric == "" {
		rubric = verifierSubagent().Rubric
	}

	currentPrompt := prompt
	var lastResult string

	for round := 1; round <= maxRounds; round++ {
		taskmgr.ReportProgress(ctx, "implementing", fmt.Sprintf("round %d/%d", round, maxRounds))
		result, err := implementer.Run(ctx, currentPrompt)
		if err != nil {
			return "", fmt.Errorf("grader: implementer round %d: %w", round, err)
		}
		lastResult = result

		taskmgr.ReportProgress(ctx, "verifying", fmt.Sprintf("round %d/%d", round, maxRounds))
		gradePrompt := buildGradePrompt(result, rubric, round)
		verdict, err := verifier.Run(ctx, gradePrompt)
		if err != nil {
			return "", fmt.Errorf("grader: verifier round %d: %w", round, err)
		}
		if isPassVerdict(verdict) {
			return result, nil
		}
		currentPrompt = buildRevisionPrompt(prompt, result, verdict)
	}

	return lastResult, fmt.Errorf("grader: failed after %d rounds", maxRounds)
}

func buildGradePrompt(result, rubric string, round int) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "Grade the following implementation (round %d).\n\n", round)
	sb.WriteString("Rubric:\n")
	sb.WriteString(rubric)
	sb.WriteString("\n\nImplementation result:\n")
	sb.WriteString(result)
	sb.WriteString("\n\nRespond with PASS or FAIL on the first line.")
	return sb.String()
}

func buildRevisionPrompt(original, result, verdict string) string {
	var sb strings.Builder
	sb.WriteString(original)
	sb.WriteString("\n\nPrevious attempt:\n")
	sb.WriteString(result)
	sb.WriteString("\n\nVerifier feedback:\n")
	sb.WriteString(verdict)
	sb.WriteString("\n\nRevise the implementation to address all findings.")
	return sb.String()
}

func isPassVerdict(verdict string) bool {
	line := strings.TrimSpace(verdict)
	if idx := strings.IndexByte(line, '\n'); idx >= 0 {
		line = strings.TrimSpace(line[:idx])
	}
	upper := strings.ToUpper(line)
	return strings.HasPrefix(upper, graderPassPrefix)
}
