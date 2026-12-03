// Package ops is tasks, mcp, ps, permissions, and diff overlays.
package ops

import (
	"fmt"
	"path/filepath"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/daniilperestoronin/ulmi/internal/diff"
	"github.com/daniilperestoronin/ulmi/internal/theme"
)

// DiffClosedMsg is emitted when the diff overlay is dismissed.
type DiffClosedMsg struct{}

// DiffOpenFileMsg requests opening the selected file in an external editor.
type DiffOpenFileMsg struct {
	Path string
}

// DiffSourceChangedMsg requests reloading files for a new source index.
type DiffSourceChangedMsg struct {
	SourceIndex int
}

// DiffRefreshTickMsg triggers a background refresh of git diff data.
type DiffRefreshTickMsg struct{}

// DiffModel is a full-screen overlay for reviewing git and per-turn diffs.
type DiffModel struct {
	data      diff.ViewerData
	workspace string
	scrollY   int
	width     int
	height    int

	// Cached highlighted diff lines for the current file. Invalidated when the
	// active file, viewer data, or paint theme changes so scroll/key redraws
	// avoid re-running Chroma on every frame.
	bodyCacheLines []string
	cacheTheme     string
}

// NewDiffModel creates a diff overlay with the given viewer data.
func NewDiffModel(data diff.ViewerData, workspace string) DiffModel {
	return DiffModel{data: data, workspace: workspace}
}

// SetSize updates overlay dimensions.
func (m *DiffModel) SetSize(w, h int) {
	if m.width != w {
		m.invalidateBodyCache()
	}
	m.width = w
	m.height = h
}

// WithData replaces viewer data and resets navigation state.
func (m DiffModel) WithData(data diff.ViewerData) DiffModel {
	m.data = data
	if m.data.FileIndex >= len(m.data.Files) {
		m.data.FileIndex = 0
	}
	if m.data.SourceIndex >= len(m.data.Sources) {
		m.data.SourceIndex = 0
	}
	m.scrollY = 0
	m.invalidateBodyCache()
	return m
}

// SetDataPreserveNav replaces data while keeping scroll position when possible.
func (m DiffModel) SetDataPreserveNav(data diff.ViewerData) DiffModel {
	m.data = data
	if len(m.data.Sources) == 0 {
		m.data.SourceIndex = 0
		m.data.FileIndex = 0
		m.scrollY = 0
		m.invalidateBodyCache()
		return m
	}
	if m.data.SourceIndex >= len(m.data.Sources) {
		m.data.SourceIndex = 0
	}
	if m.data.FileIndex >= len(m.data.Files) {
		m.data.FileIndex = 0
		m.scrollY = 0
	}
	m.invalidateBodyCache()
	m.clampScroll()
	return m
}

// Data returns the current viewer data.
func (m DiffModel) Data() diff.ViewerData { return m.data }

// Init satisfies tea.Model.
func (m DiffModel) Init() tea.Cmd { return nil }
func (m *DiffModel) diffBodyLines(th theme.Theme) []string {
	if m.bodyCacheLines != nil && m.cacheTheme == th.Name {
		return m.bodyCacheLines
	}

	fc := m.currentFile()
	if fc == nil {
		m.bodyCacheLines = []string{m.emptyMessage()}
		m.cacheTheme = th.Name
		return m.bodyCacheLines
	}
	if fc.IsBinary {
		m.bodyCacheLines = []string{fc.Diff}
		m.cacheTheme = th.Name
		return m.bodyCacheLines
	}
	panelW := max(1, m.width-m.fileListWidth()-4)
	rendered := renderDiffLinesWithGutter(th, fc.Path, fc.Diff, 0, panelW)
	lines := strings.Split(strings.TrimRight(rendered, "\n"), "\n")
	if len(lines) == 1 && lines[0] == "" {
		m.bodyCacheLines = nil
		m.cacheTheme = th.Name
		return m.bodyCacheLines
	}
	m.bodyCacheLines = lines
	m.cacheTheme = th.Name
	return m.bodyCacheLines
}

func (m DiffModel) paintTheme() theme.Theme {
	return theme.LoadOrDefault(m.cacheTheme)
}

func (m *DiffModel) emptyMessage() string {
	if len(m.data.Sources) == 0 {
		if !m.data.HasGitRepo {
			return "No git repository found and no session file changes to show."
		}
		return "No changes to show."
	}
	if m.data.SourceIndex < 0 || m.data.SourceIndex >= len(m.data.Sources) {
		return "No changes to show."
	}
	src := m.data.Sources[m.data.SourceIndex]
	if src.Kind == diff.SourceGit {
		return "Working tree clean — no uncommitted changes."
	}
	return fmt.Sprintf("No file changes in %s.", src.Label)
}
func (m *DiffModel) scrollPositionLabel() string {
	lines := m.diffBodyLines(m.paintTheme())
	if len(lines) == 0 {
		return ""
	}
	viewport := m.diffViewportHeight()
	end := m.scrollY + viewport
	if end > len(lines) {
		end = len(lines)
	}
	if len(lines) <= viewport {
		return fmt.Sprintf("%d lines", len(lines))
	}
	return fmt.Sprintf("lines %d-%d/%d", m.scrollY+1, end, len(lines))
}

// View renders the diff overlay.
func (m *DiffModel) View(th theme.Theme) string {
	t := th
	title := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(t.Normal)).Render("Diff Viewer")
	hint := lipgloss.NewStyle().Foreground(lipgloss.Color(t.Muted)).Render("Esc close")

	var sb strings.Builder
	sb.WriteString(title)
	sb.WriteString(strings.Repeat(" ", max(1, m.width-lipgloss.Width(title)-lipgloss.Width(hint))))
	sb.WriteString(hint)
	sb.WriteString("\n")
	sb.WriteString(m.renderSourceBar(th))
	sb.WriteString("\n")

	listW := m.fileListWidth()
	contentH := m.contentHeight()
	body := lipgloss.JoinHorizontal(lipgloss.Top,
		lipgloss.NewStyle().Height(contentH).MaxHeight(contentH).Render(m.renderFileList(th, listW, contentH)),
		lipgloss.NewStyle().Height(contentH).MaxHeight(contentH).Render(m.renderDiffBody(th, listW)),
	)
	sb.WriteString(body)
	sb.WriteString("\n")

	hints := "←/→ source  ↑/↓ file  j/k scroll  PgUp/PgDn  o open  r refresh"
	if pos := m.scrollPositionLabel(); pos != "" {
		hints = pos + "  ·  " + hints
	}
	sb.WriteString(lipgloss.NewStyle().Foreground(lipgloss.Color(t.Muted)).Render(hints))

	border := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color(t.Success)).
		Padding(0, 1)
	return border.Width(m.width - 2).Height(m.height - 2).Render(sb.String())
}
func (m DiffModel) fileListWidth() int {
	w := m.width / 4
	if w < 24 {
		w = 24
	}
	if w > 40 {
		w = 40
	}
	return w
}
func (m DiffModel) renderSourceBar(th theme.Theme) string {
	t := th
	if len(m.data.Sources) == 0 {
		return lipgloss.NewStyle().Foreground(lipgloss.Color(t.Muted)).Render("  (no sources)")
	}

	var parts []string
	for i, src := range m.data.Sources {
		label := src.Label
		if len(label) > 32 {
			label = label[:31] + "…"
		}
		style := lipgloss.NewStyle().Foreground(lipgloss.Color(t.Muted))
		if i == m.data.SourceIndex {
			style = lipgloss.NewStyle().Foreground(lipgloss.Color(t.Primary)).Bold(true)
		}
		parts = append(parts, style.Render(label))
	}
	return "  " + strings.Join(parts, "  │  ")
}
func (m DiffModel) renderFileList(th theme.Theme, listW, maxH int) string {
	t := th
	nameStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(t.Normal))
	selStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(t.Primary)).Bold(true)
	muted := lipgloss.NewStyle().Foreground(lipgloss.Color(t.Muted))

	var sb strings.Builder
	header := muted.Render(fmt.Sprintf("Files (%d)", len(m.data.Files)))
	sb.WriteString(lipgloss.NewStyle().Width(listW).Render(header))
	sb.WriteString("\n")

	if len(m.data.Files) == 0 {
		sb.WriteString(lipgloss.NewStyle().Width(listW).Render(muted.Render("  (none)")))
		return sb.String()
	}

	maxLines := maxH - 1
	if maxLines < 1 {
		maxLines = 1
	}
	shown := 0
	for i, fc := range m.data.Files {
		if shown >= maxLines {
			remaining := len(m.data.Files) - i
			sb.WriteString(muted.Render(fmt.Sprintf("  … %d more", remaining)))
			sb.WriteString("\n")
			break
		}
		marker := "  "
		style := nameStyle
		if i == m.data.FileIndex {
			marker = "> "
			style = selStyle
		}
		name := filepath.Base(fc.Path)
		if name == "." || name == "" {
			name = fc.Path
		}
		badge := FormatChangeBadge(th, fc.Additions, fc.Deletions)
		line := fmt.Sprintf("%s%s", marker, name)
		avail := listW - lipgloss.Width(line) - lipgloss.Width(badge) - 1
		if avail < 0 {
			avail = 0
		}
		if lipgloss.Width(name) > avail && avail > 1 {
			name = name[:max(1, avail-1)] + "…"
			line = fmt.Sprintf("%s%s", marker, name)
		}
		padded := line + strings.Repeat(" ", max(0, listW-lipgloss.Width(line)-lipgloss.Width(badge)))
		sb.WriteString(style.Render(padded) + badge)
		sb.WriteString("\n")
		shown++
	}
	return sb.String()
}
func (m *DiffModel) renderDiffBody(th theme.Theme, listW int) string {
	t := th
	fc := m.currentFile()
	header := lipgloss.NewStyle().Foreground(lipgloss.Color(t.Muted)).Render("(no file selected)")
	if fc != nil {
		badge := FormatChangeBadge(th, fc.Additions, fc.Deletions)
		header = lipgloss.NewStyle().Foreground(lipgloss.Color(t.Normal)).Bold(true).Render(fc.Path) + " " + badge
	}

	lines := m.diffBodyLines(th)
	viewport := m.diffViewportHeight()
	start := m.scrollY
	end := start + viewport
	if end > len(lines) {
		end = len(lines)
	}
	if start > len(lines) {
		start = len(lines)
	}

	var body strings.Builder
	sepW := max(1, m.width-listW-4)
	body.WriteString(strings.Repeat("─", sepW))
	body.WriteString("\n")
	body.WriteString(header)
	body.WriteString("\n")
	panelW := max(1, m.width-listW-4)
	for i := start; i < end; i++ {
		line := lines[i]
		if lipgloss.Width(line) > panelW {
			line = ansi.Truncate(line, panelW, "…")
		}
		body.WriteString(line)
		body.WriteString("\n")
	}

	// Pad remaining viewport rows so layout height stays stable.
	for i := end - start; i < viewport; i++ {
		body.WriteString("\n")
	}

	return body.String()
}
