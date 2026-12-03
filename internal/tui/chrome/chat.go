package chrome

import (
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/chat"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/status"
)

// FlushChat paints coalesced stream buffers onto the last assistant card.
func FlushChat(m *chat.ChatModel, thinking, text string) {
	if m == nil {
		return
	}
	if thinking != "" {
		m.AppendThinkingToLast(thinking)
	}
	if text != "" {
		m.AppendToLast(text)
	}
}

// AddToolNotices appends tool-role chat lines.
func AddToolNotices(m *chat.ChatModel, notices []string) {
	if m == nil {
		return
	}
	for _, n := range notices {
		m.AddMessage("tool", n)
	}
}

// RestartAssistant drops the last error/retry cards and starts a blank reply.
func RestartAssistant(m *chat.ChatModel) {
	if m == nil {
		return
	}
	m.RemoveLastMessage()
	m.RemoveLastMessage()
	m.AddMessage("assistant", "")
}

// SetStreamSpin toggles the status-bar and chat spinners together.
func SetStreamSpin(status *status.StatusModel, m *chat.ChatModel, on bool) {
	if status != nil {
		status.Spinning = on
	}
	if m != nil {
		m.SetSpinning(on)
	}
}

// BeginToolSpin is chrome for the start of a foreground tool batch.
func BeginToolSpin(status *status.StatusModel, m *chat.ChatModel) {
	if status != nil {
		status.Spinning = true
	}
	if m != nil {
		m.SetSpinning(false)
		m.SetToolRunning(true, "running…")
	}
}

// EndToolSpin clears the tool-running chat chrome.
func EndToolSpin(m *chat.ChatModel) {
	if m != nil {
		m.SetToolRunning(false, "")
	}
}

// SetSubagentCounts paints running/queued sub-agent counts on the status bar.
func SetSubagentCounts(status *status.StatusModel, running, pending int) {
	if status == nil {
		return
	}
	status.SubagentsRunning = running
	status.SubagentsQueued = pending
}

// BlocksOpen reports whether Session focus or an overlay should ignore file clicks.
func BlocksOpen(focusActive, overlayBlocks bool) bool {
	return focusActive || overlayBlocks
}

// BlocksScroll reports whether an overlay should capture chat scroll keys.
func BlocksScroll(focusActive, overlayBlocks bool) bool {
	if focusActive {
		return false
	}
	return overlayBlocks
}
