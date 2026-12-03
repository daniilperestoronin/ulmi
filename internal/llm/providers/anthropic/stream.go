package anthropic

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/daniilperestoronin/ulmi/internal/llm"
)

type pendingToolCall struct {
	id   string
	name string
	args strings.Builder
}

type streamIterator struct {
	body    io.ReadCloser
	scanner *bufio.Scanner
	done    bool

	// Accumulates event type across the two-line SSE pairs ("event:\ndata:").
	pendingEventType string
	pendingToolCalls map[int]*pendingToolCall
	usage            llm.Usage
}

// Close implements llm.StreamIterator.
func (s *streamIterator) Close() error { return s.body.Close() }

// Next implements llm.StreamIterator.
func (s *streamIterator) Next(ctx context.Context) (llm.StreamEvent, error) { //nolint:cyclop,funlen // SSE event types mapped to llm.StreamEvent
	if err := ctx.Err(); err != nil {
		return llm.StreamEvent{}, err
	}
	if s.done {
		return s.eventDone(), nil
	}

	for s.scanner.Scan() {
		line := s.scanner.Text()

		if name, ok := llm.SSEEventName(line); ok {
			s.pendingEventType = name
			continue
		}

		payload, ok := llm.SSEDataPayload(line)
		if !ok {
			continue
		}
		eventType := s.pendingEventType
		s.pendingEventType = ""

		switch eventType {
		case "message_start":
			var ms messageStartEvent
			if err := json.Unmarshal([]byte(payload), &ms); err == nil {
				s.applyUsage(ms.Message.Usage)
			}

		case "message_stop":
			s.done = true
			return s.eventDone(), nil

		case "content_block_start":
			var start contentBlockStart
			if err := json.Unmarshal([]byte(payload), &start); err != nil {
				continue
			}
			if start.ContentBlock.Type != "tool_use" {
				continue
			}
			if s.pendingToolCalls == nil {
				s.pendingToolCalls = make(map[int]*pendingToolCall)
			}
			s.pendingToolCalls[start.Index] = &pendingToolCall{
				id:   start.ContentBlock.ID,
				name: start.ContentBlock.Name,
			}

		case "content_block_delta":
			var delta contentBlockDelta
			if err := json.Unmarshal([]byte(payload), &delta); err != nil {
				return llm.StreamEvent{}, fmt.Errorf("parse delta: %w", err)
			}
			switch delta.Delta.Type {
			case "text_delta":
				if t := delta.Delta.Text; t != "" {
					return llm.StreamEvent{Type: llm.EventTextDelta, Content: t}, nil
				}
			case "thinking_delta":
				if t := delta.Delta.Thinking; t != "" {
					return llm.StreamEvent{Type: llm.EventThinkingDelta, Content: t}, nil
				}
			case "input_json_delta":
				if p := s.pendingToolCalls[delta.Index]; p != nil {
					p.args.WriteString(delta.Delta.PartialJSON)
				}
			}

		case "message_delta":
			// Contains stop_reason and final usage — keep reading until message_stop.
			var md messageDeltaEvent
			if err := json.Unmarshal([]byte(payload), &md); err == nil {
				s.applyUsage(md.Usage)
			}
		}
	}

	if err := s.scanner.Err(); err != nil {
		return llm.StreamEvent{}, err
	}
	s.done = true
	return s.eventDone(), nil
}

func (s *streamIterator) applyUsage(u anthropicUsage) {
	if u.InputTokens > 0 {
		s.usage.InputTokens = u.InputTokens
	}
	if u.OutputTokens > 0 {
		s.usage.OutputTokens = u.OutputTokens
	}
	if u.CacheCreationInputTokens > 0 {
		s.usage.CacheWriteTokens = u.CacheCreationInputTokens
	}
	if u.CacheReadInputTokens > 0 {
		s.usage.CacheReadTokens = u.CacheReadInputTokens
	}
	s.usage.TotalTokens = s.usage.InputTokens + s.usage.OutputTokens +
		s.usage.CacheReadTokens + s.usage.CacheWriteTokens
}

func (s *streamIterator) eventDone() llm.StreamEvent {
	ev := llm.StreamEvent{Type: llm.EventDone, ToolCalls: s.finishToolCalls()}
	if !s.usage.IsZero() {
		u := s.usage
		ev.Usage = &u
	}
	return ev
}

func (s *streamIterator) finishToolCalls() []llm.ToolCall {
	if len(s.pendingToolCalls) == 0 {
		return nil
	}
	maxIdx := -1
	for idx := range s.pendingToolCalls {
		if idx > maxIdx {
			maxIdx = idx
		}
	}
	calls := make([]llm.ToolCall, 0, len(s.pendingToolCalls))
	for idx := 0; idx <= maxIdx; idx++ {
		p, ok := s.pendingToolCalls[idx]
		if !ok {
			continue
		}
		args := p.args.String()
		if args == "" {
			args = "{}"
		}
		calls = append(calls, llm.ToolCall{
			ID:        p.id,
			Name:      p.name,
			Arguments: args,
		})
	}
	return calls
}
