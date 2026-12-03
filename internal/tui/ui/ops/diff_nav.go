package ops

import (
	tea "charm.land/bubbletea/v2"

	"github.com/daniilperestoronin/ulmi/internal/diff"
)

// Update handles keyboard navigation.
func (m DiffModel) Update(msg tea.Msg) (DiffModel, tea.Cmd) { //nolint:cyclop // key and source-switch handling
	kp, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return m, nil
	}

	switch kp.String() {
	case "esc", "q", "ctrl+c":
		return m, func() tea.Msg { return DiffClosedMsg{} }
	case "left", "h":
		return m.emitSourceChange(m.wrapSource(-1))
	case "right", "l":
		return m.emitSourceChange(m.wrapSource(1))
	case "up":
		m.prevFile()
	case "down":
		m.nextFile()
	case "k":
		m.scrollY--
		m.clampScroll()
	case "j":
		m.scrollY++
		m.clampScroll()
	case "pgup":
		m.scrollY -= m.pageSize()
		m.clampScroll()
	case "pgdown":
		m.scrollY += m.pageSize()
		m.clampScroll()
	case " ":
		m.scrollY += m.pageSize() / 2
		m.clampScroll()
	case "home":
		m.scrollY = 0
	case "end":
		m.scrollY = m.maxScroll()
	case "r":
		return m, func() tea.Msg { return DiffRefreshTickMsg{} }
	case "o":
		if fc := m.currentFile(); fc != nil {
			return m, func() tea.Msg { return DiffOpenFileMsg{Path: fc.Path} }
		}
	case "g":
		return m.emitSourceChange(m.gitSourceIndex())
	case "t":
		return m.emitSourceChange(m.latestTurnIndex())
	default:
		if n := kp.String(); len(n) == 1 && n[0] >= '1' && n[0] <= '9' {
			if idx := m.turnSourceIndex(int(n[0] - '0')); idx >= 0 {
				return m.emitSourceChange(idx)
			}
		}
	}
	return m, nil
}

func (m DiffModel) wrapSource(delta int) int {
	if len(m.data.Sources) == 0 {
		return 0
	}
	idx := m.data.SourceIndex + delta
	if idx < 0 {
		idx = len(m.data.Sources) - 1
	}
	return idx % len(m.data.Sources)
}

func (m DiffModel) emitSourceChange(idx int) (DiffModel, tea.Cmd) {
	if idx == m.data.SourceIndex || len(m.data.Sources) == 0 {
		return m, nil
	}
	return m, func() tea.Msg { return DiffSourceChangedMsg{SourceIndex: idx} }
}

func (m DiffModel) turnSourceIndex(n int) int {
	for i, s := range m.data.Sources {
		if s.Kind == diff.SourceTurn && s.Turn == n {
			return i
		}
	}
	return -1
}

func (m *DiffModel) prevFile() {
	if len(m.data.Files) == 0 {
		return
	}
	m.data.FileIndex--
	if m.data.FileIndex < 0 {
		m.data.FileIndex = len(m.data.Files) - 1
	}
	m.scrollY = 0
	m.invalidateBodyCache()
}

func (m *DiffModel) nextFile() {
	if len(m.data.Files) == 0 {
		return
	}
	m.data.FileIndex = (m.data.FileIndex + 1) % len(m.data.Files)
	m.scrollY = 0
	m.invalidateBodyCache()
}

func (m *DiffModel) invalidateBodyCache() {
	m.bodyCacheLines = nil
}

func (m *DiffModel) gitSourceIndex() int {
	for i, s := range m.data.Sources {
		if s.Kind == diff.SourceGit {
			return i
		}
	}
	return 0
}

func (m *DiffModel) latestTurnIndex() int {
	last := 0
	for i, s := range m.data.Sources {
		if s.Kind == diff.SourceTurn {
			last = i
		}
	}
	return last
}

func (m *DiffModel) currentFile() *diff.FileChange {
	if m.data.FileIndex < 0 || m.data.FileIndex >= len(m.data.Files) {
		return nil
	}
	return &m.data.Files[m.data.FileIndex]
}

func (m *DiffModel) pageSize() int {
	h := m.diffViewportHeight()
	if h < 4 {
		return 4
	}
	return h - 1
}

// contentHeight is the shared height for the file list and diff panes.
func (m *DiffModel) contentHeight() int {
	// border(2) + title(1) + source(1) + hints(1) + inner padding(2)
	h := m.height - 7
	if h < 6 {
		return 6
	}
	return h
}

// diffViewportHeight is the number of diff lines visible at once.
func (m *DiffModel) diffViewportHeight() int {
	h := m.contentHeight() - 2 // separator + file header
	if h < 3 {
		return 3
	}
	return h
}

func (m *DiffModel) maxScroll() int {
	lines := m.diffBodyLines(m.paintTheme())
	limit := len(lines) - m.diffViewportHeight()
	if limit < 0 {
		return 0
	}
	return limit
}

func (m *DiffModel) clampScroll() {
	if m.scrollY < 0 {
		m.scrollY = 0
	}
	if m.scrollY > m.maxScroll() {
		m.scrollY = m.maxScroll()
	}
}
