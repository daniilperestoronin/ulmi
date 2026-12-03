package tool

import (
	"fmt"
	"strings"
)

// DefaultBashModelOutputBytes is the maximum bash result sent back to the LLM.
// The full result may still be retained by the interactive UI.
const DefaultBashModelOutputBytes = 200 * 1024

// DefaultModelOutputBytes is the history cap for read/grep/list/glob results.
const DefaultModelOutputBytes = 100 * 1024

// OutputStats describes how a model-visible tool result was limited.
type OutputStats struct {
	OriginalBytes int
	OriginalLines int
	ShownBytes    int
	ShownLines    int
	Truncated     bool
}

// LimitText keeps a prefix within both line and byte limits.
// A non-positive limit disables that dimension.
func LimitText(input string, maxLines, maxBytes int) (string, OutputStats) {
	stats := OutputStats{
		OriginalBytes: len(input),
		OriginalLines: countLines(input),
	}
	if (maxLines <= 0 || stats.OriginalLines <= maxLines) &&
		(maxBytes <= 0 || stats.OriginalBytes <= maxBytes) {
		stats.ShownBytes = stats.OriginalBytes
		stats.ShownLines = stats.OriginalLines
		return input, stats
	}

	end := prefixBoundary(input, maxLines, maxBytes)
	output := input[:end]
	stats.ShownBytes = len(output)
	stats.ShownLines = countLines(output)
	stats.Truncated = true
	return output, stats
}

// LimitHeadTail keeps the beginning and end of a large result.
func LimitHeadTail(input string, maxBytes int) (string, OutputStats) {
	stats := OutputStats{
		OriginalBytes: len(input),
		OriginalLines: countLines(input),
	}
	if maxBytes <= 0 || len(input) <= maxBytes {
		stats.ShownBytes = stats.OriginalBytes
		stats.ShownLines = stats.OriginalLines
		return input, stats
	}

	marker := "\n... (output truncated; showing head and tail) ...\n"
	if len(marker) >= maxBytes {
		output, limited := LimitText(input, 0, maxBytes)
		limited.OriginalBytes = stats.OriginalBytes
		limited.OriginalLines = stats.OriginalLines
		return output, limited
	}
	for range 2 {
		payloadBytes := maxBytes - len(marker)
		omitted := len(input) - payloadBytes
		marker = fmt.Sprintf("\n... (%d bytes omitted; showing head and tail) ...\n", omitted)
	}
	payloadBytes := maxBytes - len(marker)
	headBytes := payloadBytes / 2
	tailBytes := payloadBytes - headBytes
	headEnd := validUTF8Prefix(input, headBytes)
	tailStart := validUTF8Suffix(input, len(input)-tailBytes)
	omitted := len(input) - headEnd - (len(input) - tailStart)
	marker = fmt.Sprintf("\n... (%d bytes omitted; showing head and tail) ...\n", omitted)
	output := input[:headEnd] + marker + input[tailStart:]
	stats.ShownBytes = len(output)
	stats.ShownLines = countLines(output)
	stats.Truncated = true
	return output, stats
}

// LimitResultForModel applies history-only limits to a tool result.
// Errors remain complete so the model has enough context to recover.
func LimitResultForModel(toolName, output string, isError bool) string {
	if isError {
		return output
	}
	limit := modelOutputLimit(toolName)
	if limit <= 0 || len(output) <= limit {
		return output
	}
	limited, _ := LimitHeadTail(output, limit)
	return limited
}

func modelOutputLimit(toolName string) int {
	switch toolName {
	case "bash":
		return DefaultBashModelOutputBytes
	case "read", "grep", "list", "glob":
		return DefaultModelOutputBytes
	default:
		return 0
	}
}

func prefixBoundary(input string, maxLines, maxBytes int) int {
	end := len(input)
	if maxBytes > 0 && end > maxBytes {
		end = validUTF8Prefix(input, maxBytes)
	}
	if maxLines <= 0 {
		return end
	}
	lineEnd := 0
	for range maxLines {
		next := strings.IndexByte(input[lineEnd:], '\n')
		if next < 0 {
			lineEnd = len(input)
			break
		}
		lineEnd += next + 1
	}
	if lineEnd < end {
		return lineEnd
	}
	return end
}

func validUTF8Prefix(input string, end int) int {
	if end >= len(input) {
		return len(input)
	}
	for end > 0 && end < len(input) && input[end]&0xc0 == 0x80 {
		end--
	}
	return end
}

func validUTF8Suffix(input string, start int) int {
	if start <= 0 {
		return 0
	}
	for start < len(input) && input[start]&0xc0 == 0x80 {
		start++
	}
	return start
}

func countLines(input string) int {
	if input == "" {
		return 0
	}
	lines := strings.Count(input, "\n")
	if input[len(input)-1] != '\n' {
		lines++
	}
	return lines
}
