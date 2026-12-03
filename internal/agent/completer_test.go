package agent_test

import (
	"context"
	"errors"
	"io"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/agent"
	"github.com/daniilperestoronin/ulmi/internal/llm"
)

type scriptedStream struct {
	events []llm.StreamEvent
	i      int
}

func (s *scriptedStream) Next(context.Context) (llm.StreamEvent, error) {
	if s.i >= len(s.events) {
		return llm.StreamEvent{}, io.EOF
	}
	ev := s.events[s.i]
	s.i++
	return ev, nil
}

func (s *scriptedStream) Close() error { return nil }

type streamProvider struct {
	iter llm.StreamIterator
	err  error
}

func (p streamProvider) ID() string          { return "mock" }
func (p streamProvider) SupportsTools() bool { return true }
func (p streamProvider) Send(context.Context, *llm.Request) (*llm.Response, error) {
	return nil, errors.New("send not used")
}
func (p streamProvider) Stream(context.Context, *llm.Request) (llm.StreamIterator, error) {
	if p.err != nil {
		return nil, p.err
	}
	return p.iter, nil
}

func TestStreamCompleter_Complete_AccumulatesTurn(t *testing.T) {
	t.Parallel()

	iter := &scriptedStream{events: []llm.StreamEvent{
		{Type: llm.EventTextDelta, Content: "Hel"},
		{Type: llm.EventTextDelta, Content: "lo"},
		{Type: llm.EventThinkingDelta, Content: "secret"},
		{
			Type:      llm.EventDone,
			ToolCalls: []llm.ToolCall{{ID: "c1", Name: "read"}},
			Usage:     &llm.Usage{InputTokens: 3, OutputTokens: 2},
		},
	}}
	c := agent.StreamCompleter{Provider: streamProvider{iter: iter}}
	resp, err := c.Complete(context.Background(), &llm.Request{Model: "mock"})
	if err != nil {
		t.Fatalf("Complete: %v", err)
	}
	if resp.Content != "Hello" {
		t.Fatalf("Content = %q, want Hello", resp.Content)
	}
	if len(resp.ToolCalls) != 1 || resp.ToolCalls[0].Name != "read" {
		t.Fatalf("ToolCalls = %+v", resp.ToolCalls)
	}
	if resp.Usage.InputTokens != 3 || resp.Usage.OutputTokens != 2 {
		t.Fatalf("Usage = %+v", resp.Usage)
	}
}

func TestStreamCompleter_Complete_EventDoneReplacesText(t *testing.T) {
	t.Parallel()

	iter := &scriptedStream{events: []llm.StreamEvent{
		{Type: llm.EventTextDelta, Content: "partial"},
		{Type: llm.EventDone, Content: "final"},
	}}
	c := agent.StreamCompleter{Provider: streamProvider{iter: iter}}
	resp, err := c.Complete(context.Background(), &llm.Request{Model: "mock"})
	if err != nil {
		t.Fatalf("Complete: %v", err)
	}
	if resp.Content != "final" {
		t.Fatalf("Content = %q, want final", resp.Content)
	}
}

func TestSendCompleter_Complete_NilProvider(t *testing.T) {
	t.Parallel()

	_, err := (agent.SendCompleter{}).Complete(context.Background(), &llm.Request{})
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestStreamCompleter_Complete_NextError(t *testing.T) {
	t.Parallel()

	c := agent.StreamCompleter{Provider: streamProvider{iter: &scriptedStream{}}}
	_, err := c.Complete(t.Context(), &llm.Request{Model: "mock"})
	if err == nil {
		t.Fatal("expected error")
	}
	if !errors.Is(err, io.EOF) {
		t.Fatalf("err = %v, want wrap of EOF", err)
	}
}

func TestStreamCompleter_Complete_StopsOnOutputError(t *testing.T) {
	t.Parallel()
	outputErr := errors.New("output closed")
	iter := &scriptedStream{events: []llm.StreamEvent{
		{Type: llm.EventTextDelta, Content: "hello"},
		{Type: llm.EventDone, ToolCalls: []llm.ToolCall{{ID: "write-1", Name: "write"}}},
	}}
	c := agent.StreamCompleter{Provider: streamProvider{iter: iter}, OnText: func(string) error { return outputErr }}
	if _, err := c.Complete(t.Context(), &llm.Request{}); !errors.Is(err, outputErr) {
		t.Fatalf("error=%v", err)
	}
	if iter.i != 1 {
		t.Fatalf("consumed tool calls after output failed: %d events", iter.i)
	}
}

func TestStreamCompleter_Complete_ForwardsText(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name   string
		events []llm.StreamEvent
		want   string
	}{
		{"deltas", []llm.StreamEvent{{Type: llm.EventTextDelta, Content: "hello"}, {Type: llm.EventThinkingDelta, Content: "private"}, {Type: llm.EventDone, Content: "hello"}}, "hello"},
		{"done only", []llm.StreamEvent{{Type: llm.EventDone, Content: "hello"}}, "hello"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var text string
			c := agent.StreamCompleter{Provider: streamProvider{iter: &scriptedStream{events: tc.events}}, OnText: func(s string) error { text += s; return nil }}
			if _, err := c.Complete(t.Context(), &llm.Request{}); err != nil {
				t.Fatal(err)
			}
			if text != tc.want {
				t.Fatalf("text=%q want %q", text, tc.want)
			}
		})
	}
}
