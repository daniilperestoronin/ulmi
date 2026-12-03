package turn

import "github.com/daniilperestoronin/ulmi/internal/llm"

// AskItem is a tool call that requires user confirmation.
type AskItem struct {
	Call    llm.ToolCall
	Subject string
}
