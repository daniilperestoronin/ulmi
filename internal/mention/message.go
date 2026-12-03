package mention

import (
	"fmt"
	"strings"
)

// BuildUserMessage constructs the full message content sent to the LLM.
//
// When there are resolved file/directory mentions, it prepends an
// <attached_files> XML block followed by the original user text with the
// @mention tokens stripped.  When there are no mentions the original text
// is returned unchanged.
//
// The XML format is consistent with how Claude Code, Cursor, and Aider
// inject file context, making it easy for any modern LLM to distinguish
// the attached content from the user's instruction.
func BuildUserMessage(text string, resolved []ResolvedContext) string {
	if len(resolved) == 0 {
		return text
	}

	var sb strings.Builder
	sb.WriteString("<attached_files>\n")
	for _, rc := range resolved {
		if rc.IsDir {
			fmt.Fprintf(&sb, "<file path=%q type=\"directory\">\n%s</file>\n", rc.Path, rc.Content)
		} else {
			fmt.Fprintf(&sb, "<file path=%q>\n%s\n</file>\n", rc.Path, rc.Content)
		}
	}
	sb.WriteString("</attached_files>\n\n")
	sb.WriteString(StripMentions(text))
	return sb.String()
}

// DisplayUserContent returns the text shown in the chat for a stored user
// message.  When the message includes an <attached_files> block (LLM-only
// context), the block is stripped and the user's original instruction is
// returned.
func DisplayUserContent(stored string) string {
	const endTag = "</attached_files>"
	if !strings.HasPrefix(stored, "<attached_files>") {
		return stored
	}
	idx := strings.Index(stored, endTag)
	if idx < 0 {
		return stored
	}
	return strings.TrimLeft(stored[idx+len(endTag):], "\n")
}
