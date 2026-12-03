// Package patch implements parsing and application of unified diff patches.
//
// # Unified diff format
//
// The parser handles standard unified diffs as produced by `diff -u`,
// `git diff`, and most version-control systems:
//
//	--- a/path/to/file.go	2024-01-01 00:00:00 +0000
//	+++ b/path/to/file.go	2024-01-01 00:00:01 +0000
//	@@ -1,7 +1,7 @@ optionalContext
//	 unchanged line
//	-removed line
//	+added line
//	 unchanged line
//
// Multiple file patches and multiple hunks per file are supported.
// The special names /dev/null, a//dev/null, b//dev/null indicate file
// creation or deletion.
package patch

import (
	"fmt"
	"strconv"
	"strings"
)

// ── Types ─────────────────────────────────────────────────────────────────────

// FilePatch represents all the changes for a single file.
type FilePatch struct {
	// OldName is the path extracted from the "---" header (a/ prefix stripped).
	// "/dev/null" means the file is being created.
	OldName string
	// NewName is the path extracted from the "+++" header (b/ prefix stripped).
	// "/dev/null" means the file is being deleted.
	NewName string
	// Hunks is the ordered list of change hunks.
	Hunks []Hunk
}

// IsCreation reports whether this patch creates a new file.
func (fp FilePatch) IsCreation() bool { return fp.OldName == "/dev/null" }

// IsDeletion reports whether this patch deletes a file.
func (fp FilePatch) IsDeletion() bool { return fp.NewName == "/dev/null" }

// TargetPath returns the canonical file path to operate on.
// For deletions the old name is used; for creations the new name.
func (fp FilePatch) TargetPath() string {
	if fp.IsCreation() {
		return fp.NewName
	}
	return fp.OldName
}

// Hunk is a single contiguous region of changes within a file.
type Hunk struct {
	// OldStart is the 1-based starting line number in the original file.
	// May be 0 for the degenerate case of an empty original file.
	OldStart int
	// OldLines is the number of lines from the original file covered by this hunk.
	OldLines int
	// NewStart is the 1-based starting line number in the patched file.
	NewStart int
	// NewLines is the number of lines in the patched result covered by this hunk.
	NewLines int
	// Header is the optional text after the @@ marker (e.g. function name).
	Header string
	// Lines is the ordered sequence of lines in the hunk.
	Lines []HunkLine
}

// HunkLine is a single line within a Hunk.
type HunkLine struct {
	Kind LineKind
	// Text is the line content without the leading +/- or space prefix,
	// and without the trailing newline.
	Text string
}

// LineKind describes the role of a HunkLine.
type LineKind int8

const (
	// LineContext is an unchanged line (prefix " ").
	LineContext LineKind = iota
	// LineAdd is a line added by the patch (prefix "+").
	LineAdd
	// LineRemove is a line removed by the patch (prefix "-").
	LineRemove
	// LineNoNewline is the "\ No newline at end of file" marker.
	LineNoNewline
)

// ── Parser ────────────────────────────────────────────────────────────────────

// Parse parses a unified diff string and returns one FilePatch per file.
// It tolerates typical variations: git's a//b/ prefixes, file timestamps on
// header lines, Windows CRLF line endings.
func Parse(diff string) ([]FilePatch, error) {
	lines := splitLines(diff)
	var patches []FilePatch
	i := 0

	for i < len(lines) {
		// Find the next "--- " header.
		if !strings.HasPrefix(lines[i], "--- ") {
			i++
			continue
		}
		oldName, err := parseName(lines[i][4:])
		if err != nil {
			return nil, fmt.Errorf("patch: line %d: bad --- header: %w", i+1, err)
		}
		i++
		if i >= len(lines) || !strings.HasPrefix(lines[i], "+++ ") {
			return nil, fmt.Errorf("patch: expected +++ after --- at line %d", i)
		}
		newName, err := parseName(lines[i][4:])
		if err != nil {
			return nil, fmt.Errorf("patch: line %d: bad +++ header: %w", i+1, err)
		}
		i++

		fp := FilePatch{OldName: oldName, NewName: newName}

		// Parse all hunks for this file.
		for i < len(lines) && strings.HasPrefix(lines[i], "@@ ") {
			hunk, n, err := parseHunk(lines, i)
			if err != nil {
				return nil, err
			}
			fp.Hunks = append(fp.Hunks, hunk)
			i += n
		}
		patches = append(patches, fp)
	}

	if len(patches) == 0 {
		return nil, fmt.Errorf("patch: no file patches found in diff")
	}
	return patches, nil
}

// parseName extracts the file path from a "--- " or "++" header line suffix.
// It strips leading "a/" or "b/" prefixes (git convention) and trailing
// whitespace + timestamp fields.
func parseName(s string) (string, error) {
	// Strip trailing timestamp: anything after a tab.
	if idx := strings.IndexByte(s, '\t'); idx >= 0 {
		s = s[:idx]
	}
	s = strings.TrimSpace(s)
	if s == "" {
		return "", fmt.Errorf("empty file name")
	}
	// Strip git a/ or b/ prefix.
	switch {
	case strings.HasPrefix(s, "a/"):
		s, _ = strings.CutPrefix(s, "a/")
	case strings.HasPrefix(s, "b/"):
		s, _ = strings.CutPrefix(s, "b/")
	}
	return s, nil
}

// parseHunk parses one hunk starting at lines[start].
// Returns the parsed Hunk and the number of lines consumed.
func parseHunk(lines []string, start int) (Hunk, int, error) {
	header := lines[start]
	if !strings.HasPrefix(header, "@@ ") {
		return Hunk{}, 0, fmt.Errorf("patch: line %d: expected @@ hunk header", start+1)
	}

	// Parse "@@ -oldStart,oldLines +newStart,newLines @@ header"
	// The trailing @@ and header text are optional.
	end := strings.Index(header[3:], " @@")
	rangeStr := ""
	hunkHeader := ""
	if end >= 0 {
		rangeStr = strings.TrimSpace(header[3 : 3+end])
		hunkHeader = strings.TrimSpace(header[3+end+3:])
	} else {
		rangeStr = strings.TrimSpace(strings.TrimPrefix(header, "@@"))
	}

	oldStart, oldLines, newStart, newLines, err := parseRange(rangeStr)
	if err != nil {
		return Hunk{}, 0, fmt.Errorf("patch: line %d: %w", start+1, err)
	}

	hunk := Hunk{
		OldStart: oldStart,
		OldLines: oldLines,
		NewStart: newStart,
		NewLines: newLines,
		Header:   hunkHeader,
	}

	consumed := 1 // the @@ line itself
	i := start + 1
	oldCount, newCount := 0, 0

	for i < len(lines) {
		line := lines[i]

		// Stop at the next file header or hunk header.
		if strings.HasPrefix(line, "--- ") || strings.HasPrefix(line, "@@ ") {
			break
		}

		var hl HunkLine
		if len(line) == 0 {
			// Treat empty line as context (some tools emit this).
			hl = HunkLine{Kind: LineContext, Text: ""}
			oldCount++
			newCount++
		} else {
			switch line[0] {
			case ' ':
				hl = HunkLine{Kind: LineContext, Text: line[1:]}
				oldCount++
				newCount++
			case '+':
				hl = HunkLine{Kind: LineAdd, Text: line[1:]}
				newCount++
			case '-':
				hl = HunkLine{Kind: LineRemove, Text: line[1:]}
				oldCount++
			case '\\':
				hl = HunkLine{Kind: LineNoNewline, Text: line}
				// Does not count toward line numbers.
			default:
				// Unknown prefix — treat as context.
				hl = HunkLine{Kind: LineContext, Text: line}
				oldCount++
				newCount++
			}
		}
		hunk.Lines = append(hunk.Lines, hl)
		i++
		consumed++

		// Stop when we've consumed the declared number of lines.
		if oldCount == hunk.OldLines && newCount == hunk.NewLines {
			break
		}
	}

	return hunk, consumed, nil
}

// parseRange parses "-oldStart[,oldLines] +newStart[,newLines]".
func parseRange(s string) (oldStart, oldLines, newStart, newLines int, err error) {
	parts := strings.Fields(s)
	if len(parts) < 2 {
		return 0, 0, 0, 0, fmt.Errorf("invalid hunk range %q: expected two fields", s)
	}
	if oldStart, oldLines, err = parseLineRange(parts[0]); err != nil {
		return
	}
	if newStart, newLines, err = parseLineRange(parts[1]); err != nil {
		return
	}
	return
}

// parseLineRange parses "-start[,count]" or "+start[,count]".
func parseLineRange(s string) (start, count int, err error) {
	s = strings.TrimLeft(s, "+-")
	if idx := strings.IndexByte(s, ','); idx >= 0 {
		start, err = strconv.Atoi(s[:idx])
		if err != nil {
			return 0, 0, fmt.Errorf("bad line range start %q: %w", s, err)
		}
		count, err = strconv.Atoi(s[idx+1:])
		if err != nil {
			return 0, 0, fmt.Errorf("bad line range count %q: %w", s, err)
		}
	} else {
		start, err = strconv.Atoi(s)
		if err != nil {
			return 0, 0, fmt.Errorf("bad line range %q: %w", s, err)
		}
		count = 1 // default is 1 line when omitted
	}
	return
}

// splitLines splits s by \n, stripping trailing \r (CRLF tolerance).
func splitLines(s string) []string {
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, "\r")
	}
	// Drop trailing empty line if the input ended with a newline.
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}
