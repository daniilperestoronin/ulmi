package logger

// Canonical slog message values for turn reconstruction. JSON "msg" equals
// the constant. New INFO turn events must be added here first.
const (
	EventTurnStart    = "turn_start"
	EventTurnEnd      = "turn_end"
	EventLLMRound     = "llm_round"
	EventLLMRetry     = "llm_retry"
	EventToolDone     = "tool_done"
	EventCompact      = "compact"
	EventMCPConnect   = "mcp_connect"
	EventSessionSaved = "session_saved"
)

// INFOEvents returns the allowlist of canonical INFO msg values used to
// reconstruct a TUI or headless turn. EventLLMRetry is WARN, not INFO, and
// is omitted. Bootstrap records (logger started, starting TUI, …) are
// outside this list.
func INFOEvents() []string {
	return []string{
		EventTurnStart,
		EventTurnEnd,
		EventLLMRound,
		EventToolDone,
		EventCompact,
		EventMCPConnect,
		EventSessionSaved,
	}
}
