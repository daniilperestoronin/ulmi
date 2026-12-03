package openai

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/daniilperestoronin/ulmi/internal/llm"
)

// ── SSE stream iterator ───────────────────────────────────────────────────────

type streamIterator struct {
	body    io.ReadCloser
	scanner *bufio.Scanner
	done    bool

	// Accumulated tool calls from streaming deltas (index → partial call).
	pendingToolCalls map[int]*pendingToolCall

	// finishReason is set when a choice reports finish_reason; we keep reading
	// until the usage chunk (include_usage) or [DONE] before emitting EventDone.
	finishReason string
	usage        *llm.Usage
}

type pendingToolCall struct {
	id   string
	name string
	args strings.Builder
}

// Close implements llm.StreamIterator.
func (s *streamIterator) Close() error { return s.body.Close() }

// Next implements llm.StreamIterator.
func (s *streamIterator) Next(ctx context.Context) (llm.StreamEvent, error) {
	if err := ctx.Err(); err != nil {
		return llm.StreamEvent{}, err
	}
	if s.done {
		return s.eventDone(), nil
	}

	for s.scanner.Scan() {
		line := s.scanner.Text()

		payload, ok := llm.SSEDataPayload(line)
		if !ok {
			continue
		}

		if payload == llm.SSEDone {
			s.done = true
			return s.eventDone(), nil
		}

		var chunk openAIStreamChunk
		if err := json.Unmarshal([]byte(payload), &chunk); err != nil {
			return llm.StreamEvent{}, fmt.Errorf("parse chunk: %w", err)
		}

		if u := convertOpenAIUsagePtr(chunk.Usage); u != nil {
			s.usage = u
		}

		if len(chunk.Choices) == 0 {
			// Final usage-only chunk from stream_options.include_usage.
			if s.finishReason != "" {
				s.done = true
				return s.eventDone(), nil
			}
			continue
		}

		choice := chunk.Choices[0]

		// Accumulate tool call deltas.
		for _, tc := range choice.Delta.ToolCalls {
			if s.pendingToolCalls == nil {
				s.pendingToolCalls = make(map[int]*pendingToolCall)
			}
			if _, ok := s.pendingToolCalls[tc.Index]; !ok {
				s.pendingToolCalls[tc.Index] = &pendingToolCall{}
			}
			p := s.pendingToolCalls[tc.Index]
			if tc.ID != "" {
				p.id = tc.ID
			}
			if tc.Function.Name != "" {
				p.name = tc.Function.Name
			}
			p.args.WriteString(tc.Function.Arguments)
		}

		if choice.FinishReason != "" {
			s.finishReason = choice.FinishReason
		}

		// Emit reasoning/thinking content from o3/o4-mini models.
		if delta := choice.Delta.ReasoningContent; delta != "" {
			return llm.StreamEvent{Type: llm.EventThinkingDelta, Content: delta}, nil
		}

		if delta := choice.Delta.Content; delta != "" {
			return llm.StreamEvent{Type: llm.EventTextDelta, Content: delta}, nil
		}

		// Finished without a further content delta — wait for usage/[DONE].
		if s.finishReason != "" {
			continue
		}
	}

	if err := s.scanner.Err(); err != nil {
		return llm.StreamEvent{}, err
	}
	s.done = true
	return s.eventDone(), nil
}

func (s *streamIterator) eventDone() llm.StreamEvent {
	ev := llm.StreamEvent{Type: llm.EventDone, Usage: s.usage}
	if s.finishReason == "tool_calls" || len(s.pendingToolCalls) > 0 {
		ev.ToolCalls = s.finishToolCalls()
	}
	return ev
}

// finishToolCalls materialises accumulated partial tool calls into llm.ToolCall values.
func (s *streamIterator) finishToolCalls() []llm.ToolCall {
	if len(s.pendingToolCalls) == 0 {
		return nil
	}
	calls := make([]llm.ToolCall, len(s.pendingToolCalls))
	for idx, p := range s.pendingToolCalls {
		args := p.args.String()
		if args == "" {
			args = "{}"
		}
		calls[idx] = llm.ToolCall{ID: p.id, Name: p.name, Arguments: args}
	}
	return calls
}
