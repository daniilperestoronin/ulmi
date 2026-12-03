package chat

import (
	"math"
	"path/filepath"
	"strings"

	"github.com/charmbracelet/x/ansi"
)

func hintColumns(line string) (start, end int, ok bool) {
	plain := ansi.Strip(line)
	idx := strings.LastIndex(plain, fileOpenHintText)
	if idx < 0 {
		return 0, 0, false
	}
	endPlain := idx + len(fileOpenHintText)
	return plainIndexToColumn(line, idx), plainIndexToColumn(line, endPlain), true
}

func plainIndexToColumn(styled string, plainIdx int) int {
	if plainIdx <= 0 {
		return 0
	}
	plain := ansi.Strip(styled)
	if plainIdx > len(plain) {
		plainIdx = len(plain)
	}
	want := plain[:plainIdx]
	for w := 0; w <= ansi.StringWidth(styled); w++ {
		if ansi.Strip(ansi.Truncate(styled, w, "")) == want {
			return w
		}
	}
	return ansi.StringWidth(styled)
}

func (m *ChatModel) absPath(filename string) string {
	filename = strings.TrimSpace(filename)
	if filename == "" {
		return ""
	}
	if filepath.IsAbs(filename) {
		return filepath.Clean(filename)
	}
	if m.cwd == "" {
		return filename
	}
	return filepath.Clean(filepath.Join(m.cwd, filename))
}

func (m *ChatModel) registerOpenTarget(target FileOpenTarget) {
	if target.Path == "" {
		return
	}
	m.openTargets = append(m.openTargets, target)
}

func advanceContentLines(line *int, s string) {
	*line += countContentLines(s)
}

func countContentLines(s string) int {
	if s == "" {
		return 0
	}
	n := strings.Count(s, "\n")
	if !strings.HasSuffix(s, "\n") {
		n++
	}
	return n
}

func (m ChatModel) displayLineForLogical(logicalLine int) int {
	width := m.width
	if width < 1 {
		width = 80
	}
	total := 0
	for i := 0; i < logicalLine && i < len(m.contentLines); i++ {
		w := ansi.StringWidth(m.contentLines[i])
		rows := int(math.Ceil(float64(w) / float64(width)))
		if rows < 1 {
			rows = 1
		}
		total += rows
	}
	return total
}

func (m ChatModel) contentLineAtDisplay(displayY int) int {
	if displayY < 0 {
		return -1
	}
	width := m.width
	if width < 1 {
		width = 80
	}
	total := 0
	for i, line := range m.contentLines {
		w := ansi.StringWidth(line)
		rows := int(math.Ceil(float64(w) / float64(width)))
		if rows < 1 {
			rows = 1
		}
		if displayY < total+rows {
			return i
		}
		total += rows
	}
	return -1
}

// HitOpenFile returns the file path when termX/termY point at an
// "open in editor" hint on a visible file card header.
func (m ChatModel) HitOpenFile(termX, termY int) (path string, line int, ok bool) {
	localY := termY - chatAreaTopY
	if localY < 0 || localY >= m.height {
		return "", 0, false
	}
	displayY := m.vp.YOffset() + localY
	contentLine := m.contentLineAtDisplay(displayY)
	if contentLine < 0 {
		return "", 0, false
	}

	for _, tgt := range m.openTargets {
		if tgt.HeaderLine != contentLine {
			continue
		}
		start, end := tgt.HintStart, tgt.HintEnd
		if tgt.HeaderLine >= 0 && tgt.HeaderLine < len(m.contentLines) {
			if s, e, ok := hintColumns(m.contentLines[tgt.HeaderLine]); ok {
				start, end = s, e
			}
		}
		if termX >= start && termX < end {
			return tgt.Path, tgt.Line, true
		}
	}
	return "", 0, false
}

// VisibleOpenTarget returns the topmost openable file card currently visible
// in the chat viewport (used by the ctrl+o hotkey).
func (m ChatModel) VisibleOpenTarget() (path string, line int, ok bool) {
	top := m.vp.YOffset()
	bottom := top + m.height
	bestLine := math.MaxInt
	var best *FileOpenTarget

	for i := range m.openTargets {
		tgt := &m.openTargets[i]
		dl := m.displayLineForLogical(tgt.HeaderLine)
		if dl < top || dl >= bottom {
			continue
		}
		if dl < bestLine {
			bestLine = dl
			best = tgt
		}
	}
	if best == nil {
		return "", 0, false
	}
	return best.Path, best.Line, true
}
