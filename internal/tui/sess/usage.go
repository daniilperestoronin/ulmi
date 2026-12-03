package sess

import (
	"github.com/daniilperestoronin/ulmi/internal/llm"
	"github.com/daniilperestoronin/ulmi/internal/session"
	"github.com/daniilperestoronin/ulmi/internal/tokencounter"
)

// RecordStreamUsage folds one LLM stream's usage into session and turn totals.
func (s *Runtime) RecordStreamUsage(info llm.ModelInfo, usage llm.Usage, model string) (sumTokens int, cost float64) {
	if s == nil {
		return 0, 0
	}
	callCost := tokencounter.CalculateUsageCost(info, usage)
	s.Stats.AddUsage(usage)
	s.Stats.TurnAcc.Usage = s.Stats.TurnAcc.Usage.Add(usage)
	s.Stats.TurnAcc.Cost += callCost
	s.Stats.TurnAcc.APICalls++
	s.Stats.TurnAcc.Model = model
	return s.Stats.SumTokens(), tokencounter.CalculateUsageCost(info, s.Stats.CostUsage())
}

// EstimateMissingUsage approximates tokens when the provider omitted usage.
func EstimateMissingUsage(model string, history []llm.Message, assistantText string) llm.Usage {
	counter := tokencounter.New(model)
	out := counter.Estimate(assistantText)
	in := counter.EstimateMessages(history)
	return llm.Usage{InputTokens: in, OutputTokens: out, TotalTokens: in + out}
}

// FinishTurn records the in-progress accumulator as a completed turn.
// Line is the footer to paint on the last assistant message; empty means no-op.
func (s *Runtime) FinishTurn() (line string, ok bool) {
	if s == nil || (s.Stats.TurnAcc.APICalls == 0 && s.Stats.TurnAcc.Usage.IsZero()) {
		return "", false
	}
	line = tokencounter.FormatUsageLine(s.Stats.TurnAcc.Usage, s.Stats.TurnAcc.Cost)
	s.Stats.LastTurn = s.Stats.TurnAcc
	s.Stats.Turns = append(s.Stats.Turns, session.TurnRecord{
		Model:            s.Stats.TurnAcc.Model,
		InputTokens:      s.Stats.TurnAcc.Usage.InputTokens,
		OutputTokens:     s.Stats.TurnAcc.Usage.OutputTokens,
		ReasoningTokens:  s.Stats.TurnAcc.Usage.ReasoningTokens,
		CacheReadTokens:  s.Stats.TurnAcc.Usage.CacheReadTokens,
		CacheWriteTokens: s.Stats.TurnAcc.Usage.CacheWriteTokens,
		Cost:             s.Stats.TurnAcc.Cost,
		APICalls:         s.Stats.TurnAcc.APICalls,
	})
	s.Stats.TurnAcc = Accumulator{}
	return line, true
}

// ApplyUsageTotals refreshes counters from persisted turns.
func (s *Runtime) ApplyUsageTotals(info llm.ModelInfo) (sumTokens int, cost float64) {
	if s == nil {
		return 0, 0
	}
	if len(s.Stats.Turns) > 0 {
		last := s.Stats.Turns[len(s.Stats.Turns)-1]
		s.Stats.LastTurn = Accumulator{
			Usage: llm.Usage{
				InputTokens:      last.InputTokens,
				OutputTokens:     last.OutputTokens,
				ReasoningTokens:  last.ReasoningTokens,
				CacheReadTokens:  last.CacheReadTokens,
				CacheWriteTokens: last.CacheWriteTokens,
			},
			Cost:     last.Cost,
			APICalls: last.APICalls,
			Model:    last.Model,
		}
	}
	return s.Stats.SumTokens(), tokencounter.CalculateUsageCost(info, s.Stats.CostUsage())
}

// TurnUsageLines formats persisted turn footers for the chat transcript.
func TurnUsageLines(turns []session.TurnRecord) []string {
	lines := make([]string, 0, len(turns))
	for _, t := range turns {
		u := llm.Usage{
			InputTokens:      t.InputTokens,
			OutputTokens:     t.OutputTokens,
			ReasoningTokens:  t.ReasoningTokens,
			CacheReadTokens:  t.CacheReadTokens,
			CacheWriteTokens: t.CacheWriteTokens,
		}
		if line := tokencounter.FormatUsageLine(u, t.Cost); line != "" {
			lines = append(lines, line)
		}
	}
	return lines
}

// AddJobUsage folds a completed sub-agent job's tokens into the parent session.
func (s *Runtime) AddJobUsage(info llm.ModelInfo, in, out int, intoTurn bool) (sumTokens int, addedCost float64) {
	if s == nil || (in == 0 && out == 0) {
		return 0, 0
	}
	usage := llm.Usage{InputTokens: in, OutputTokens: out, TotalTokens: in + out}
	cost := tokencounter.CalculateUsageCost(info, usage)
	s.Stats.AddUsage(usage)
	if intoTurn {
		s.Stats.TurnAcc.Usage = s.Stats.TurnAcc.Usage.Add(usage)
		s.Stats.TurnAcc.Cost += cost
	}
	return s.Stats.SumTokens(), cost
}
