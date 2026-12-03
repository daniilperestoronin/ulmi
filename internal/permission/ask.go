package permission

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
)

// AskRequest is a permission prompt from a (background) sub-agent that must be
// answered in the parent TUI.
type AskRequest struct {
	ID       string
	JobID    string
	Agent    string
	ToolName string
	Subject  string
	reply    chan bool
}

// Reply resolves the ask with allow=true or deny=false.
func (r AskRequest) Reply(allow bool) {
	if r.reply == nil {
		return
	}
	select {
	case r.reply <- allow:
	default:
	}
}

// AskBridge routes Ask-level permission checks from sub-agent tool loops to the
// parent TUI. Callers block in Ask until Reply is invoked (or ctx cancels).
type AskBridge struct {
	ch     chan AskRequest
	seq    atomic.Uint64
	mu     sync.Mutex
	closed bool
}

// NewAskBridge creates a bridge with a buffered request channel.
func NewAskBridge() *AskBridge {
	return &AskBridge{ch: make(chan AskRequest, 16)}
}

// Requests returns the channel of pending asks for the TUI to consume.
func (b *AskBridge) Requests() <-chan AskRequest {
	if b == nil {
		return nil
	}
	return b.ch
}

// Ask enqueues a permission prompt and blocks until the user replies or ctx ends.
// Returns false (deny) when the bridge is nil, closed, ctx is nil, or the context cancels.
func (b *AskBridge) Ask(ctx context.Context, jobID, agent, toolName, subject string) bool {
	if b == nil {
		return false
	}
	if ctx == nil {
		return false
	}
	reply := make(chan bool, 1)
	req := AskRequest{
		ID:       fmt.Sprintf("ask-%d", b.seq.Add(1)),
		JobID:    jobID,
		Agent:    agent,
		ToolName: toolName,
		Subject:  subject,
		reply:    reply,
	}
	b.mu.Lock()
	closed := b.closed
	ch := b.ch
	b.mu.Unlock()
	if closed || ch == nil {
		return false
	}
	select {
	case ch <- req:
	case <-ctx.Done():
		return false
	}
	select {
	case allow := <-reply:
		return allow
	case <-ctx.Done():
		return false
	}
}

// Close stops accepting new asks. In-flight Ask calls may still complete.
func (b *AskBridge) Close() {
	if b == nil {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed {
		return
	}
	b.closed = true
	close(b.ch)
}
