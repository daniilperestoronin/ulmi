package permission

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
)

// QuestionOption is one multiple-choice option.
type QuestionOption struct {
	Label       string
	Description string
}

// QuestionItem is a single question in a question-tool request.
type QuestionItem struct {
	Header      string
	Question    string
	Options     []QuestionOption
	MultiSelect bool
}

// QuestionAnswer is the user's answer to one QuestionItem.
type QuestionAnswer struct {
	// Selected are chosen option labels (empty when only Other text was used).
	Selected []string
	// Other is free-text when the user picked Other or typed notes.
	Other string
}

// QuestionRequest is a blocking prompt from the question tool.
type QuestionRequest struct {
	ID        string
	JobID     string
	Agent     string
	Questions []QuestionItem
	reply     chan QuestionReply
}

// QuestionReply resolves a QuestionRequest.
type QuestionReply struct {
	Answers  []QuestionAnswer
	Canceled bool
}

// Reply sends the user's answers (or cancel) to the waiting tool.
func (r QuestionRequest) Reply(reply QuestionReply) {
	if r.reply == nil {
		return
	}
	select {
	case r.reply <- reply:
	default:
	}
}

// QuestionBridge routes question-tool prompts to the TUI.
type QuestionBridge struct {
	ch     chan QuestionRequest
	seq    atomic.Uint64
	mu     sync.Mutex
	closed bool
}

// NewQuestionBridge creates a bridge with a buffered request channel.
func NewQuestionBridge() *QuestionBridge {
	return &QuestionBridge{ch: make(chan QuestionRequest, 8)}
}

// Requests returns the channel of pending questions for the TUI.
func (b *QuestionBridge) Requests() <-chan QuestionRequest {
	if b == nil {
		return nil
	}
	return b.ch
}

// Ask enqueues questions and blocks until the user replies or ctx ends.
// Returns an error when the bridge is nil/closed, ctx is nil, ctx cancels, or the user cancels.
func (b *QuestionBridge) Ask(ctx context.Context, jobID, agent string, questions []QuestionItem) ([]QuestionAnswer, error) {
	if b == nil {
		return nil, fmt.Errorf("no interactive user")
	}
	if ctx == nil {
		return nil, fmt.Errorf("nil context")
	}
	if len(questions) == 0 {
		return nil, fmt.Errorf("no questions provided")
	}
	reply := make(chan QuestionReply, 1)
	req := QuestionRequest{
		ID:        fmt.Sprintf("q-%d", b.seq.Add(1)),
		JobID:     jobID,
		Agent:     agent,
		Questions: questions,
		reply:     reply,
	}
	b.mu.Lock()
	closed := b.closed
	ch := b.ch
	b.mu.Unlock()
	if closed || ch == nil {
		return nil, fmt.Errorf("no interactive user")
	}
	select {
	case ch <- req:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	select {
	case r := <-reply:
		if r.Canceled {
			return nil, fmt.Errorf("user cancelled")
		}
		return r.Answers, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// Close stops accepting new questions.
func (b *QuestionBridge) Close() {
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
