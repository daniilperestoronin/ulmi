package logger_test

import (
	"slices"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/logger"
)

func TestEventConstants_JSONMsgValues(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		got  string
		want string
	}{
		{"EventTurnStart", logger.EventTurnStart, "turn_start"},
		{"EventTurnEnd", logger.EventTurnEnd, "turn_end"},
		{"EventLLMRound", logger.EventLLMRound, "llm_round"},
		{"EventLLMRetry", logger.EventLLMRetry, "llm_retry"},
		{"EventToolDone", logger.EventToolDone, "tool_done"},
		{"EventCompact", logger.EventCompact, "compact"},
		{"EventMCPConnect", logger.EventMCPConnect, "mcp_connect"},
		{"EventSessionSaved", logger.EventSessionSaved, "session_saved"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if tc.got != tc.want {
				t.Errorf("%s = %q, want %q", tc.name, tc.got, tc.want)
			}
		})
	}
}

func TestINFOEvents_AllowlistOmitsRetry(t *testing.T) {
	t.Parallel()
	got := logger.INFOEvents()
	want := []string{
		logger.EventTurnStart,
		logger.EventTurnEnd,
		logger.EventLLMRound,
		logger.EventToolDone,
		logger.EventCompact,
		logger.EventMCPConnect,
		logger.EventSessionSaved,
	}
	if !slices.Equal(got, want) {
		t.Errorf("INFOEvents = %v, want %v", got, want)
	}
	if slices.Contains(got, logger.EventLLMRetry) {
		t.Fatal("INFOEvents must omit llm_retry (WARN, not INFO)")
	}
}
