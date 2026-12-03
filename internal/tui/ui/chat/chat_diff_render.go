package chat

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/daniilperestoronin/ulmi/internal/theme"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/lucasb-eyer/go-colorful"

	"github.com/daniilperestoronin/ulmi/internal/tui/syntax"
)

// lipglossTabCells matches lipgloss's default tab width. Diff rows expand
// tabs before padding so card wrap does not overflow and drop the tint.
const lipglossTabCells = 4

type diffDisplayLine struct {
	kind   string // add, remove, header, context
	plain  string
	text   string
	lineNo int
}

// RenderDiffLines renders a unified diff with syntax highlighting.
// Line numbers are right-aligned to the widest number in this diff so 9→10
// or 99→100 does not shift the code column. Added and removed rows get a
// single full-row background, matching typical diff viewers.
func RenderDiffLines(th theme.Theme, filename, diff string) string {
	return renderDiffLinesWithGutter(th, filename, diff, 0, 0)
}
func renderDiffLines(th theme.Theme, filename, diff string) string {
	return renderDiffLinesWithGutter(th, filename, diff, 0, 0)
}

// renderDiffLinesWithGutter renders a diff using a fixed gutter width.
// A gutterWidth of 0 means "compute from this fragment". Pass the width of
// the full diff when rendering a truncated preview so expand/collapse does
// not reflow the change text. rowWidth, when > 0, pads change rows so the
// tint spans the card or panel.
func renderDiffLinesWithGutter(th theme.Theme, filename, diff string, gutterWidth, rowWidth int) string {
	display := parseDiffDisplay(diff)
	if gutterWidth <= 0 {
		gutterWidth = gutterWidthFromLines(display)
	}
	highlightDiffDisplay(th, filename, display)
	return formatDiffDisplay(th, display, gutterWidth, rowWidth)
}
func diffGutterWidth(diff string) int {
	return gutterWidthFromLines(parseDiffDisplay(diff))
}
func gutterWidthFromLines(display []diffDisplayLine) int {
	maxN := 0
	for _, row := range display {
		if row.lineNo > maxN {
			maxN = row.lineNo
		}
	}
	if maxN == 0 {
		return 0
	}
	return len(strconv.Itoa(maxN))
}
func parseDiffDisplay(diff string) []diffDisplayLine {
	lines := strings.Split(diff, "\n")
	display := make([]diffDisplayLine, 0, len(lines))
	oldLine, newLine := 0, 0
	for _, line := range lines {
		switch {
		case strings.HasPrefix(line, "--- ") || strings.HasPrefix(line, "+++ "):
			continue
		case strings.HasPrefix(line, "@@"):
			display = append(display, diffDisplayLine{kind: "header", plain: line})
			if oldStart, _, newStart, _, ok := parseDiffHunkHeader(line); ok {
				oldLine, newLine = oldStart, newStart
			}
		case strings.HasPrefix(line, "-"):
			display = append(display, newDiffChangeLine("remove", line, oldLine))
			oldLine = bumpDiffLine(oldLine)
		case strings.HasPrefix(line, "+"):
			display = append(display, newDiffChangeLine("add", line, newLine))
			newLine = bumpDiffLine(newLine)
		case strings.TrimSpace(line) == "":
			continue
		default:
			display = append(display, diffDisplayLine{
				kind:   "context",
				plain:  strings.TrimPrefix(line, " "),
				lineNo: newLine,
			})
			oldLine = bumpDiffLine(oldLine)
			newLine = bumpDiffLine(newLine)
		}
	}
	return display
}
func newDiffChangeLine(kind, line string, lineNo int) diffDisplayLine {
	plain := line
	if line != "" {
		plain = strings.TrimPrefix(line[1:], " ")
	}
	return diffDisplayLine{kind: kind, plain: plain, lineNo: lineNo}
}
func bumpDiffLine(n int) int {
	if n > 0 {
		return n + 1
	}
	return n
}
func parseDiffHunkHeader(line string) (oldStart, oldLen, newStart, newLen int, ok bool) {
	if !strings.HasPrefix(line, "@@") {
		return 0, 0, 0, 0, false
	}
	rest := strings.TrimSpace(strings.TrimPrefix(line, "@@"))
	if end := strings.Index(rest, " @@"); end >= 0 {
		rest = rest[:end]
	}
	fields := strings.Fields(rest)
	if len(fields) < 2 {
		return 0, 0, 0, 0, false
	}
	oldStart, oldLen, okOld := parseHunkRange(fields[0], "-")
	newStart, newLen, okNew := parseHunkRange(fields[1], "+")
	return oldStart, oldLen, newStart, newLen, okOld && okNew
}
func parseHunkRange(field, sign string) (start, length int, ok bool) {
	if !strings.HasPrefix(field, sign) {
		return 0, 0, false
	}
	startStr, lenStr, found := strings.Cut(field[len(sign):], ",")
	start, err := strconv.Atoi(startStr)
	if err != nil {
		return 0, 0, false
	}
	if !found {
		return start, 1, true
	}
	length, err = strconv.Atoi(lenStr)
	if err != nil {
		return 0, 0, false
	}
	return start, length, true
}
func highlightDiffDisplay(th theme.Theme, filename string, display []diffDisplayLine) {
	apply := func(kind string, skipEmpty bool) {
		var plains []string
		var slots []int
		for i, row := range display {
			if row.kind != kind {
				continue
			}
			if skipEmpty && row.plain == "" {
				continue
			}
			plains = append(plains, row.plain)
			slots = append(slots, i)
		}
		if len(plains) == 0 {
			return
		}
		highlighted := syntax.HighlightLines(filename, plains, th)
		for i, slot := range slots {
			display[slot].text = highlighted[i]
		}
	}
	apply("remove", false)
	apply("add", false)
	apply("context", true)
}
func formatDiffDisplay(th theme.Theme, display []diffDisplayLine, gutterWidth, rowWidth int) string {
	var sb strings.Builder
	for _, row := range display {
		sb.WriteString(ansi.ResetStyle)
		sb.WriteString(formatDiffRow(th, row, gutterWidth, rowWidth))
		sb.WriteString("\n")
	}
	return sb.String()
}
func formatDiffRow(th theme.Theme, row diffDisplayLine, gutterWidth, rowWidth int) string {
	switch row.kind {
	case "remove":
		return paintDiffRow(composeDiffChange(th, row, gutterWidth, "- ", chatDiffRemovePrefixStyle(th)), diffRemoveBackground(th), rowWidth)
	case "add":
		return paintDiffRow(composeDiffChange(th, row, gutterWidth, "+ ", chatDiffAddPrefixStyle(th)), diffAddBackground(th), rowWidth)
	case "header":
		return chatDiffHeaderStyle(th).Render(row.plain)
	default:
		return renderDiffGutter(th, row.lineNo, gutterWidth) + renderDiffContextLine(th, row)
	}
}
func composeDiffChange(th theme.Theme, row diffDisplayLine, gutterWidth int, marker string, markerStyle lipgloss.Style) string {
	return renderDiffGutter(th, row.lineNo, gutterWidth) +
		stripTrailingReset(markerStyle.Render(marker)) +
		ansi.ResetStyle +
		diffCodeText(th, row)
}
func diffCodeText(th theme.Theme, row diffDisplayLine) string {
	switch {
	case strings.Contains(row.text, "\x1b["):
		return stripTrailingReset(row.text)
	case row.plain != "":
		return stripTrailingReset(cardContextLineStyle(th).Render(row.plain))
	default:
		return ""
	}
}
func paintDiffRow(content, bgHex string, rowWidth int) string {
	if bgHex == "" {
		return content
	}
	// Lipgloss cards expand tabs to 4 spaces at render time. Width() treats
	// '\t' as zero-width, so padding first and expanding later overflows the
	// card wrap and drops the tinted trailing spaces.
	content = expandDiffTabs(content)
	return applyDiffBackground(padDiffRow(content, rowWidth), diffBgANSI(bgHex))
}
func expandDiffTabs(s string) string {
	if !strings.Contains(s, "\t") {
		return s
	}
	return strings.ReplaceAll(s, "\t", strings.Repeat(" ", lipglossTabCells))
}
func padDiffRow(s string, width int) string {
	if width <= 0 {
		return s
	}
	extra := width - lipgloss.Width(s)
	if extra <= 0 {
		return s
	}
	return s + strings.Repeat(" ", extra)
}
func renderDiffGutter(th theme.Theme, lineNo, width int) string {
	if width <= 0 {
		return ""
	}
	label := strings.Repeat(" ", width)
	if lineNo > 0 {
		label = fmt.Sprintf("%*d", width, lineNo)
	}
	return chatDiffGutterStyle(th).Render(label) + " "
}
func renderDiffContextLine(th theme.Theme, row diffDisplayLine) string {
	if strings.Contains(row.text, "\x1b[") {
		return " " + row.text
	}
	if row.plain == "" {
		return ""
	}
	return cardContextLineStyle(th).Render(" " + row.plain)
}
func diffBgANSI(hex string) string {
	c, err := colorful.Hex(hex)
	if err != nil {
		return ""
	}
	r, g, b := c.RGB255()
	return ansi.NewStyle().BackgroundColor(ansi.RGBColor{R: r, G: g, B: b}).String()
}
func applyDiffBackground(s, bgANSI string) string {
	if s == "" || bgANSI == "" {
		return s
	}
	reset := ansi.ResetStyle + bgANSI
	s = strings.ReplaceAll(s, "\x1b[0m", reset)
	s = strings.ReplaceAll(s, "\x1b[m", reset)
	return bgANSI + s + ansi.ResetStyle
}
func stripTrailingReset(s string) string {
	for {
		trimmed := strings.TrimSuffix(s, "\x1b[0m")
		if trimmed == s {
			trimmed = strings.TrimSuffix(s, "\x1b[m")
		}
		if trimmed == s {
			return s
		}
		s = trimmed
	}
}
func diffTintBackground(th theme.Theme, accent string, amount float64) string {
	t := th
	base, err1 := colorful.Hex(t.Background)
	tint, err2 := colorful.Hex(accent)
	if err1 != nil || err2 != nil {
		return t.Background
	}
	return base.BlendLinearRgb(tint, amount).Clamped().Hex()
}
func diffAddBackground(th theme.Theme) string {
	return diffTintBackground(th, th.Success, 0.18)
}
func diffRemoveBackground(th theme.Theme) string {
	return diffTintBackground(th, th.Error, 0.18)
}

// FormatChangeBadge returns a styled "+N -M" badge string.
func FormatChangeBadge(th theme.Theme, added, removed int) string {
	var parts []string
	if added > 0 {
		parts = append(parts, cardBadgeAddStyle(th).Render(fmt.Sprintf("+%d", added)))
	}
	if removed > 0 {
		parts = append(parts, cardBadgeRemoveStyle(th).Render(fmt.Sprintf("-%d", removed)))
	}
	return strings.Join(parts, " ")
}
