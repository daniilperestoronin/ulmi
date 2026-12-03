package diff

import (
	"fmt"
	"strings"
)

const (
	defaultContextLines = 3
	maxViewerLines      = 500
)

// BuildUnified produces a unified diff with @@ hunk headers and context lines.
// Returns the diff text plus addition and deletion counts.
func BuildUnified(path, before, after string) (string, int, int) {
	if before == after {
		return "", 0, 0
	}
	if isBinaryContent(before) || isBinaryContent(after) {
		return "", 0, 0
	}

	bLines := splitLines(before)
	aLines := splitLines(after)
	ops := diffLines(bLines, aLines)

	adds, dels := 0, 0
	for _, op := range ops {
		switch op.kind {
		case opInsert:
			adds++
		case opDelete:
			dels++
		}
	}

	var sb strings.Builder
	fmt.Fprintf(&sb, "--- %s\n+++ %s\n", path, path)
	writeHunks(&sb, ops, defaultContextLines)

	return sb.String(), adds, dels
}

// TruncateDiff limits diff output to maxLines for terminal display.
func TruncateDiff(diff string, maxLines int) (truncated string, hidden int) {
	if maxLines <= 0 {
		maxLines = maxViewerLines
	}
	lines := strings.Split(diff, "\n")
	if len(lines) <= maxLines {
		return diff, 0
	}
	hidden = len(lines) - maxLines
	out := strings.Join(lines[:maxLines], "\n")
	return out + fmt.Sprintf("\n... %d more lines (press o to view full file)", hidden), hidden
}

func isBinaryContent(s string) bool {
	return strings.IndexByte(s, 0) >= 0
}

func splitLines(s string) []string {
	if s == "" {
		return nil
	}
	lines := strings.Split(s, "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

type opKind int

const (
	opEqual opKind = iota
	opDelete
	opInsert
)

type lineOp struct {
	kind opKind
	line string
}

func diffLines(before, after []string) []lineOp {
	indices := computeLCS(before, after)
	var out []lineOp
	i, j := 0, 0
	for _, idx := range indices {
		for i < idx.I {
			out = append(out, lineOp{kind: opDelete, line: before[i]})
			i++
		}
		for j < idx.J {
			out = append(out, lineOp{kind: opInsert, line: after[j]})
			j++
		}
		out = append(out, lineOp{kind: opEqual, line: before[i]})
		i++
		j++
	}
	for i < len(before) {
		out = append(out, lineOp{kind: opDelete, line: before[i]})
		i++
	}
	for j < len(after) {
		out = append(out, lineOp{kind: opInsert, line: after[j]})
		j++
	}
	return out
}

type lcsIndex struct{ I, J int }

func computeLCS(a, b []string) []lcsIndex {
	n, m := len(a), len(b)
	if n == 0 || m == 0 {
		return nil
	}

	dp := make([][]int, n+1)
	for i := range dp {
		dp[i] = make([]int, m+1)
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			switch {
			case a[i] == b[j]:
				dp[i][j] = dp[i+1][j+1] + 1
			case dp[i+1][j] >= dp[i][j+1]:
				dp[i][j] = dp[i+1][j]
			default:
				dp[i][j] = dp[i][j+1]
			}
		}
	}

	var indices []lcsIndex
	i, j := 0, 0
	for i < n && j < m {
		switch {
		case a[i] == b[j]:
			indices = append(indices, lcsIndex{I: i, J: j})
			i++
			j++
		case dp[i+1][j] >= dp[i][j+1]:
			i++
		default:
			j++
		}
	}
	return indices
}

type hunkRange struct {
	oldStart, oldLen int
	newStart, newLen int
	lines            []lineOp
}

func writeHunks(sb *strings.Builder, ops []lineOp, ctx int) {
	hunks := buildHunks(ops, ctx)
	for _, h := range hunks {
		fmt.Fprintf(sb, "@@ -%d,%d +%d,%d @@\n", h.oldStart, h.oldLen, h.newStart, h.newLen)
		for _, line := range h.lines {
			switch line.kind {
			case opDelete:
				fmt.Fprintf(sb, "-%s\n", line.line)
			case opInsert:
				fmt.Fprintf(sb, "+%s\n", line.line)
			case opEqual:
				fmt.Fprintf(sb, " %s\n", line.line)
			}
		}
	}
}

func buildHunks(ops []lineOp, ctx int) []hunkRange {
	changeStart, changeEnd := -1, -1
	for i, op := range ops {
		if op.kind == opEqual {
			continue
		}
		if changeStart < 0 {
			changeStart = i
		}
		changeEnd = i + 1
	}
	if changeStart < 0 {
		return nil
	}

	hStart := changeStart - ctx
	if hStart < 0 {
		hStart = 0
	}
	hEnd := changeEnd + ctx
	if hEnd > len(ops) {
		hEnd = len(ops)
	}

	oldLine, newLine := 1, 1
	for i := 0; i < hStart; i++ {
		switch ops[i].kind {
		case opDelete:
			oldLine++
		case opInsert:
			newLine++
		case opEqual:
			oldLine++
			newLine++
		}
	}

	hunkOldStart, hunkNewStart := oldLine, newLine
	oldCount, newCount := 0, 0
	var lines []lineOp
	for i := hStart; i < hEnd; i++ {
		lines = append(lines, ops[i])
		switch ops[i].kind {
		case opDelete:
			oldCount++
		case opInsert:
			newCount++
		case opEqual:
			oldCount++
			newCount++
		}
	}

	return []hunkRange{{
		oldStart: atLeast1(hunkOldStart),
		oldLen:   atLeast1(oldCount),
		newStart: atLeast1(hunkNewStart),
		newLen:   atLeast1(newCount),
		lines:    lines,
	}}
}

func atLeast1(n int) int {
	if n < 1 {
		return 1
	}
	return n
}
