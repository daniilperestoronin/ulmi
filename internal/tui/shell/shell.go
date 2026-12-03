// Package shell implements the "!" shell-mode prefix for the ulmi TUI.
//
// When the user types "!" at the start of the input, the remainder is executed
// as a local shell command without going through the LLM tool loop.
package shell

import (
	"fmt"
	"strings"
)

const historyTag = "user_shell"

// IsShell reports whether text looks like a shell-mode input (starts with "!").
func IsShell(text string) bool {
	return strings.HasPrefix(strings.TrimSpace(text), "!")
}

// Parse extracts the shell command from a shell-mode input line.
// Returns the command (text after "!") and true when the input is shell mode.
// An input of "!" alone yields ("", true).
func Parse(text string) (command string, ok bool) {
	trimmed := strings.TrimSpace(text)
	if !strings.HasPrefix(trimmed, "!") {
		return "", false
	}
	return strings.TrimSpace(trimmed[1:]), true
}

// IsBareShell reports whether the input is exactly "!" (optionally surrounded
// by whitespace) with no command yet.
func IsBareShell(text string) bool {
	cmd, ok := Parse(text)
	return ok && cmd == ""
}

// HistoryEntry is a parsed user_shell history block.
type HistoryEntry struct {
	Command  string
	Output   string
	ExitCode int
	IsError  bool
}

// ParseHistoryEntry parses LLM history content produced by FormatHistoryEntry.
func ParseHistoryEntry(stored string) (HistoryEntry, bool) {
	openTag := "<" + historyTag + ">"
	closeTag := "</" + historyTag + ">"
	if !strings.HasPrefix(stored, openTag) {
		return HistoryEntry{}, false
	}
	end := strings.LastIndex(stored, closeTag)
	if end < 0 {
		return HistoryEntry{}, false
	}

	body := strings.TrimPrefix(stored[len(openTag):end], "\n")
	var entry HistoryEntry
	rest := body
	for {
		nl := strings.IndexByte(rest, '\n')
		if nl < 0 {
			break
		}
		line := rest[:nl]
		rest = rest[nl+1:]
		switch {
		case strings.HasPrefix(line, "Command: "):
			entry.Command = line[len("Command: "):]
		case strings.HasPrefix(line, "Exit code: "):
			_, _ = fmt.Sscanf(line[len("Exit code: "):], "%d", &entry.ExitCode)
		case line == "Status: error":
			entry.IsError = true
		case line == "Output:":
			entry.Output = rest
			return entry, true
		}
	}
	return entry, entry.Command != ""
}

// FormatHistoryEntry builds the LLM history content for a user-run shell command.
func FormatHistoryEntry(command, output string, exitCode int, isError bool) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "<%s>\n", historyTag)
	fmt.Fprintf(&sb, "Command: %s\n", command)
	fmt.Fprintf(&sb, "Exit code: %d\n", exitCode)
	if isError {
		sb.WriteString("Status: error\n")
	}
	sb.WriteString("Output:\n")
	if output == "" {
		sb.WriteString("(no output)\n")
	} else {
		sb.WriteString(output)
		if !strings.HasSuffix(output, "\n") {
			sb.WriteString("\n")
		}
	}
	fmt.Fprintf(&sb, "</%s>", historyTag)
	return sb.String()
}

// TruncateOutput keeps at most maxLines of output, replacing leading lines
// with a truncation marker. Returns the original string when maxLines <= 0
// or the output fits.
func TruncateOutput(output string, maxLines int) string {
	if maxLines <= 0 {
		return output
	}
	trimmed := strings.TrimRight(output, "\n")
	if trimmed == "" {
		return output
	}
	lines := strings.Split(trimmed, "\n")
	if len(lines) <= maxLines {
		return output
	}
	truncated := len(lines) - maxLines
	tail := lines[len(lines)-maxLines:]
	return fmt.Sprintf("… %d lines truncated …\n%s", truncated, strings.Join(tail, "\n"))
}
