package patch

import (
	"fmt"
	"strings"
)

// DefaultFuzzFactor is the maximum line offset used when searching for a hunk
// position when no explicit fuzz factor is given.
const DefaultFuzzFactor = 2

// ApplyResult reports what happened after applying a FilePatch to a file.
type ApplyResult struct {
	// Path is the file that was modified.
	Path string
	// HunksApplied is the number of successfully applied hunks.
	HunksApplied int
	// FuzzUsed is the maximum fuzz offset used across all hunks (0 = exact).
	FuzzUsed int
}

// ApplyFilePatch applies fp to the file at path, reading and writing it
// in-place.  fuzzFactor controls the maximum line-offset search window
// (see ApplyHunks).
//
// Creation (OldName == "/dev/null") and deletion (NewName == "/dev/null")
// are handled automatically: the file is created from scratch or removed.
func ApplyFilePatch(fp FilePatch, path string, fuzzFactor int) (ApplyResult, error) {
	res := ApplyResult{Path: path}

	if fp.IsDeletion() {
		if err := removeFile(path); err != nil {
			return res, err
		}
		return res, nil
	}

	// Read the original content (empty string for new files).
	src := ""
	if !fp.IsCreation() {
		raw, err := readFile(path)
		if err != nil {
			return res, fmt.Errorf("patch: read %q: %w", path, err)
		}
		src = string(raw)
	}

	srcLines := splitIntoLines(src)
	result, fuzz, err := ApplyHunks(srcLines, fp.Hunks, fuzzFactor)
	if err != nil {
		return res, err
	}

	patched := joinLines(result, hasTrailingNewline(src))
	if err := writeFile(path, patched); err != nil {
		return res, fmt.Errorf("patch: write %q: %w", path, err)
	}

	res.HunksApplied = len(fp.Hunks)
	res.FuzzUsed = fuzz
	return res, nil
}

// ApplyHunks applies a sequence of hunks to srcLines and returns the patched
// line slice.  It returns the maximum fuzz offset used across all hunks.
//
// fuzzFactor is the maximum number of lines to search around the expected
// position when an exact positional match fails.  Set to 0 to require exact
// positions (useful for testing).
//
// The function returns an error when a hunk cannot be matched even after
// exhausting the fuzz window.
func ApplyHunks(srcLines []string, hunks []Hunk, fuzzFactor int) ([]string, int, error) {
	out := make([]string, 0, len(srcLines)+16)
	// srcIdx tracks how far into srcLines we have already emitted.
	srcIdx := 0
	// offset accumulates the net line-count delta from applied hunks so far,
	// which must be added to the expected position of subsequent hunks.
	offset := 0
	maxFuzz := 0

	for hi, hunk := range hunks {
		// The expected start index in srcLines (0-based).
		expectedIdx := hunk.OldStart - 1 + offset
		if expectedIdx < 0 {
			expectedIdx = 0
		}

		// Build the "search pattern": the context + removed lines we must find.
		pattern := hunkPattern(hunk)

		// Find the actual match position.
		matchIdx, fuzz, found := findMatch(srcLines, pattern, expectedIdx, fuzzFactor)
		if !found {
			return nil, 0, fmt.Errorf("patch: hunk %d: cannot find context near line %d", hi+1, hunk.OldStart)
		}
		if fuzz > maxFuzz {
			maxFuzz = fuzz
		}
		if matchIdx < srcIdx || matchIdx > len(srcLines) {
			return nil, 0, fmt.Errorf("patch: hunk %d: overlapping or out-of-range match near line %d", hi+1, hunk.OldStart)
		}

		// Emit unchanged lines between the previous hunk end and this match.
		out = append(out, srcLines[srcIdx:matchIdx]...)

		// Apply the hunk: emit context and add lines, skip remove lines.
		for _, hl := range hunk.Lines {
			switch hl.Kind {
			case LineContext:
				out = append(out, hl.Text)
			case LineAdd:
				out = append(out, hl.Text)
			case LineRemove:
				// skip
			case LineNoNewline:
				// skip (handled via hasTrailingNewline)
			}
		}

		// Advance srcIdx past the matched lines.
		srcIdx = matchIdx + len(pattern)
		if srcIdx > len(srcLines) {
			srcIdx = len(srcLines)
		}

		// Update the running offset.
		delta := countLines(hunk.Lines, LineAdd) - countLines(hunk.Lines, LineRemove)
		offset += delta
	}

	// Emit any remaining source lines after the last hunk.
	out = append(out, srcLines[srcIdx:]...)
	return out, maxFuzz, nil
}

// ── Match finding ─────────────────────────────────────────────────────────────

// hunkPattern extracts the lines that must be present in the original file:
// context lines and removed lines, in order.
func hunkPattern(h Hunk) []string {
	var pat []string
	for _, hl := range h.Lines {
		if hl.Kind == LineContext || hl.Kind == LineRemove {
			pat = append(pat, hl.Text)
		}
	}
	return pat
}

// findMatch searches for pattern in src starting at expectedIdx.
// It expands the search window by ±1, ±2 … ±fuzzFactor lines until a match is
// found.  Returns (matchIndex, fuzzUsed, true) or (0, 0, false).
func findMatch(src, pattern []string, expectedIdx, fuzzFactor int) (int, int, bool) {
	if len(pattern) == 0 {
		// Empty pattern: matches at the expected position (insertion-only hunk).
		pos := expectedIdx
		if pos > len(src) {
			pos = len(src)
		}
		return pos, 0, true
	}

	// Search in expanding rings around expectedIdx.
	for fuzz := 0; fuzz <= fuzzFactor; fuzz++ {
		for _, delta := range searchOrder(fuzz) {
			pos := expectedIdx + delta
			if pos < 0 || pos+len(pattern) > len(src) {
				continue
			}
			if matchAt(src, pattern, pos) {
				return pos, fuzz, true
			}
		}
	}
	return 0, 0, false
}

// searchOrder returns the deltas to try for a given fuzz level.
// fuzz=0 → [0]; fuzz=1 → [1, -1]; fuzz=2 → [2, -2]; etc.
func searchOrder(fuzz int) []int {
	if fuzz == 0 {
		return []int{0}
	}
	return []int{fuzz, -fuzz}
}

// matchAt checks whether src[pos:pos+len(pattern)] equals pattern.
func matchAt(src, pattern []string, pos int) bool {
	for i, p := range pattern {
		if src[pos+i] != p {
			return false
		}
	}
	return true
}

// ── Line helpers ──────────────────────────────────────────────────────────────

// splitIntoLines splits text on \n, stripping \r, without dropping a trailing
// empty element (so we correctly reconstruct the file later).
func splitIntoLines(s string) []string {
	if s == "" {
		return nil
	}
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, "\r")
	}
	// Drop the final empty element that results from a trailing newline.
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

// joinLines reassembles lines into a string, restoring the trailing newline
// when the original had one.
func joinLines(lines []string, trailingNewline bool) string {
	if len(lines) == 0 {
		if trailingNewline {
			return "\n"
		}
		return ""
	}
	s := strings.Join(lines, "\n")
	if trailingNewline {
		s += "\n"
	}
	return s
}

// hasTrailingNewline reports whether s ends with a newline character.
func hasTrailingNewline(s string) bool {
	return len(s) > 0 && s[len(s)-1] == '\n'
}

// countLines counts HunkLines of the given kind.
func countLines(lines []HunkLine, kind LineKind) int {
	n := 0
	for _, l := range lines {
		if l.Kind == kind {
			n++
		}
	}
	return n
}

// ── I/O (swappable for tests via function variables) ─────────────────────────

// readFile and writeFile are variables so tests can replace them with in-memory
// implementations without touching the real filesystem.
var (
	readFile   = defaultReadFile
	writeFile  = defaultWriteFile
	removeFile = defaultRemoveFile
)

func defaultReadFile(path string) ([]byte, error) {
	// Delegate to os.ReadFile without importing os here; the import lives in
	// the io.go helper file so this file stays pure-logic.
	return osReadFile(path)
}

func defaultWriteFile(path string, content string) error {
	return osWriteFile(path, content)
}

func defaultRemoveFile(path string) error {
	return osRemoveFile(path)
}
