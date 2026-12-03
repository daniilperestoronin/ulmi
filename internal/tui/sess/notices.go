package sess

import (
	"fmt"
	"strings"
)

const (
	// SessionsUnconfigured is /sessions when no store is wired.
	SessionsUnconfigured = "⚠  Session storage is not configured (set sessions.storage in ulmi.yaml)"
	// CompactEmpty is /compact with no history.
	CompactEmpty = "⚠  Nothing to compact"
	// AutoCompactNotice is the in-flight auto-compact chat line.
	AutoCompactNotice = "ℹ Compacting context to stay within limits…"
	// ForkStreaming is /fork while a turn is generating.
	ForkStreaming = "⚠  Cannot fork while streaming"
	// ForkEmpty is /fork with only system messages.
	ForkEmpty = "⚠  Nothing to fork — start a conversation first"
)

// CompactBlocked reports whether /compact should no-op (and an optional notice).
func CompactBlocked(streaming bool, histLen int) (notice string, blocked bool) {
	if streaming {
		return "", true
	}
	if histLen == 0 {
		return CompactEmpty, true
	}
	return "", false
}

// ForkBlocked is the /fork guard notice, or empty when the fork may proceed.
func ForkBlocked(streaming, canFork bool) string {
	if streaming {
		return ForkStreaming
	}
	if !canFork {
		return ForkEmpty
	}
	return ""
}

// ResumeNotice is the chat line after loading a persisted session.
func ResumeNotice(title string) string {
	return fmt.Sprintf("✦ Resumed: %s", title)
}

// ForkNotice is the chat line after cloning the conversation.
func ForkNotice(title string) string {
	return fmt.Sprintf("✦ Forked → %s", title)
}

// ForkFailed is the chat line when session.Fork returns an error.
func ForkFailed(err error) string {
	return fmt.Sprintf("⚠  Failed to %v", err)
}

// CustomUnknown is the chat line for an unregistered user-defined slash command.
func CustomUnknown(name string) string {
	return fmt.Sprintf("⚠  Unknown custom command: /%s", name)
}

// CustomExpandFailed is the chat line when custom-command shell expansion fails.
func CustomExpandFailed(name string, err error) string {
	return fmt.Sprintf("⚠  /%s shell expansion failed: %v", name, err)
}

// CustomEmpty is the chat line when expansion produced no prompt.
func CustomEmpty(name string) string {
	return fmt.Sprintf("⚠  /%s produced an empty prompt", name)
}

// CustomEmptyPrompt reports whether expanded custom-command text is blank.
func CustomEmptyPrompt(expanded string) bool {
	return strings.TrimSpace(expanded) == ""
}
