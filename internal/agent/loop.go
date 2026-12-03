package agent

import (
	"context"
	"errors"
	"fmt"

	"github.com/daniilperestoronin/ulmi/internal/logger"
)

const (
	// DefaultMaxLoops is the shared cap on LLM rounds (user prompt + tool
	// follow-ups) for both the headless Engine and the TUI stream adapter.
	DefaultMaxLoops = 20
	// MaxCompactFailures is how many consecutive no-op auto-compactions are
	// allowed before the circuit breaker stops retrying.
	MaxCompactFailures = 3
)

// ErrLoopCap is returned when AfterTools hits MaxLoops.
var ErrLoopCap = errors.New("agent loop exceeded max iterations")

// TurnStop maps a turn-ending error to logger.Stop* for EventTurnEnd.
func TurnStop(err error) string {
	switch {
	case err == nil:
		return logger.StopOK
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return logger.StopCancel
	case errors.Is(err, ErrLoopCap):
		return logger.StopLoopCap
	default:
		return logger.StopError
	}
}

// LoopState counts LLM rounds so the TUI event loop and Engine.Send share
// the same maxLoops policy.
type LoopState struct {
	Round    int
	MaxLoops int
}

// Reset starts a new user turn at round 0.
func (s *LoopState) Reset() {
	s.Round = 0
	if s.MaxLoops <= 0 {
		s.MaxLoops = DefaultMaxLoops
	}
}

// AfterTools records that a tool batch finished and another LLM round is
// about to start. It returns a non-nil error when the shared cap is hit.
func (s *LoopState) AfterTools() error {
	s.Round++
	maxLoops := s.MaxLoops
	if maxLoops <= 0 {
		maxLoops = DefaultMaxLoops
	}
	if s.Round >= maxLoops {
		return fmt.Errorf("%w: %d", ErrLoopCap, maxLoops)
	}
	return nil
}

// CompactBreaker is the shared auto-compact circuit breaker. Both Engine
// (mechanical CompactHistory) and the TUI (session.Compact) use it so the
// trip threshold is defined once.
type CompactBreaker struct {
	Failures int
}

// Tripped reports whether further compact attempts should be skipped.
func (b CompactBreaker) Tripped() bool {
	return b.Failures >= MaxCompactFailures
}

// Record updates the breaker after an attempt. removed==0 is a miss.
func (b *CompactBreaker) Record(removed int) {
	if b.Tripped() {
		return
	}
	if removed == 0 {
		b.Failures++
		return
	}
	b.Failures = 0
}
