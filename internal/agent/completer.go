package agent

import (
	"context"
	"fmt"

	"github.com/daniilperestoronin/ulmi/internal/llm"
)

// Completer is the "get an assistant turn" port. Engine uses SendCompleter
// (Provider.Send). StreamCompleter drains Provider.Stream into a Response
// for blocking callers. The TUI keeps its own tea.Cmd stream adapter and
// does not call RunLoop; it shares orchestration via DecideNext and
// AfterToolRound rather than copying those steps.
type Completer interface {
	Complete(ctx context.Context, req *llm.Request) (*llm.Response, error)
}

// SendCompleter implements Completer via Provider.Send. Sub-agents keep this
// path; streaming sub-agents is a separate follow-up.
type SendCompleter struct {
	Provider llm.Provider
}

// Complete sends a non-streaming request.
func (c SendCompleter) Complete(ctx context.Context, req *llm.Request) (*llm.Response, error) {
	if c.Provider == nil {
		return nil, fmt.Errorf("completer: provider is nil")
	}
	resp, err := c.Provider.Send(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("send: %w", err)
	}
	return resp, nil
}

// StreamCompleter implements Completer by draining Provider.Stream.
type StreamCompleter struct {
	Provider llm.Provider
	// OnText receives visible text as it arrives; an error stops the turn.
	OnText func(string) error
}

// Complete opens a stream and accumulates text, tool calls, and usage.
func (c StreamCompleter) Complete(ctx context.Context, req *llm.Request) (*llm.Response, error) {
	if c.Provider == nil {
		return nil, fmt.Errorf("completer: provider is nil")
	}
	iter, err := c.Provider.Stream(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("stream: %w", err)
	}
	defer func() { _ = iter.Close() }() // stream iterator; close error is not actionable
	return drainStream(ctx, iter, c.OnText)
}

func drainStream(ctx context.Context, iter llm.StreamIterator, onText func(string) error) (*llm.Response, error) {
	resp := &llm.Response{}
	for {
		ev, err := iter.Next(ctx)
		if err != nil {
			return nil, fmt.Errorf("stream next: %w", err)
		}
		switch ev.Type {
		case llm.EventTextDelta:
			if onText != nil {
				if err := onText(ev.Content); err != nil {
					return nil, err
				}
			}
			resp.Content += ev.Content
		case llm.EventThinkingDelta, llm.EventToolCallDelta:
			// Thinking and tool-call fragments are not part of the final text.
		case llm.EventDone:
			if resp.Content == "" && ev.Content != "" && onText != nil {
				if err := onText(ev.Content); err != nil {
					return nil, err
				}
			}
			if ev.Content != "" {
				resp.Content = ev.Content
			}
			resp.ToolCalls = ev.ToolCalls
			if ev.Usage != nil {
				resp.Usage = *ev.Usage
			}
			return resp, nil
		}
	}
}
