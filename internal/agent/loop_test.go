package agent_test

import (
	"context"
	"errors"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/agent"
	"github.com/daniilperestoronin/ulmi/internal/logger"
)

func TestLoopState_AfterTools_CapsRounds(t *testing.T) {
	t.Parallel()

	s := agent.LoopState{MaxLoops: 3}
	if err := s.AfterTools(); err != nil {
		t.Fatalf("round 1: %v", err)
	}
	if err := s.AfterTools(); err != nil {
		t.Fatalf("round 2: %v", err)
	}
	if err := s.AfterTools(); err == nil {
		t.Fatal("expected cap error on round 3")
	} else if !errors.Is(err, agent.ErrLoopCap) {
		t.Fatalf("err = %v, want ErrLoopCap", err)
	}
	if s.Round != 3 {
		t.Fatalf("Round = %d, want 3", s.Round)
	}
}

func TestLoopState_Reset(t *testing.T) {
	t.Parallel()

	s := agent.LoopState{Round: 9, MaxLoops: 3}
	s.Reset()
	if s.Round != 0 {
		t.Fatalf("Round after Reset = %d, want 0", s.Round)
	}
	if s.MaxLoops != 3 {
		t.Fatalf("MaxLoops = %d, want 3", s.MaxLoops)
	}
}

func TestLoopState_DefaultMaxLoops(t *testing.T) {
	t.Parallel()

	var s agent.LoopState
	s.Reset()
	if s.MaxLoops != agent.DefaultMaxLoops {
		t.Fatalf("MaxLoops = %d, want %d", s.MaxLoops, agent.DefaultMaxLoops)
	}
}

func TestTurnStop(t *testing.T) {
	t.Parallel()
	tests := []struct {
		err  error
		want string
	}{
		{err: nil, want: logger.StopOK},
		{err: errors.New("provider down"), want: logger.StopError},
		{err: context.Canceled, want: logger.StopCancel},
		{err: context.DeadlineExceeded, want: logger.StopCancel},
		{err: agent.ErrLoopCap, want: logger.StopLoopCap},
		{err: errors.Join(agent.ErrLoopCap), want: logger.StopLoopCap},
	}
	for _, tc := range tests {
		t.Run(tc.want+"_"+errorName(tc.err), func(t *testing.T) {
			t.Parallel()
			if got := agent.TurnStop(tc.err); got != tc.want {
				t.Fatalf("TurnStop(%v) = %q, want %q", tc.err, got, tc.want)
			}
		})
	}
}

func errorName(err error) string {
	if err == nil {
		return "nil"
	}
	return err.Error()
}

func TestCompactBreaker_TripsAndStops(t *testing.T) {
	t.Parallel()

	var b agent.CompactBreaker
	for i := range agent.MaxCompactFailures {
		if b.Tripped() {
			t.Fatalf("tripped early at %d", i)
		}
		b.Record(0)
	}
	if !b.Tripped() {
		t.Fatal("expected tripped after MaxCompactFailures misses")
	}
	b.Record(0)
	if b.Failures != agent.MaxCompactFailures {
		t.Fatalf("Failures kept climbing: %d", b.Failures)
	}
	b.Record(4)
	if !b.Tripped() || b.Failures != agent.MaxCompactFailures {
		t.Fatal("tripped breaker must ignore later successes")
	}
}

func TestCompactBreaker_ResetsOnSuccess(t *testing.T) {
	t.Parallel()

	b := agent.CompactBreaker{Failures: 2}
	b.Record(3)
	if b.Failures != 0 {
		t.Fatalf("Failures = %d, want 0", b.Failures)
	}
}
