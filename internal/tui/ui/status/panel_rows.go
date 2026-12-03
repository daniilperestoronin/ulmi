package status

import (
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/daniilperestoronin/ulmi/internal/theme"
)

type detailRows struct {
	sb strings.Builder
	th theme.Theme
	ls lipgloss.Style
	vs lipgloss.Style
	hs lipgloss.Style
}

func newDetailRows(th theme.Theme) *detailRows {
	return &detailRows{
		th: th,
		ls: detailsLabelStyle(th),
		vs: detailsValueStyle(th),
		hs: detailsHighlightStyle(th),
	}
}

func (r *detailRows) line(s string) {
	r.sb.WriteString(s)
	r.sb.WriteByte('\n')
}

func (r *detailRows) row(label, value string, hi bool) string {
	lbl := r.ls.Render(fmt.Sprintf("  %-20s", label+":"))
	if hi {
		return lbl + r.hs.Render(value)
	}
	return lbl + r.vs.Render(value)
}

func (r *detailRows) render(width int) string {
	w := width - 8
	if w < 48 {
		w = 48
	}
	return detailsBoxStyle(r.th).Width(w).Render(r.sb.String())
}
