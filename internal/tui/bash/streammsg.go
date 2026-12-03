package bash

import (
	tea "charm.land/bubbletea/v2"

	"github.com/daniilperestoronin/ulmi/internal/tui/ui/ops"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/strip"
)

// StreamMsg is chrome after a PTY /ps message. App applies paint, done, and kill.
type StreamMsg struct {
	Listen    bool
	Paint     bool
	Done      bool
	DoneMsg   strip.BashDoneMsg
	KillID    string
	Kill      bool
	HasInput  bool
	InputID   string
	Input     []byte
	RefreshPs bool
	ClosePs   bool
}

// ApplyStreamMsg records PID/output on State and classifies follow-up chrome.
func (b *State) ApplyStreamMsg(msg tea.Msg) (StreamMsg, bool) {
	if b == nil {
		return StreamMsg{}, false
	}
	switch msg := msg.(type) {
	case strip.BashStartedMsg:
		b.PID = msg.PID
		if b.ShellMgr != nil {
			b.ShellMgr.SetPID(msg.CallID, msg.PID)
		}
		return StreamMsg{Listen: true}, true
	case strip.BashOutputMsg:
		if b.ShellMgr != nil {
			b.ShellMgr.AppendOutput(msg.CallID, msg.Chunk)
		}
		paint := b.Terminal != nil && b.Terminal.CallID() == msg.CallID
		if paint {
			b.Terminal.AppendOutput(msg.Chunk)
		}
		return StreamMsg{Listen: true, Paint: paint}, true
	case strip.BashDoneMsg:
		return StreamMsg{Done: true, DoneMsg: msg}, true
	case ops.PsClosedMsg:
		return StreamMsg{ClosePs: true}, true
	case ops.PsRefreshMsg:
		return StreamMsg{RefreshPs: true}, true
	case ops.PsKillMsg:
		return StreamMsg{Kill: true, KillID: msg.ID}, true
	case ops.PsInputMsg:
		return StreamMsg{HasInput: true, InputID: msg.ID, Input: msg.Data}, true
	}
	return StreamMsg{}, false
}
