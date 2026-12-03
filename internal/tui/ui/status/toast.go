package status

import (
	"fmt"
	"strings"
	"time"

	"charm.land/lipgloss/v2"

	"github.com/daniilperestoronin/ulmi/internal/theme"
)

// ToastKind selects toast styling.
type ToastKind int

// Toast visual styles.
const (
	ToastInfo ToastKind = iota
	ToastSuccess
	ToastError
)

// ToastModel is a transient bottom notification.
type ToastModel struct {
	text      string
	kind      ToastKind
	expiresAt time.Time
	width     int
}

// NewToast creates a toast that expires after d.
func NewToast(text string, kind ToastKind, d time.Duration) ToastModel {
	if d <= 0 {
		d = 4 * time.Second
	}
	return ToastModel{text: text, kind: kind, expiresAt: time.Now().Add(d)}
}

// SetWidth updates toast width.
func (m *ToastModel) SetWidth(w int) { m.width = w }

// Alive reports whether the toast should still be shown.
func (m ToastModel) Alive() bool {
	return m.text != "" && time.Now().Before(m.expiresAt)
}

// View renders the toast strip.
func (m ToastModel) View(th theme.Theme) string {
	if !m.Alive() {
		return ""
	}
	t := th
	fg := t.Primary
	switch m.kind {
	case ToastSuccess:
		fg = t.Success
	case ToastError:
		fg = t.Error
	}
	style := lipgloss.NewStyle().
		Foreground(lipgloss.Color(fg)).
		Background(lipgloss.Color(t.StatusBarBg)).
		Padding(0, 1)
	w := m.width
	if w < 20 {
		w = 20
	}
	msg := m.text
	if len(msg) > w-4 {
		msg = msg[:w-7] + "..."
	}
	return style.Width(w).Render(msg)
}

// FormatSubagentToast builds a completion/failure toast line.
func FormatSubagentToast(agent, shortID, kind, detail string) string {
	if agent == "" {
		agent = "subagent"
	}
	switch kind {
	case "completed":
		return fmt.Sprintf("✓ %s (%s) completed", agent, shortID)
	case "failed":
		if detail != "" {
			return fmt.Sprintf("⚠ %s (%s) failed: %s", agent, shortID, compactToast(detail, 60))
		}
		return fmt.Sprintf("⚠ %s (%s) failed", agent, shortID)
	case "cancelled":
		return fmt.Sprintf("✓ %s (%s) cancelled", agent, shortID)
	default:
		return fmt.Sprintf("• %s (%s) %s", agent, shortID, kind)
	}
}

func compactToast(s string, n int) string {
	s = strings.TrimSpace(strings.ReplaceAll(s, "\n", " "))
	if len(s) <= n {
		return s
	}
	return s[:n-1] + "…"
}
