package proj

import (
	"fmt"
	"strings"

	"github.com/daniilperestoronin/ulmi/internal/llm/thinkparse"
	"github.com/daniilperestoronin/ulmi/internal/slash"
	"github.com/daniilperestoronin/ulmi/internal/tool"
)

const (
	// ManagerUnavailable is /batch or /resume when taskmgr is nil.
	ManagerUnavailable = "⚠  Sub-agent manager not available"
	// AttachUsage is /attach without a job id.
	AttachUsage = "Usage: /attach <job-id>"
	// ExportSubtaskUsage is /export-subtask without a job id.
	ExportSubtaskUsage = "Usage: /export-subtask <job-id>"
	// BusySlashNotice is a slash command rejected while the agent is busy.
	BusySlashNotice = "⚠ Command unavailable while the agent is busy"
	// CancelRequested is the Session-view line after a cancel request.
	CancelRequested = "… cancel requested — waiting for wrap-up"
	// SubagentResultsReady is the parent-chat line before a resume turn.
	SubagentResultsReady = "ℹ Sub-agent results ready — continuing…"
	// BatchCompletePrefix is the /batch done header.
	BatchCompletePrefix = "✦ Batch complete:\n"
)

// CancelFailed is the chat line when Cancel returns an error.
func CancelFailed(id string, err error) string {
	return fmt.Sprintf("⚠ Cancel %s: %v", ShortID(id), err)
}

// SteerFailed is the chat line when Steer returns an error.
func SteerFailed(id string, err error) string {
	return fmt.Sprintf("⚠ Steer %s: %v", ShortID(id), err)
}

// IsBatchLine reports a composer submission that starts with /batch.
func IsBatchLine(text string) bool {
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(text)), "/batch ")
}

// UnknownAgent is the chat line for an unknown agent profile name.
func UnknownAgent(name string) string {
	return fmt.Sprintf("⚠  Unknown agent: %q", name)
}

// AgentSwitched is the chat line after a successful agent profile change.
func AgentSwitched(name, mode string) string {
	return fmt.Sprintf("✦ Switched to %s agent (%s)", name, mode)
}

// JobNotFound is the chat line when a job id cannot be resolved.
func JobNotFound(id string) string {
	return fmt.Sprintf("⚠ Resume: job %s not found", ShortID(id))
}

// CannotResume is the chat line when a job is not in a resumable status.
func CannotResume(id, status string) string {
	return fmt.Sprintf("⚠ Cannot resume job %s (%s)", ShortID(id), status)
}

// ResumeFailed is the chat line when Enqueue of a resume request fails.
func ResumeFailed(err error) string {
	return fmt.Sprintf("⚠ Resume failed: %v", err)
}

// Resumed is the chat line after a successful foreground resume.
func Resumed(srcID, dstID string) string {
	return fmt.Sprintf("↻ Resumed %s → %s (foreground session)", ShortID(srcID), ShortID(dstID))
}

// ExportedSubtask is the chat line after writing a subtask export file.
func ExportedSubtask(path string) string {
	return fmt.Sprintf("✓ Exported subtask to %s", path)
}

// DeniedLine is the chat line for a permission-denied tool result.
func DeniedLine(r tool.Result) string {
	return "⊘ " + r.ToolName + ": permission denied"
}

// StripAssistantMarkup replaces leaked tool-call XML in the last assistant card.
func StripAssistantMarkup(last, assistantText string) (string, bool) {
	clean := thinkparse.Strip(assistantText)
	if strings.Contains(last, "<function=") || strings.Contains(last, "<tool_call>") {
		return clean, true
	}
	if clean != "" {
		return clean, true
	}
	return "", false
}

// BusyKind classifies composer input that arrived while the agent is busy.
type BusyKind int

const (
	// BusyPass means the send path should continue.
	BusyPass BusyKind = iota
	// BusyRejectSlash rejects a non-monitoring slash command.
	BusyRejectSlash
	// BusyShell runs a user "!" command inline.
	BusyShell
	// BusyQueue parks a plain prompt on the send queue.
	BusyQueue
)

// ClassifyBusy decides how to handle composer input during a live turn.
func ClassifyBusy(busy bool, text, trimmed string, shellOK, queueOK bool, reg *slash.Registry) BusyKind {
	if !busy || trimmed == "" || IsBusySafeSlash(trimmed, reg) {
		return BusyPass
	}
	if strings.HasPrefix(trimmed, "/") || slash.IsSlash(text) {
		return BusyRejectSlash
	}
	if shellOK {
		return BusyShell
	}
	if queueOK {
		return BusyQueue
	}
	return BusyPass
}
