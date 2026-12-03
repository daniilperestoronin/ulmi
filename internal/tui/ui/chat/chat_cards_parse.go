package chat

import (
	"fmt"
	"strings"

	"github.com/daniilperestoronin/ulmi/internal/theme"
)

// isDiffContent returns true if the text looks like unified diff output.
func isDiffContent(text string) bool {
	return strings.HasPrefix(text, "--- ") ||
		(strings.Contains(text, "\n- ") && strings.Contains(text, "\n+ "))
}

// extractDiffPath extracts the file path from a "--- path" diff header line.
func extractDiffPath(diff string) string {
	for _, line := range strings.SplitN(diff, "\n", 4) {
		if strings.HasPrefix(line, "--- ") {
			return strings.TrimSpace(line[4:])
		}
	}
	return ""
}

// countDiffChanges counts added and removed lines in a diff.
func countDiffChanges(diff string) (added, removed int) {
	for _, line := range strings.Split(diff, "\n") {
		switch {
		case strings.HasPrefix(line, "+ "):
			added++
		case strings.HasPrefix(line, "- "):
			removed++
		}
	}
	return
}

// formatChangeBadge returns a styled "+N -M" badge string.
func formatChangeBadge(th theme.Theme, added, removed int) string {
	return FormatChangeBadge(th, added, removed)
}

// parseToolResultHeader splits "✓ toolname: subject\nbody" into its parts.
// The prefix character (✓ or ⚠) is consumed.
func parseToolResultHeader(text string) (toolName, subject, body string) {
	// Skip the prefix rune and space (e.g. "✓ " or "⚠ ")
	rest := text
	if idx := strings.Index(text, " "); idx >= 0 {
		rest = text[idx+1:]
	}

	nlIdx := strings.Index(rest, "\n")
	var header string
	if nlIdx >= 0 {
		header = rest[:nlIdx]
		body = rest[nlIdx+1:]
	} else {
		header = rest
	}

	if colonIdx := strings.Index(header, ":"); colonIdx >= 0 {
		toolName = strings.TrimSpace(header[:colonIdx])
		subject = strings.TrimSpace(header[colonIdx+1:])
	} else {
		toolName = strings.TrimSpace(header)
	}
	return
}
func firstDiffLine(diff string) int {
	for _, line := range strings.Split(diff, "\n") {
		if !strings.HasPrefix(line, "@@ ") {
			continue
		}
		fields := strings.Fields(line)
		for _, f := range fields {
			if !strings.HasPrefix(f, "+") {
				continue
			}
			var n int
			if _, err := fmt.Sscanf(f, "+%d", &n); err == nil && n > 0 {
				return n
			}
		}
	}
	return 1
}
