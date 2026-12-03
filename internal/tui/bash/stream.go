package bash

import (
	"context"
	"encoding/json"
	"fmt"
	"io"

	tea "charm.land/bubbletea/v2"

	"github.com/daniilperestoronin/ulmi/internal/llm"
	"github.com/daniilperestoronin/ulmi/internal/tool"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/strip"
)

// StreamEnv is the execution environment for a PTY stream. App fills it;
// bash must not read App.
type StreamEnv struct {
	Ctx    context.Context
	Tools  *tool.Registry
	Listen <-chan tea.Msg
}

// ListenCmd reads the next event from the bash events channel.
func ListenCmd(events <-chan tea.Msg) tea.Cmd {
	return func() tea.Msg {
		msg, ok := <-events
		if !ok {
			return nil
		}
		return msg
	}
}

// StartUserShell launches a background "!" shell against the bash tool.
func StartUserShell(env StreamEnv, command, callID string, stdin io.Reader, events chan<- tea.Msg) tea.Cmd {
	args, err := json.Marshal(map[string]string{"command": command})
	if err != nil {
		return func() tea.Msg {
			return strip.BashDoneMsg{CallID: callID, IsError: true, ErrMsg: err.Error()}
		}
	}
	go runToolStream(env.Ctx, env.Tools, "bash", args, callID, stdin, events)
	return ListenCmd(env.Listen)
}

// StartAgent launches a background bash tool call from the agent loop.
func StartAgent(env StreamEnv, bashCall llm.ToolCall, stdin io.Reader, events chan<- tea.Msg) tea.Cmd {
	go runToolStream(env.Ctx, env.Tools, bashCall.Name, json.RawMessage(bashCall.Arguments), bashCall.ID, stdin, events)
	return ListenCmd(env.Listen)
}

func runToolStream(ctx context.Context, reg *tool.Registry, name string, args json.RawMessage, callID string, stdin io.Reader, events chan<- tea.Msg) {
	defer close(events)

	if reg == nil {
		events <- strip.BashDoneMsg{
			CallID: callID, IsError: true,
			ErrMsg: "bash tool not available",
		}
		return
	}

	t, ok := reg.Get(name)
	if !ok {
		events <- strip.BashDoneMsg{
			CallID: callID, IsError: true,
			ErrMsg: fmt.Sprintf("tool %q not found", name),
		}
		return
	}

	st, isStreaming := t.(tool.StreamingTool)
	if !isStreaming {
		out, runErr := t.Run(ctx, args)
		done := strip.BashDoneMsg{CallID: callID, Output: out}
		if runErr != nil {
			done.IsError = true
			done.ErrMsg = runErr.Error()
		}
		events <- done
		return
	}

	sio := tool.StreamIO{
		OnOutput: func(chunk string) {
			events <- strip.BashOutputMsg{CallID: callID, Chunk: chunk}
		},
		OnStarted: func(pid int) {
			events <- strip.BashStartedMsg{CallID: callID, PID: pid}
		},
		Stdin: stdin,
	}

	out, runErr := st.RunStream(ctx, args, sio)
	done := strip.BashDoneMsg{CallID: callID, Output: out}
	if runErr != nil {
		done.IsError = true
		done.ErrMsg = runErr.Error()
	}
	events <- done
}
