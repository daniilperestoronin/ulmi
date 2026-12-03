package sess

import (
	"strings"

	"github.com/daniilperestoronin/ulmi/internal/llm"
)

// ReplaceLeadingSystem replaces leading system messages with base and an
// optional dynamic trailer (mode / goal / skills).
func ReplaceLeadingSystem(history []llm.Message, base, dyn string) []llm.Message {
	i := 0
	for i < len(history) && history[i].Role == llm.RoleSystem {
		i++
	}
	sys := []llm.Message{{Role: llm.RoleSystem, Content: base}}
	if dyn != "" {
		sys = append(sys, llm.Message{Role: llm.RoleSystem, Content: dyn})
	}
	return append(sys, history[i:]...)
}

// HasForkableHistory reports whether history has a non-system message worth cloning.
func HasForkableHistory(history []llm.Message) bool {
	for _, m := range history {
		if m.Role != llm.RoleSystem && strings.TrimSpace(m.Content) != "" {
			return true
		}
	}
	return false
}
