package tool

import (
	"fmt"
	"strings"

	"github.com/daniilperestoronin/ulmi/internal/llm"
)

const (
	// defaultMicroLookback protects the most recent messages from clearing.
	// It mirrors the Anthropic rolling-cache lookback window
	// (cacheLookbackBlocks) so the cached suffix stays byte-stable per turn.
	defaultMicroLookback = 20
	defaultMicroMinBytes = 2048
)

// MicroCompactOptions controls per-turn pruning of old tool results.
type MicroCompactOptions struct {
	// Lookback is the number of trailing messages protected from clearing.
	// Only tool results strictly before len(msgs)-Lookback are eligible, which
	// keeps the rolling prompt-cache breakpoint (placed inside this window) and
	// everything after it byte-identical across turns.
	Lookback int
	// MinBytes is the smallest tool-result body that is worth clearing.
	MinBytes int
}

// DefaultMicroCompactOptions returns the production pruning thresholds.
func DefaultMicroCompactOptions() MicroCompactOptions {
	return MicroCompactOptions{
		Lookback: defaultMicroLookback,
		MinBytes: defaultMicroMinBytes,
	}
}

// MicroCompact replaces old large tool-result bodies with a short stub.
//
// It only touches tool results that lie strictly before the cache lookback
// point (len(msgs)-Lookback), leaving the tail — where the rolling prompt-cache
// breakpoint sits — untouched. Because history only grows between turns, the
// set of cleared results is monotonic: a result cleared on one turn stays
// cleared on the next, so consecutive requests share an identical cacheable
// prefix. Tool call IDs are always preserved.
func MicroCompact(msgs []llm.Message, opts MicroCompactOptions) []llm.Message {
	if len(msgs) == 0 {
		return msgs
	}
	opts = normalizeMicroOpts(opts)
	idxs := compactableToolIndexes(msgs, opts)
	if len(idxs) == 0 {
		return msgs
	}
	names := toolNamesByCallID(msgs)
	out := append([]llm.Message(nil), msgs...)
	for _, i := range idxs {
		name := names[out[i].ToolCallID]
		out[i].Content = clearedToolResult(name, out[i].Content)
	}
	return out
}

func normalizeMicroOpts(opts MicroCompactOptions) MicroCompactOptions {
	if opts.Lookback < 0 {
		opts.Lookback = 0
	}
	if opts.MinBytes <= 0 {
		opts.MinBytes = defaultMicroMinBytes
	}
	return opts
}

func compactableToolIndexes(msgs []llm.Message, opts MicroCompactOptions) []int {
	cutoff := len(msgs) - opts.Lookback
	if cutoff <= 0 {
		return nil
	}
	var idxs []int
	for i := 0; i < cutoff; i++ {
		if msgs[i].Role != llm.RoleTool {
			continue
		}
		if len(msgs[i].Content) < opts.MinBytes {
			continue
		}
		if isClearedToolResult(msgs[i].Content) {
			continue
		}
		idxs = append(idxs, i)
	}
	return idxs
}

func toolNamesByCallID(msgs []llm.Message) map[string]string {
	names := make(map[string]string)
	for _, m := range msgs {
		for _, tc := range m.ToolCalls {
			names[tc.ID] = tc.Name
		}
	}
	return names
}

func clearedToolResult(toolName, original string) string {
	if toolName == "" {
		toolName = "tool"
	}
	return fmt.Sprintf("[tool result cleared: %s, %d bytes]", toolName, len(original))
}

func isClearedToolResult(content string) bool {
	return strings.HasPrefix(content, "[tool result cleared:")
}
