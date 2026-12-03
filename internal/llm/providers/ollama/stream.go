package ollama

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/daniilperestoronin/ulmi/internal/llm"
	"github.com/daniilperestoronin/ulmi/internal/llm/thinkparse"
)

// ── stream iterator ────────────────────────────────────────────────────────────

type streamIterator struct {
	body             io.ReadCloser
	scanner          *bufio.Scanner
	done             bool
	pendingToolCalls []ollamaToolCall // accumulated across non-done chunks
	pendingContent   strings.Builder  // accumulated text for XML tool-call fallback
	thinkSplit       thinkparse.Splitter
	pendingText      string // buffered visible text waiting to be emitted after a thinking event
}

// Next implements llm.StreamIterator.
func (s *streamIterator) Next(ctx context.Context) (llm.StreamEvent, error) {
	if err := ctx.Err(); err != nil {
		return llm.StreamEvent{}, err
	}
	if s.done {
		return llm.StreamEvent{Type: llm.EventDone}, nil
	}

	// Drain any buffered visible text from a previous split.
	if s.pendingText != "" {
		text := s.pendingText
		s.pendingText = ""
		return llm.StreamEvent{Type: llm.EventTextDelta, Content: text}, nil
	}

	for s.scanner.Scan() {
		line := strings.TrimSpace(s.scanner.Text())
		if line == "" {
			continue
		}

		var chunk ollamaChunk
		if err := json.Unmarshal([]byte(line), &chunk); err != nil {
			return llm.StreamEvent{}, fmt.Errorf("parse chunk: %w", err)
		}

		if chunk.Done {
			s.done = true
			ev := llm.StreamEvent{
				Type: llm.EventDone,
				Usage: &llm.Usage{
					InputTokens:  chunk.PromptEvalCount,
					OutputTokens: chunk.EvalCount,
					TotalTokens:  chunk.PromptEvalCount + chunk.EvalCount,
				},
			}
			// Merge tool calls from non-done chunks (qwen3-coder sends them
			// before done=true) with any that appear in the done chunk itself.
			all := append([]ollamaToolCall(nil), s.pendingToolCalls...)
			all = append(all, chunk.Message.ToolCalls...)
			content := s.pendingContent.String()
			if chunk.Message.Content != "" {
				content += chunk.Message.Content
			}
			calls, clean := mergeToolCalls(all, content)
			if len(calls) > 0 {
				ev.ToolCalls = calls
				ev.Content = clean
			}
			return ev, nil
		}

		// Accumulate tool calls that arrive in non-done chunks (qwen3-coder style).
		if len(chunk.Message.ToolCalls) > 0 {
			s.pendingToolCalls = append(s.pendingToolCalls, chunk.Message.ToolCalls...)
		}

		if chunk.Message.Content != "" {
			s.pendingContent.WriteString(chunk.Message.Content)
			thinking, text := s.thinkSplit.Push(chunk.Message.Content)
			if thinking != "" {
				if text != "" {
					s.pendingText = text
				}
				return llm.StreamEvent{Type: llm.EventThinkingDelta, Content: thinking}, nil
			}
			if text != "" {
				return llm.StreamEvent{Type: llm.EventTextDelta, Content: text}, nil
			}
		}
	}

	if err := s.scanner.Err(); err != nil {
		return llm.StreamEvent{}, err
	}

	s.done = true
	return llm.StreamEvent{Type: llm.EventDone}, nil
}

// Close implements llm.StreamIterator.
func (s *streamIterator) Close() error {
	return s.body.Close()
}
