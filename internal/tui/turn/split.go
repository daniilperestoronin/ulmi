package turn

import (
	"github.com/daniilperestoronin/ulmi/internal/llm"
	"github.com/daniilperestoronin/ulmi/internal/tool"
)

// splitStreamingToolCall pulls the first StreamingTool call aside so it can run
// on the PTY path; remaining calls are deferred until it finishes.
func splitStreamingToolCall(reg *tool.Registry, calls []llm.ToolCall) (*llm.ToolCall, []llm.ToolCall) {
	if reg == nil {
		return nil, append([]llm.ToolCall(nil), calls...)
	}
	var bashCall *llm.ToolCall
	var other []llm.ToolCall
	for i := range calls {
		if t, ok := reg.Get(calls[i].Name); ok {
			if _, isStream := t.(tool.StreamingTool); isStream && bashCall == nil {
				bashCall = &calls[i]
				continue
			}
		}
		other = append(other, calls[i])
	}
	return bashCall, other
}
