package customcmd

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"time"
)

const shellTimeout = 30 * time.Second

var shellInjectRE = regexp.MustCompile("!`([^`]+)`")

// Expand substitutes template placeholders and runs embedded shell commands.
//
// Supported substitutions:
//   - {{args}} and $ARGUMENTS — user-provided arguments
//   - !`cmd` — shell command output (stdout+stderr combined)
func Expand(template, args, workDir string) (string, error) {
	return ExpandContext(context.Background(), template, args, workDir)
}

// ExpandContext is like Expand but runs !`cmd` substitutions with ctx.
// The TUI passes App.Context() so quit cancels in-flight shell snippets.
func ExpandContext(ctx context.Context, template, args, workDir string) (string, error) {
	if template == "" {
		return "", nil
	}

	out := template
	out = strings.ReplaceAll(out, "{{args}}", args)
	out = strings.ReplaceAll(out, "$ARGUMENTS", args)

	var expandErr error
	out = shellInjectRE.ReplaceAllStringFunc(out, func(match string) string {
		if expandErr != nil {
			return match
		}
		sub := shellInjectRE.FindStringSubmatch(match)
		if len(sub) < 2 {
			return match
		}
		result, err := runShell(ctx, sub[1], workDir)
		if err != nil {
			expandErr = fmt.Errorf("shell %q: %w", sub[1], err)
			return fmt.Sprintf("[error: %v]", err)
		}
		return result
	})

	if expandErr != nil {
		return out, expandErr
	}
	return out, nil
}

func runShell(ctx context.Context, command, workDir string) (string, error) {
	if strings.TrimSpace(command) == "" {
		return "", nil
	}

	ctx, cancel := context.WithTimeout(ctx, shellTimeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, "sh", "-c", command) //nolint:gosec // G204: sh is fixed; command is from a user-authored custom slash template
	if workDir != "" {
		cmd.Dir = workDir
	}
	cmd.Env = os.Environ()

	var buf bytes.Buffer
	cmd.Stdout = &buf
	cmd.Stderr = &buf

	if err := cmd.Run(); err != nil {
		if errors.Is(ctx.Err(), context.Canceled) {
			return strings.TrimRight(buf.String(), "\n"), ctx.Err()
		}
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return strings.TrimRight(buf.String(), "\n"), fmt.Errorf("timed out after %s", shellTimeout)
		}
		if buf.Len() > 0 {
			return strings.TrimRight(buf.String(), "\n"), err
		}
		return "", err
	}

	return strings.TrimRight(buf.String(), "\n"), nil
}
