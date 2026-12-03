package perm

import (
	"github.com/daniilperestoronin/ulmi/internal/llm"
	"github.com/daniilperestoronin/ulmi/internal/tool"
)

// Confirm is the confirm-dialog payload for App.applyPermOutcome.
type Confirm struct {
	ToolName string
	Subject  string
	Agent    string
	Queue    int
}

// Outcome is chrome data from permission confirms. State never takes App;
// App.applyPermOutcome is the mutator.
type Outcome struct {
	Notices      []string
	Show         *Confirm
	Replace      *Confirm
	CloseConfirm bool
	Relayout     bool
	StartExecute bool
	Approved     []llm.ToolCall
	Results      []tool.Result
	ListenAsk    bool
}
