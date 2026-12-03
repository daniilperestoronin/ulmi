package permission

import (
	"path/filepath"
	"strings"
	"unicode"
)

// simpleBashCommand deliberately accepts only a conservative subset of shell
// syntax. Even quoted metacharacters require confirmation rather than trying
// to reproduce the shell's parsing and expansion rules here.
func simpleBashCommand(command string) bool {
	if strings.TrimSpace(command) == "" || strings.ContainsAny(command, ";&|<>$`\\(){}#") {
		return false
	}
	var quote rune
	for _, r := range command {
		if unicode.IsControl(r) && r != '\t' {
			return false
		}
		if quote != 0 {
			if r == quote {
				quote = 0
			}
		} else if r == '\'' || r == '"' {
			quote = r
		}
	}
	return quote == 0
}

// matchBashPattern matches the whole command, never a path basename. Literal
// prefixes must end at an argument boundary so "git status" cannot grant
// "git status-other".
func matchBashPattern(pattern, command string) bool {
	if pattern == "" || command == "" {
		return false
	}
	if pattern == command {
		return true
	}
	if matched, err := filepath.Match(pattern, command); err == nil && matched {
		return true
	}
	if strings.ContainsAny(pattern, "*?") {
		return shellGlobMatch(pattern, command)
	}
	return strings.HasPrefix(command, pattern+" ") || strings.HasPrefix(command, pattern+"\t")
}

func matchingRuleLevel(toolName, subject string, rulePattern, level string) string {
	if toolName == "bash" && ParseLevel(level) == Allow {
		if !matchBashPattern(rulePattern, subject) && !matchBashPattern(rulePattern, toolName) {
			return ""
		}
		if !simpleBashCommand(subject) {
			return "ask"
		}
		return level
	}
	if matchPattern(rulePattern, subject) || matchPattern(rulePattern, toolName) {
		return level
	}
	return ""
}
