package agent_test

import (
	"context"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/agent"
	"github.com/daniilperestoronin/ulmi/internal/taskmgr"
)

func TestSteerableRunner_AcceptsFollowUp(t *testing.T) {
	prov := &mockProvider{turns: []providerTurn{
		{content: "first"},
		{content: "second"},
	}}
	eng := agent.NewEngine(prov, "mock/test")
	runner := agent.NewSteerableRunner(eng)

	steerCh := make(chan string, 1)
	steerCh <- "follow up"

	ctx := taskmgr.WithSteerChannel(context.Background(), steerCh)
	got, err := runner.Run(ctx, "initial")
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if got != "second" {
		t.Errorf("got %q, want second", got)
	}
	if prov.calls.Load() != 2 {
		t.Errorf("calls = %d, want 2", prov.calls.Load())
	}
}

func TestSteerableRunner_CompletesWithoutBlocking(t *testing.T) {
	prov := &mockProvider{turns: []providerTurn{
		{content: "done"},
	}}
	eng := agent.NewEngine(prov, "mock/test")
	runner := agent.NewSteerableRunner(eng)

	// Open steer channel with no messages must not deadlock.
	steerCh := make(chan string, 1)
	ctx := taskmgr.WithSteerChannel(context.Background(), steerCh)
	got, err := runner.Run(ctx, "initial")
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if got != "done" {
		t.Errorf("got %q, want done", got)
	}
}
