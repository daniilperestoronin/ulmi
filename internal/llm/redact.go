package llm

import (
	"regexp"
	"unicode/utf8"
)

// Keep in sync with logger.Redact. llm cannot import logger (cycle through
// config).
const redactMaxRunes = 256

var secretLike = regexp.MustCompile(`(?i)authorization\s*[:=]\s*\S+|bearer\s+\S+|(?:x-)?api[_-]?key\s*[:=]\s*\S+|sk-[A-Za-z0-9_-]+`)

func redactString(s string) string {
	s = secretLike.ReplaceAllString(s, "[redacted]")
	if utf8.RuneCountInString(s) <= redactMaxRunes {
		return s
	}
	return string([]rune(s)[:redactMaxRunes]) + "…"
}

func redactError(err error) string {
	if err == nil {
		return ""
	}
	return redactString(err.Error())
}
