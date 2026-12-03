package turn

import (
	"github.com/daniilperestoronin/ulmi/internal/llm"
	"github.com/daniilperestoronin/ulmi/internal/tool"
)

// NewStreamRequest builds the next LLM request from session identity, history,
// and tool definitions. Chrome (spinner, chat) stays on the caller.
func NewStreamRequest(model string, history []llm.Message, info llm.ModelInfo, tools []llm.ToolDefinition, cache llm.CacheConfig) *llm.Request {
	req := &llm.Request{
		Model:    model,
		Messages: history,
		Stream:   true,
		Cache:    cache,
	}
	if info.MaxOutput > 0 {
		req.MaxTokens = info.MaxOutput
	}
	if info.ContextWindow > 0 {
		req.ContextWindow = info.ContextWindow
	}
	if info.Temperature != 0 {
		req.Temperature = info.Temperature
	}
	if info.ThinkingBudget > 0 {
		req.ThinkingBudget = info.ThinkingBudget
	}
	if len(tools) > 0 {
		req.Tools = tools
	}
	return req
}

// ToolDefs is the nil-safe tool catalog for a stream request.
func ToolDefs(reg *tool.Registry) []llm.ToolDefinition {
	if reg == nil {
		return nil
	}
	return reg.Definitions()
}
