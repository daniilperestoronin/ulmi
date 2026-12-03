package sess

import (
	"context"
	"log/slog"

	"github.com/daniilperestoronin/ulmi/internal/prompthistory"
)

// PromptTexts extracts navigator strings from stored prompt-history entries.
func PromptTexts(entries []prompthistory.Entry) []string {
	texts := make([]string, 0, len(entries))
	for _, e := range entries {
		texts = append(texts, e.Text)
	}
	return texts
}

// ReloadPromptNav loads cwd-scoped entries into nav.
func ReloadPromptNav(ctx context.Context, store prompthistory.Store, nav *prompthistory.Navigator, cwd string) {
	if store == nil || nav == nil {
		return
	}
	entries, err := store.List(ctx, prompthistory.ListOptions{CWD: cwd})
	if err != nil {
		slog.WarnContext(ctx, "prompt history list failed", "err", err)
		return
	}
	nav.SetEntries(PromptTexts(entries))
}

// PromptHist is composer ↑/↓ / Ctrl+R recall. App holds *PromptHist
// (never nil after New). Mutate fields; do not replace the pointer.
type PromptHist struct {
	Store prompthistory.Store
	Nav   *prompthistory.Navigator
	Max   int
}

// NewPromptHist allocates an empty prompt-history bucket.
func NewPromptHist() *PromptHist {
	return &PromptHist{}
}

// PromptRecord is the history sink and composer text RecordPrompt persists.
type PromptRecord struct {
	Store     prompthistory.Store
	Nav       *prompthistory.Navigator
	Text      string
	CWD       string
	SessionID string
	Limit     int
}

// RecordPrompt pushes text into nav and persists it (trim when max > 0).
func RecordPrompt(ctx context.Context, in PromptRecord) {
	if in.Text == "" {
		return
	}
	if in.Nav != nil {
		in.Nav.Push(in.Text)
	}
	if in.Store == nil {
		return
	}
	err := in.Store.Append(ctx, &prompthistory.Entry{
		Text:      in.Text,
		CWD:       in.CWD,
		SessionID: in.SessionID,
	})
	if err != nil {
		slog.WarnContext(ctx, "prompt history append failed", "err", err)
		return
	}
	if in.Limit > 0 {
		if err := in.Store.Trim(ctx, in.Limit); err != nil {
			slog.WarnContext(ctx, "prompt history trim failed", "err", err)
		}
	}
}
