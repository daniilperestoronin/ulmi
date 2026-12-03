package overlay

import "github.com/daniilperestoronin/ulmi/internal/tui/ui/status"

// HintsInput is overlay-visible flags for the bottom hints bar.
type HintsInput struct {
	Streaming, ToolRunning, ToolRunningSoft bool
	QueuedMessages                          int
	ShowTaskPanel, LeaderMode               bool
	Top                                     ID
	ExitConfirm, ShowConfirm, ShowRetry     bool
	HasWindow                               bool
	ChatAtBottom, Copied, MouseEnabled      bool
	BashRunning                             bool
	LeaderKey                               string
	Width                                   int
}

// Hints projects overlay visibility onto the hints-bar DTO.
func Hints(in HintsInput) status.HintsState {
	return status.HintsState{
		Streaming:         in.Streaming,
		ToolRunning:       in.ToolRunning,
		ToolRunningSoft:   in.ToolRunningSoft,
		QueuedMessages:    in.QueuedMessages,
		ShowTaskPanel:     in.ShowTaskPanel,
		LeaderMode:        in.LeaderMode,
		ShowModels:        in.Top == Models,
		ShowAgents:        in.Top == Agents,
		ShowHelp:          in.Top == Help || in.Top == History,
		ShowDetails:       in.Top == Details || in.Top == Status || in.Top == Context,
		ShowEditorOverlay: in.Top == Editor,
		ExitConfirm:       in.ExitConfirm,
		ShowConfirm:       in.ShowConfirm && !in.HasWindow,
		ShowRetry:         in.ShowRetry && !in.HasWindow,
		ChatAtBottom:      in.ChatAtBottom,
		Copied:            in.Copied,
		MouseEnabled:      in.MouseEnabled,
		BashRunning:       in.BashRunning,
		LeaderKey:         in.LeaderKey,
		Width:             in.Width,
	}
}
