// Package thinkparse splits reasoning text wrapped in … tags
// (common in Ollama models such as Qwen3) from the visible assistant reply.
package thinkparse

import "strings"

const (
	openTag  = "<" + "think" + ">"
	closeTag = "<" + "/think" + ">"
)

// Splitter incrementally separates thinking and visible text from a stream.
type Splitter struct {
	inThink bool
	pending string
}

// Reset clears parser state for a new response.
func (s *Splitter) Reset() {
	s.inThink = false
	s.pending = ""
}

// Push processes one streaming chunk. Returned strings may both be non-empty.
func (s *Splitter) Push(chunk string) (thinking, text string) {
	data := s.pending + chunk
	s.pending = ""

	var thinkB, textB strings.Builder
	i := 0
	for i < len(data) {
		if s.inThink {
			idx := strings.Index(data[i:], closeTag)
			if idx == -1 {
				rest := data[i:]
				if partial := partialTagSuffix(rest, closeTag); partial != "" {
					s.pending = partial
					thinkB.WriteString(rest[:len(rest)-len(partial)])
				} else {
					thinkB.WriteString(rest)
				}
				break
			}
			thinkB.WriteString(data[i : i+idx])
			i += idx + len(closeTag)
			s.inThink = false
			continue
		}

		idx := strings.Index(data[i:], openTag)
		if idx == -1 {
			rest := data[i:]
			if partial := partialTagSuffix(rest, openTag); partial != "" {
				s.pending = partial
				textB.WriteString(rest[:len(rest)-len(partial)])
			} else {
				textB.WriteString(rest)
			}
			break
		}
		textB.WriteString(data[i : i+idx])
		i += idx + len(openTag)
		s.inThink = true
	}

	return thinkB.String(), textB.String()
}

// Strip removes all complete … blocks from s.
func Strip(s string) string {
	var out strings.Builder
	for {
		start := strings.Index(s, openTag)
		if start == -1 {
			out.WriteString(s)
			break
		}
		out.WriteString(s[:start])
		s = s[start+len(openTag):]
		end := strings.Index(s, closeTag)
		if end == -1 {
			break
		}
		s = s[end+len(closeTag):]
	}
	return out.String()
}

func partialTagSuffix(s, tag string) string {
	for n := len(tag) - 1; n >= 1; n-- {
		suffix := tag[:n]
		if strings.HasSuffix(s, suffix) {
			return suffix
		}
	}
	return ""
}
