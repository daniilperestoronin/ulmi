package taskmgr

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/daniilperestoronin/ulmi/internal/tool"
)

// DefaultTranscriptBodyBytes is the max tool-result body stored for humans
// (Session view / peek). Matches bash model-output head/tail budget.
const DefaultTranscriptBodyBytes = tool.DefaultBashModelOutputBytes

// EntryKind classifies a live transcript line for sub-agent attach/peek views.
type EntryKind string

// Live transcript line kinds for sub-agent attach/peek views.
const (
	EntryProgress   EntryKind = "progress"
	EntryUser       EntryKind = "user"
	EntryAssistant  EntryKind = "assistant"
	EntryToolInvoke EntryKind = "tool_invoke"
	EntryToolResult EntryKind = "tool_result"
)

// TranscriptEntry is one append-only line in a sub-agent live transcript.
// Body holds the full (possibly head/tail-limited) tool output for humans;
// it is never injected into the parent LLM context.
type TranscriptEntry struct {
	Kind    EntryKind `json:"kind"`
	Text    string    `json:"text"`
	Body    string    `json:"body,omitempty"`
	IsError bool      `json:"is_error,omitempty"`
	At      time.Time `json:"at"`
}

// Transcript is an ordered, testable live log for a sub-agent job.
type Transcript struct {
	entries []TranscriptEntry
}

// NewTranscript creates an empty transcript.
func NewTranscript() *Transcript {
	return &Transcript{}
}

// FromJSON restores a transcript from persisted MessagesJSON.
func FromJSON(raw string) (*Transcript, error) {
	if raw == "" || raw == "[]" {
		return NewTranscript(), nil
	}
	var entries []TranscriptEntry
	if err := json.Unmarshal([]byte(raw), &entries); err != nil {
		return nil, fmt.Errorf("taskmgr: decode transcript: %w", err)
	}
	return &Transcript{entries: entries}, nil
}

// Append adds a line and returns the stored entry (timestamp assigned when zero).
func (t *Transcript) Append(kind EntryKind, text string) TranscriptEntry {
	return t.AppendEntry(TranscriptEntry{Kind: kind, Text: text})
}

// AppendEntry adds a full entry (including optional Body/IsError).
func (t *Transcript) AppendEntry(entry TranscriptEntry) TranscriptEntry {
	if t == nil {
		return TranscriptEntry{}
	}
	if entry.At.IsZero() {
		entry.At = time.Now()
	}
	t.entries = append(t.entries, entry)
	return entry
}

// Entries returns a snapshot of all lines.
func (t *Transcript) Entries() []TranscriptEntry {
	if t == nil || len(t.entries) == 0 {
		return nil
	}
	out := make([]TranscriptEntry, len(t.entries))
	copy(out, t.entries)
	return out
}

// Len returns the number of stored lines.
func (t *Transcript) Len() int {
	if t == nil {
		return 0
	}
	return len(t.entries)
}

// PeekLines returns the last n non-empty lines, oldest first.
func (t *Transcript) PeekLines(n int) []string {
	if t == nil || n <= 0 {
		return nil
	}
	var lines []string
	for i := len(t.entries) - 1; i >= 0 && len(lines) < n; i-- {
		text := t.entries[i].Text
		if text == "" {
			continue
		}
		lines = append(lines, formatTranscriptLine(t.entries[i]))
	}
	for i, j := 0, len(lines)-1; i < j; i, j = i+1, j-1 {
		lines[i], lines[j] = lines[j], lines[i]
	}
	return lines
}

// ToJSON serialises the transcript for SQLite persistence.
func (t *Transcript) ToJSON() (string, error) {
	if t == nil || len(t.entries) == 0 {
		return "[]", nil
	}
	raw, err := json.Marshal(t.entries)
	if err != nil {
		return "", fmt.Errorf("taskmgr: encode transcript: %w", err)
	}
	return string(raw), nil
}

// DisplayLines returns formatted transcript lines for UI rendering.
func DisplayLines(entries []TranscriptEntry) []string {
	if len(entries) == 0 {
		return nil
	}
	out := make([]string, 0, len(entries))
	for _, e := range entries {
		line := formatTranscriptLine(e)
		if line != "" {
			out = append(out, line)
		}
	}
	return out
}

func formatTranscriptLine(e TranscriptEntry) string {
	switch e.Kind {
	case EntryToolInvoke:
		return "⚒ " + e.Text
	case EntryToolResult:
		if e.Body == "" {
			return e.Text
		}
		// Peek/list keep a one-line preview; Session view uses Body via chat cards.
		preview := e.Body
		if len(preview) > 80 {
			preview = preview[:80] + "…"
		}
		return e.Text + " · " + compactOneLine(preview)
	case EntryUser:
		return "> " + e.Text
	case EntryAssistant:
		return e.Text
	case EntryProgress:
		return "… " + e.Text
	default:
		return e.Text
	}
}

func compactOneLine(s string) string {
	out := make([]byte, 0, len(s))
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch c {
		case '\n', '\r', '\t':
			out = append(out, ' ')
		default:
			out = append(out, c)
		}
	}
	return string(out)
}

// LimitTranscriptBody applies head/tail truncation for persisted tool bodies.
func LimitTranscriptBody(body string) string {
	limited, _ := tool.LimitHeadTail(body, DefaultTranscriptBodyBytes)
	return limited
}

// FormatToolResultChatContent builds a ChatModel tool-card string from a
// transcript tool_result entry ("✓ tool:\nbody").
func FormatToolResultChatContent(e TranscriptEntry) string {
	header := e.Text
	if header == "" {
		prefix := "✓"
		if e.IsError {
			prefix = "⚠"
		}
		header = prefix + " tool"
	}
	if e.Body == "" {
		return header
	}
	return header + ":\n" + e.Body
}

type transcriptKey struct{}

// TranscriptFunc receives live transcript entries from sub-agent runners.
type TranscriptFunc func(entry TranscriptEntry)

// WithTranscript attaches a transcript reporter to ctx.
func WithTranscript(ctx context.Context, fn TranscriptFunc) context.Context {
	if fn == nil {
		return ctx
	}
	return context.WithValue(ctx, transcriptKey{}, fn)
}

// ReportTranscript invokes the reporter stored in ctx, if any.
func ReportTranscript(ctx context.Context, kind EntryKind, text string) {
	ReportTranscriptEntry(ctx, TranscriptEntry{Kind: kind, Text: text})
}

// ReportTranscriptEntry invokes the reporter with a full entry (Body/IsError).
func ReportTranscriptEntry(ctx context.Context, entry TranscriptEntry) {
	if ctx == nil {
		return
	}
	if entry.Text == "" && entry.Body == "" {
		return
	}
	fn, ok := ctx.Value(transcriptKey{}).(TranscriptFunc)
	if !ok || fn == nil {
		return
	}
	if entry.At.IsZero() {
		entry.At = time.Now()
	}
	fn(entry)
}

type steerKey struct{}

// WithSteerChannel attaches a per-job steer input channel to ctx.
func WithSteerChannel(ctx context.Context, ch <-chan string) context.Context {
	if ch == nil {
		return ctx
	}
	return context.WithValue(ctx, steerKey{}, ch)
}

// SteerChannelFromContext returns the steer channel stored in ctx.
func SteerChannelFromContext(ctx context.Context) <-chan string {
	if ctx == nil {
		return nil
	}
	ch, _ := ctx.Value(steerKey{}).(<-chan string)
	return ch
}

// TrySteer non-blockingly reads one pending steer message, if any.
func TrySteer(ctx context.Context) (string, bool) {
	ch := SteerChannelFromContext(ctx)
	if ch == nil {
		return "", false
	}
	select {
	case msg, ok := <-ch:
		if !ok || msg == "" {
			return "", false
		}
		return msg, true
	default:
		return "", false
	}
}
