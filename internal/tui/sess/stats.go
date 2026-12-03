package sess

import (
	"github.com/daniilperestoronin/ulmi/internal/llm"
	"github.com/daniilperestoronin/ulmi/internal/session"
)

// Accumulator aggregates usage across every LLM call in one user turn
// (including the tool loop).
type Accumulator struct {
	Usage    llm.Usage
	Cost     float64
	APICalls int
	Model    string
	NTools   int
}

// Stats aggregates token, cost and tool-call counters for the active
// session. App is copied by value on every Bubble Tea message, so Stats
// deliberately holds no pointers that must not be shared across those copies.
type Stats struct {
	InputTokens      int
	OutputTokens     int
	CacheReadTokens  int
	CacheWriteTokens int
	ToolCallCount    int

	TurnAcc  Accumulator          // in-progress user turn
	LastTurn Accumulator          // most recently completed turn
	Turns    []session.TurnRecord // completed turns, shown in the details panel
}

// SumTokens returns the running total of prompt, completion and cache tokens.
func (s Stats) SumTokens() int {
	return s.InputTokens + s.OutputTokens + s.CacheReadTokens + s.CacheWriteTokens
}

// CostUsage builds the llm.Usage used to compute the aggregate session cost.
func (s Stats) CostUsage() llm.Usage {
	return llm.Usage{
		InputTokens:      s.InputTokens,
		OutputTokens:     s.OutputTokens,
		CacheReadTokens:  s.CacheReadTokens,
		CacheWriteTokens: s.CacheWriteTokens,
	}
}

// AddUsage folds one LLM call's token counts into the session totals.
func (s *Stats) AddUsage(usage llm.Usage) {
	s.InputTokens += usage.InputTokens
	s.OutputTokens += usage.OutputTokens
	s.CacheReadTokens += usage.CacheReadTokens
	s.CacheWriteTokens += usage.CacheWriteTokens
}

// Reset clears every counter for a fresh session.
func (s *Stats) Reset() {
	*s = Stats{}
}

// LoadFrom replaces the counters and turn history from a persisted session.
func (s *Stats) LoadFrom(sess *session.Session) {
	s.InputTokens = sess.InputTokens
	s.OutputTokens = sess.OutputTokens
	s.CacheReadTokens = sess.CacheReadTokens
	s.CacheWriteTokens = sess.CacheWriteTokens
	s.ToolCallCount = sess.ToolCalls
	s.Turns = append([]session.TurnRecord(nil), sess.Turns...)
}
