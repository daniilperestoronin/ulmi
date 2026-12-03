package taskmgr

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/daniilperestoronin/ulmi/internal/llm"
)

type historyKey struct{}

// HistoryFunc receives engine conversation snapshots for resume persistence.
type HistoryFunc func(msgs []llm.Message)

// WithHistory attaches a history reporter to ctx.
func WithHistory(ctx context.Context, fn HistoryFunc) context.Context {
	if fn == nil {
		return ctx
	}
	return context.WithValue(ctx, historyKey{}, fn)
}

// ReportHistory invokes the reporter stored in ctx, if any.
func ReportHistory(ctx context.Context, msgs []llm.Message) {
	if ctx == nil || len(msgs) == 0 {
		return
	}
	fn, ok := ctx.Value(historyKey{}).(HistoryFunc)
	if !ok || fn == nil {
		return
	}
	cp := make([]llm.Message, len(msgs))
	copy(cp, msgs)
	fn(cp)
}

// EncodeHistory serialises LLM messages for Subtask.HistoryJSON.
func EncodeHistory(msgs []llm.Message) (string, error) {
	if len(msgs) == 0 {
		return "[]", nil
	}
	raw, err := json.Marshal(msgs)
	if err != nil {
		return "", fmt.Errorf("taskmgr: encode history: %w", err)
	}
	return string(raw), nil
}

// DecodeHistory restores LLM messages from HistoryJSON.
func DecodeHistory(raw string) ([]llm.Message, error) {
	if raw == "" || raw == "[]" {
		return nil, nil
	}
	var msgs []llm.Message
	if err := json.Unmarshal([]byte(raw), &msgs); err != nil {
		return nil, fmt.Errorf("taskmgr: decode history: %w", err)
	}
	return msgs, nil
}

// HistoryFromTranscript builds a best-effort LLM history from a live transcript
// when HistoryJSON is missing (older jobs). Tool call IDs are synthetic.
func HistoryFromTranscript(entries []TranscriptEntry) []llm.Message {
	if len(entries) == 0 {
		return nil
	}
	var out []llm.Message
	callN := 0
	for _, e := range entries {
		switch e.Kind {
		case EntryUser:
			if e.Text != "" && !IsCancelFrame(e.Text) {
				out = append(out, llm.Message{Role: llm.RoleUser, Content: e.Text})
			}
		case EntryAssistant:
			if e.Text != "" {
				out = append(out, llm.Message{Role: llm.RoleAssistant, Content: e.Text})
			}
		case EntryToolInvoke:
			callN++
			id := fmt.Sprintf("resume-call-%d", callN)
			out = append(out, llm.Message{
				Role: llm.RoleAssistant,
				ToolCalls: []llm.ToolCall{{
					ID:        id,
					Name:      e.Text,
					Arguments: `{}`,
				}},
			})
		case EntryToolResult:
			id := fmt.Sprintf("resume-call-%d", callN)
			body := e.Body
			if body == "" {
				body = e.Text
			}
			out = append(out, llm.Message{
				Role:       llm.RoleTool,
				Content:    body,
				ToolCallID: id,
			})
		}
	}
	return out
}
