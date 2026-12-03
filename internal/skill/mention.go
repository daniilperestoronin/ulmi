package skill

import (
	"regexp"
	"strings"
)

// skillMentionRe matches $skill-name tokens per the Agent Skills naming rules.
var skillMentionRe = regexp.MustCompile(`(?:^|[\s\n])\$([a-z][a-z0-9-]*)`)

// ParseMentions extracts unique skill names referenced via $skill-name syntax.
func ParseMentions(text string) []string {
	matches := skillMentionRe.FindAllStringSubmatch(text, -1)
	if len(matches) == 0 {
		return nil
	}
	seen := make(map[string]bool, len(matches))
	var out []string
	for _, m := range matches {
		name := m[1]
		if seen[name] {
			continue
		}
		seen[name] = true
		out = append(out, name)
	}
	return out
}

// DollarQuery extracts the partial skill name after $ at the cursor position.
// Returns ("", false) when the cursor is not inside an active $ token.
func DollarQuery(text string, row, col int) (string, bool) { //nolint:cyclop // cursor-aware $skill token scan
	lines := strings.Split(text, "\n")
	if row >= len(lines) {
		return "", false
	}

	lineRunes := []rune(lines[row])
	if col > len(lineRunes) {
		col = len(lineRunes)
	}
	before := lineRunes[:col]

	for i := len(before) - 1; i >= 0; i-- {
		r := before[i]
		if r == '$' {
			if i > 0 {
				prev := before[i-1]
				if prev != ' ' && prev != '\t' && prev != '\n' {
					return "", false
				}
			}
			query := string(before[i+1:])
			if strings.ContainsAny(query, " \t\n") {
				return "", false
			}
			if query != "" {
				if query[0] < 'a' || query[0] > 'z' {
					return "", false
				}
				for _, ch := range query[1:] {
					if (ch < 'a' || ch > 'z') && (ch < '0' || ch > '9') && ch != '-' {
						return "", false
					}
				}
			}
			return query, true
		}
		if r == ' ' || r == '\t' || r == '\n' {
			return "", false
		}
	}
	return "", false
}
