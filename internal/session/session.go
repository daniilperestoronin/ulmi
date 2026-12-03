// Package session provides persistence for ulmi conversation sessions.
//
// A session captures the full conversation history, metadata (model, agent,
// token usage), and a human-readable title.  Two storage backends are
// available: SQLite (default) and a flat JSON file backend.
package session

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/daniilperestoronin/ulmi/internal/llm"
)

// Session is a single persisted conversation.
type Session struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`

	// Conversation context.
	Model    string        `json:"model"`
	Agent    string        `json:"agent"`
	Messages []llm.Message `json:"messages"`

	// Accumulated token statistics.
	InputTokens      int     `json:"input_tokens"`
	OutputTokens     int     `json:"output_tokens"`
	CacheReadTokens  int     `json:"cache_read_tokens,omitempty"`
	CacheWriteTokens int     `json:"cache_write_tokens,omitempty"`
	ToolCalls        int     `json:"tool_calls"`
	Cost             float64 `json:"cost"`

	// Turns records per user→agent interaction usage (optional; may be empty
	// for sessions created before turn tracking).
	Turns []TurnRecord `json:"turns,omitempty"`
}

// TurnRecord is the aggregated token/cost usage for one user turn
// (including every LLM call in the tool loop).
type TurnRecord struct {
	Model            string  `json:"model,omitempty"`
	InputTokens      int     `json:"input_tokens"`
	OutputTokens     int     `json:"output_tokens"`
	ReasoningTokens  int     `json:"reasoning_tokens,omitempty"`
	CacheReadTokens  int     `json:"cache_read_tokens,omitempty"`
	CacheWriteTokens int     `json:"cache_write_tokens,omitempty"`
	Cost             float64 `json:"cost"`
	APICalls         int     `json:"api_calls,omitempty"`
}

// MessageCount returns the number of non-system messages.
func (s *Session) MessageCount() int {
	n := 0
	for _, m := range s.Messages {
		if m.Role != llm.RoleSystem {
			n++
		}
	}
	return n
}

// MessagesJSON serialises the messages slice to JSON.
func (s *Session) MessagesJSON() ([]byte, error) {
	msgs := s.Messages
	if msgs == nil {
		msgs = []llm.Message{}
	}
	return json.Marshal(msgs)
}

// SetMessagesFromJSON deserialises messages from JSON.
func (s *Session) SetMessagesFromJSON(data []byte) error {
	return json.Unmarshal(data, &s.Messages)
}

// GenerateTitle derives a concise title from the first meaningful user message.
// Falls back to a timestamp-based title when no suitable message exists.
func (s *Session) GenerateTitle() string {
	for _, m := range s.Messages {
		if m.Role != llm.RoleUser || m.Content == "" {
			continue
		}
		// Skip slash commands.
		if strings.HasPrefix(strings.TrimSpace(m.Content), "/") {
			continue
		}
		title := strings.TrimSpace(m.Content)
		// Use first line only.
		if idx := strings.IndexByte(title, '\n'); idx >= 0 {
			title = title[:idx]
		}
		title = strings.TrimSpace(title)
		// Truncate to 60 runes.
		if utf8.RuneCountInString(title) > 60 {
			runes := []rune(title)
			title = string(runes[:57]) + "…"
		}
		return title
	}
	return fmt.Sprintf("Session %s", s.CreatedAt.Format("2006-01-02 15:04"))
}

// NewID generates a random UUID v4 string without external dependencies.
func NewID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	b[6] = (b[6] & 0x0f) | 0x40 // version 4
	b[8] = (b[8] & 0x3f) | 0x80 // variant bits
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}
