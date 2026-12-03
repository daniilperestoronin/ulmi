package bash

import (
	"io"
)

// OpenStdinPipe creates the stdin pipe and a serializer goroutine for writes.
func (b *State) OpenStdinPipe() io.Reader {
	b.CloseStdinPipe()
	pr, pw := io.Pipe()
	ch := make(chan []byte, 64)
	b.StdinWriter = pw
	b.StdinCh = ch
	go func() {
		for data := range ch {
			_, _ = pw.Write(data)
		}
	}()
	return pr
}

// CloseStdinPipe closes the serializer and the pipe write end.
func (b *State) CloseStdinPipe() {
	if b == nil {
		return
	}
	if b.StdinCh != nil {
		close(b.StdinCh)
		b.StdinCh = nil
	}
	if b.StdinWriter != nil {
		_ = b.StdinWriter.Close() // pipe write end; close error is not actionable
		b.StdinWriter = nil
	}
}

// EnqueueStdin queues bytes for the PTY. Drops rather than block the TUI loop.
func (b *State) EnqueueStdin(data []byte) {
	if b == nil || b.StdinCh == nil {
		return
	}
	payload := append([]byte(nil), data...)
	select {
	case b.StdinCh <- payload:
	default:
	}
}

// WriteStdin forwards PTY key bytes, interrupting on Ctrl+C when pid is live.
func (b *State) WriteStdin(id string, data []byte, interrupt func(int)) {
	if len(data) == 0 || b == nil || b.StdinWriter == nil || !b.MatchesLive(id) {
		return
	}
	if len(data) == 1 && data[0] == 0x03 && b.PID > 0 && interrupt != nil {
		interrupt(b.PID)
	}
	b.EnqueueStdin(data)
}

// Cleanup tears down stdin, PTY fields, and the user-shell cancel scope.
func (b *State) Cleanup() {
	if b == nil {
		return
	}
	b.CloseStdinPipe()
	b.PID = 0
	b.Terminal = nil
	b.Events = nil
	b.OrigCalls = nil
	b.OtherCalls = nil
	b.PendingResults = nil
	b.Mode = ModeAgent
	b.UserCommand = ""
	if b.StreamCancel != nil {
		b.StreamCancel()
		b.StreamCancel = nil
	}
	b.StreamCtx = nil
}

// MatchesLive reports whether id is the in-flight PTY session.
func (b *State) MatchesLive(id string) bool {
	return b != nil && b.Terminal != nil && b.Terminal.CallID() == id && b.Terminal.IsRunning()
}
