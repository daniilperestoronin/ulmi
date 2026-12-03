package session

import (
	"context"
	"fmt"
	"strings"

	"github.com/daniilperestoronin/ulmi/internal/llm"
)

const compactToolResultRunes = 200

// CompactResult holds the output of a Compact call.
type CompactResult struct {
	// History is the shortened conversation history ready to replace the old one.
	History []llm.Message
	// Summary is the human-readable summary produced by the LLM.
	Summary string
}

// compactConfig holds the resolved options for a Compact call.
type compactConfig struct {
	keepRecent int
}

// CompactOption configures a Compact call.
type CompactOption func(*compactConfig)

// WithKeepRecent keeps the last n messages verbatim, summarising only the older
// middle. The boundary is aligned to a whole turn so tool_use/tool_result pairs
// in the kept tail stay intact. n <= 0 summarises the entire conversation.
func WithKeepRecent(n int) CompactOption {
	return func(c *compactConfig) { c.keepRecent = n }
}

// Compact summarises the conversation history using the LLM to reduce token
// usage. Leading system messages are always preserved. The older middle is
// replaced with a marker/summary pair; with WithKeepRecent the most recent
// turns are kept verbatim so their tool_use/tool_result pairs survive. Tool
// calls and results are included in the summary prompt.
func Compact(
	ctx context.Context,
	provider llm.Provider,
	model string,
	history []llm.Message,
	opts ...CompactOption,
) (*CompactResult, error) {
	if len(history) == 0 {
		return &CompactResult{}, nil
	}

	var cfg compactConfig
	for _, opt := range opts {
		opt(&cfg)
	}

	sysCount := leadingSystemCount(history)
	cutTo := len(history)
	if cfg.keepRecent > 0 {
		cutTo = alignTailStart(history, len(history)-cfg.keepRecent, sysCount)
	}
	middle := history[sysCount:cutTo]
	if len(middle) == 0 {
		// The tail already covers everything after the system prompt; nothing
		// worth summarising, so leave the history untouched.
		return &CompactResult{History: history}, nil
	}

	resp, err := provider.Send(ctx, &llm.Request{
		Model:    model,
		Messages: []llm.Message{{Role: llm.RoleUser, Content: compactTranscript(middle)}},
	})
	if err != nil {
		return nil, fmt.Errorf("compact: summarise: %w", err)
	}

	summary := strings.TrimSpace(resp.Content)
	newHistory := append([]llm.Message(nil), history[:sysCount]...)
	newHistory = append(newHistory,
		llm.Message{
			Role:    llm.RoleUser,
			Content: "[Previous conversation has been compacted. Summary below:]",
		},
		llm.Message{Role: llm.RoleAssistant, Content: summary},
	)
	newHistory = append(newHistory, history[cutTo:]...)
	return &CompactResult{History: newHistory, Summary: summary}, nil
}

func leadingSystemCount(history []llm.Message) int {
	n := 0
	for n < len(history) && history[n].Role == llm.RoleSystem {
		n++
	}
	return n
}

// alignTailStart moves the tail boundary earlier while it would begin on a
// tool_result, so the assistant turn that issued the tool_use stays with its
// results instead of being orphaned in the summarised middle.
func alignTailStart(history []llm.Message, cutTo, sysCount int) int {
	if cutTo < sysCount {
		cutTo = sysCount
	}
	for cutTo > sysCount && cutTo < len(history) && history[cutTo].Role == llm.RoleTool {
		cutTo--
	}
	return cutTo
}

func compactTranscript(history []llm.Message) string {
	var sb strings.Builder
	sb.WriteString("Summarise the following conversation concisely so it can serve " +
		"as context for continuing the work. Focus on key decisions, code changes, " +
		"files modified, tool activity, and open tasks. Be brief.\n\nConversation:\n")
	for _, m := range history {
		writeCompactTurn(&sb, m)
	}
	return sb.String()
}

func writeCompactTurn(sb *strings.Builder, m llm.Message) {
	switch m.Role {
	case llm.RoleUser:
		sb.WriteString("User: ")
		sb.WriteString(m.Content)
		sb.WriteByte('\n')
	case llm.RoleAssistant:
		writeCompactAssistant(sb, m)
	case llm.RoleTool:
		sb.WriteString("Tool")
		if m.ToolCallID != "" {
			fmt.Fprintf(sb, " (%s)", m.ToolCallID)
		}
		sb.WriteString(": ")
		sb.WriteString(truncateRunes(m.Content, compactToolResultRunes))
		sb.WriteByte('\n')
	}
}

func writeCompactAssistant(sb *strings.Builder, m llm.Message) {
	if m.Content != "" {
		sb.WriteString("Assistant: ")
		sb.WriteString(m.Content)
		sb.WriteByte('\n')
	}
	if len(m.ToolCalls) == 0 {
		return
	}
	sb.WriteString("Assistant called tools:")
	for _, tc := range m.ToolCalls {
		sb.WriteByte(' ')
		sb.WriteString(tc.Name)
	}
	sb.WriteByte('\n')
}

func truncateRunes(s string, limit int) string {
	r := []rune(s)
	if len(r) <= limit {
		return s
	}
	return string(r[:limit]) + "…"
}
