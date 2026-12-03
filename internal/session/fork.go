package session

import (
	"fmt"
	"time"

	"github.com/daniilperestoronin/ulmi/internal/llm"
)

// Fork returns a deep copy of src with a new ID and title, suitable for
// branching the conversation into a parallel exploration path.
// When title is empty, the forked title is "Fork of <src.Title>".
func Fork(src *Session, title string) *Session {
	if src == nil {
		return &Session{
			ID:        NewID(),
			Title:     "Fork of session",
			CreatedAt: time.Now(),
			UpdatedAt: time.Now(),
			Messages:  []llm.Message{},
			Turns:     []TurnRecord{},
		}
	}

	now := time.Now()
	if title == "" {
		base := src.Title
		if base == "" {
			base = "session"
		}
		title = fmt.Sprintf("Fork of %s", base)
	}

	return &Session{
		ID:               NewID(),
		Title:            title,
		CreatedAt:        now,
		UpdatedAt:        now,
		Model:            src.Model,
		Agent:            src.Agent,
		Messages:         append([]llm.Message{}, src.Messages...),
		InputTokens:      src.InputTokens,
		OutputTokens:     src.OutputTokens,
		CacheReadTokens:  src.CacheReadTokens,
		CacheWriteTokens: src.CacheWriteTokens,
		ToolCalls:        src.ToolCalls,
		Cost:             src.Cost,
		Turns:            append([]TurnRecord{}, src.Turns...),
	}
}
