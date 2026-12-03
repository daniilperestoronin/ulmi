package chrome

import (
	"fmt"
	"strings"

	"github.com/atotto/clipboard"
)

// CopyReply copies trimmed text to the system clipboard. WarnEmpty paints a
// notice when text is empty (slash /copy); silent empty is the keybinding.
func CopyReply(text string, warnEmpty bool) Outcome {
	if text == "" {
		if warnEmpty {
			return Outcome{ChatNotice: "⚠  Nothing to copy — no assistant reply yet"}
		}
		return Outcome{}
	}
	if err := clipboard.WriteAll(strings.TrimSpace(text)); err != nil {
		return Outcome{ChatNotice: fmt.Sprintf("⚠  Copy failed: %v", err)}
	}
	return Outcome{Copied: true}
}

// ToggleThinking flips reasoning-block display and returns the next state
// plus a chat notice.
func ToggleThinking(on bool) (bool, string) {
	next := !on
	state := "off"
	if next {
		state = "on"
	}
	return next, fmt.Sprintf("✦ Thinking display: %s", state)
}

// ToggleToolOutput flips compact vs full tool-result rendering.
func ToggleToolOutput(compact bool) (bool, string) {
	next := !compact
	state := "full"
	if next {
		state = "compact"
	}
	return next, fmt.Sprintf("✦ Tool output: %s", state)
}

// ExpandToolNotice is the chat line when no truncated tool card is visible.
func ExpandToolNotice() string {
	return "✦ No truncated tool output to expand"
}
