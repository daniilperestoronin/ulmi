// Package mention provides @-file-mention parsing and content resolution for
// the ulmi TUI.  When a user types @path/to/file in the chat input, these
// utilities extract the path, read its contents, and inject them as structured
// context into the LLM request.
package mention

import (
	"os"
	"unicode"
	"unicode/utf8"
)

// Mention represents a single @-file mention found in user text.
type Mention struct {
	// Path is the file or directory path (without the leading "@").
	Path string
	// IsDir is true when the path refers to a directory.
	IsDir bool
	// Start is the byte offset of the "@" character in the original text.
	Start int
	// End is the byte offset of the first character after the mention token.
	End int
}

// Parse extracts all @-mentions from text and validates them against the disk.
//
// Trigger rules (consistent with Claude Code / Cursor):
//   - "@" must be at the start of the text or preceded by a whitespace rune.
//   - The path ends at the next whitespace rune or end of string.
//   - Paths wrapped in double-quotes support embedded spaces: @"path with spaces".
//   - Mentions whose paths do not exist on disk are silently ignored.
func Parse(text string) []Mention {
	runes, runeToBytes := runeOffsets(text)
	var result []Mention
	i := 0
	for i < len(runes) {
		at, path, next, ok := nextMention(runes, i)
		i = next
		if !ok {
			continue
		}
		info, err := os.Stat(path)
		if err != nil {
			continue
		}
		result = append(result, Mention{
			Path:  path,
			IsDir: info.IsDir(),
			Start: runeToBytes[at],
			End:   runeToBytes[i],
		})
	}
	return result
}

func runeOffsets(text string) ([]rune, []int) {
	runes := []rune(text)
	runeToBytes := make([]int, len(runes)+1)
	byteIdx := 0
	for i, r := range runes {
		runeToBytes[i] = byteIdx
		byteIdx += utf8.RuneLen(r)
	}
	runeToBytes[len(runes)] = byteIdx
	return runes, runeToBytes
}

func nextMention(runes []rune, i int) (at int, path string, next int, ok bool) {
	for i < len(runes) {
		if runes[i] != '@' {
			i++
			continue
		}
		if i > 0 && !unicode.IsSpace(runes[i-1]) {
			i++
			continue
		}
		at = i
		i++
		pathRunes, i := scanMentionPath(runes, i)
		if len(pathRunes) == 0 {
			return 0, "", i, false
		}
		return at, string(pathRunes), i, true
	}
	return 0, "", i, false
}

func scanMentionPath(runes []rune, i int) ([]rune, int) {
	if i < len(runes) && runes[i] == '"' {
		i++
		start := i
		for i < len(runes) && runes[i] != '"' {
			i++
		}
		pathRunes := runes[start:i]
		if i < len(runes) {
			i++
		}
		return pathRunes, i
	}
	start := i
	for i < len(runes) && !unicode.IsSpace(runes[i]) {
		i++
	}
	return runes[start:i], i
}

// StripMentions removes all @mention tokens from text, preserving the rest.
func StripMentions(text string) string {
	mentions := Parse(text)
	if len(mentions) == 0 {
		return text
	}

	result := make([]byte, 0, len(text))
	prev := 0
	for _, m := range mentions {
		result = append(result, text[prev:m.Start]...)
		prev = m.End
	}
	result = append(result, text[prev:]...)

	// Normalise any runs of whitespace left behind by the removals.
	out := make([]rune, 0, len([]rune(string(result))))
	prevSpace := false
	for _, r := range string(result) {
		if unicode.IsSpace(r) {
			if !prevSpace {
				out = append(out, r)
			}
			prevSpace = true
		} else {
			out = append(out, r)
			prevSpace = false
		}
	}

	// Trim leading/trailing whitespace.
	s := string(out)
	for len(s) > 0 {
		r, size := utf8.DecodeRuneInString(s)
		if unicode.IsSpace(r) {
			s = s[size:]
		} else {
			break
		}
	}
	for len(s) > 0 {
		r, size := utf8.DecodeLastRuneInString(s)
		if unicode.IsSpace(r) {
			s = s[:len(s)-size]
		} else {
			break
		}
	}
	return s
}
