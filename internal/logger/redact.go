package logger

import (
	"regexp"
	"unicode/utf8"
)

const redactMaxRunes = 256

// secretLike matches Authorization-style headers, bearer tokens, api_key
// assignments, and sk- provider key prefixes in log text.
var secretLike = regexp.MustCompile(`(?i)authorization\s*[:=]\s*\S+|bearer\s+\S+|(?:x-)?api[_-]?key\s*[:=]\s*\S+|sk-[A-Za-z0-9_-]+`)

// Redact truncates s and replaces Authorization-like substrings so HTTP error
// bodies can be attached to slog err attrs without leaking keys. Use only on
// log attributes, not on the error value returned to callers.
func Redact(s string) string {
	s = secretLike.ReplaceAllString(s, "[redacted]")
	if utf8.RuneCountInString(s) <= redactMaxRunes {
		return s
	}
	return string([]rune(s)[:redactMaxRunes]) + "…"
}
