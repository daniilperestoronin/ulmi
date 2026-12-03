package turn

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/daniilperestoronin/ulmi/internal/llm"
	"github.com/daniilperestoronin/ulmi/internal/tool"
)

// StreamOpenedMsg delivers the open iterator after the initial HTTP connection.
type StreamOpenedMsg struct {
	Iter llm.StreamIterator
}

// StreamErrMsg signals a streaming or cancellation error.
type StreamErrMsg struct {
	Err error
}

// ToolsExecutedMsg carries results after all tool calls have been run.
type ToolsExecutedMsg struct {
	Results []tool.Result
	Calls   []llm.ToolCall
}

// ToolProgressMsg updates the live indicator while tools execute.
type ToolProgressMsg struct {
	Phase  string
	Detail string
}

// ToolSoftTimeoutMsg enables message queuing after a long foreground tool run.
type ToolSoftTimeoutMsg struct{}

// TokenMsg is one streamed text or thinking delta.
type TokenMsg struct {
	Token      string
	IsThinking bool
}

// StreamDoneMsg is the provider EventDone payload.
type StreamDoneMsg struct {
	Usage         llm.Usage
	ToolCalls     []llm.ToolCall
	AssistantText string
}

// FileIndexRefreshedMsg is emitted after a post-turn file-index refresh.
type FileIndexRefreshedMsg struct {
	Err error
}

// FileIndexRefreshCmd runs a file-index refresh after a turn.
func FileIndexRefreshCmd(ctx context.Context, refresh func(context.Context) error) tea.Cmd {
	if refresh == nil {
		return nil
	}
	return func() tea.Msg {
		return FileIndexRefreshedMsg{Err: refresh(ctx)}
	}
}
