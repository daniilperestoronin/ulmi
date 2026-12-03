package turn

import "strings"

// MaxSendQueue is the number of follow-up messages that can wait on the agent.
const MaxSendQueue = 8

// QueuedMessage is one user follow-up waiting for the agent to go idle.
type QueuedMessage struct {
	Text string
}

// Queue holds user messages submitted while the agent is busy.
// While a queued item is loaded into the composer for edit, the slot stays
// in the queue (marked editing), dequeue is paused, and submit updates the
// text in place at the original index.
type Queue struct {
	Items        []QueuedMessage
	Editing      bool
	EditIndex    int
	EditOriginal string
}

// Enqueue appends a trimmed follow-up. Empty text and a full queue are rejected.
func (q *Queue) Enqueue(text string) bool {
	text = strings.TrimSpace(text)
	if text == "" {
		return false
	}
	if q.Occupied() >= MaxSendQueue {
		return false
	}
	q.Items = append(q.Items, QueuedMessage{Text: text})
	return true
}

// Len is the number of queued messages.
func (q *Queue) Len() int { return len(q.Items) }

// Occupied is the number of queue slots in use (items stay while editing).
func (q *Queue) Occupied() int { return len(q.Items) }

// IsEditing reports whether a queued slot is loaded in the composer.
func (q *Queue) IsEditing() bool { return q.Editing }

// EditSlot returns the index of the in-progress edit, if any.
func (q *Queue) EditSlot() (index int, ok bool) {
	if !q.Editing {
		return 0, false
	}
	return q.EditIndex, true
}

// Snapshot returns a copy of the queued messages for the panel.
func (q *Queue) Snapshot() []QueuedMessage {
	if len(q.Items) == 0 {
		return nil
	}
	out := make([]QueuedMessage, len(q.Items))
	copy(out, q.Items)
	return out
}

// Texts returns queued message bodies for the pinned queue strip.
func (q *Queue) Texts() []string {
	if q == nil || len(q.Items) == 0 {
		return nil
	}
	out := make([]string, len(q.Items))
	for i, m := range q.Items {
		out[i] = m.Text
	}
	return out
}

// Dequeue removes and returns the head message. It fails while editing.
func (q *Queue) Dequeue() (string, bool) {
	if q.Editing || len(q.Items) == 0 {
		return "", false
	}
	head := q.Items[0]
	q.Items = q.Items[1:]
	return head.Text, true
}

// PopLast removes and returns the most recently enqueued message.
func (q *Queue) PopLast() (string, bool) {
	if len(q.Items) == 0 {
		return "", false
	}
	last := q.Items[len(q.Items)-1]
	q.Items = q.Items[:len(q.Items)-1]
	if q.Editing && q.EditIndex >= len(q.Items) {
		q.Editing = false
		q.EditIndex = 0
		q.EditOriginal = ""
	}
	return last.Text, true
}

// RemoveAt deletes the message at index and returns its text.
func (q *Queue) RemoveAt(i int) (string, bool) {
	if i < 0 || i >= len(q.Items) {
		return "", false
	}
	text := q.Items[i].Text
	q.Items = append(q.Items[:i], q.Items[i+1:]...)
	if q.Editing {
		switch {
		case i == q.EditIndex:
			q.Editing = false
			q.EditIndex = 0
			q.EditOriginal = ""
		case i < q.EditIndex:
			q.EditIndex--
		}
	}
	return text, true
}

// BeginEditAt starts an edit session for the message at i (composer).
// The slot stays in the queue so the panel keeps position and layout.
func (q *Queue) BeginEditAt(i int) (string, bool) {
	if q.Editing {
		q.CancelEdit()
	}
	if i < 0 || i >= len(q.Items) {
		return "", false
	}
	text := q.Items[i].Text
	q.Editing = true
	q.EditIndex = i
	q.EditOriginal = text
	return text, true
}

// BeginEditLast starts an edit session for the most recently enqueued message.
func (q *Queue) BeginEditLast() (string, bool) {
	if len(q.Items) == 0 {
		return "", false
	}
	return q.BeginEditAt(len(q.Items) - 1)
}

// BeginEditOrphan starts an edit session for text that is no longer in the queue
// (stale panel index). A slot is appended so the panel keeps a visible row.
func (q *Queue) BeginEditOrphan(text string) bool {
	text = strings.TrimSpace(text)
	if text == "" {
		return false
	}
	if q.Editing {
		q.CancelEdit()
	}
	if q.Occupied() >= MaxSendQueue {
		return false
	}
	q.Items = append(q.Items, QueuedMessage{Text: text})
	q.Editing = true
	q.EditIndex = len(q.Items) - 1
	q.EditOriginal = text
	return true
}

// CommitEdit writes text in place at the edit index and ends the edit session.
// Empty text cancels and keeps the original message.
func (q *Queue) CommitEdit(text string) bool {
	if !q.Editing {
		return false
	}
	text = strings.TrimSpace(text)
	if text == "" {
		q.CancelEdit()
		return true
	}
	if q.EditIndex >= 0 && q.EditIndex < len(q.Items) {
		q.Items[q.EditIndex].Text = text
	}
	q.Editing = false
	q.EditIndex = 0
	q.EditOriginal = ""
	return true
}

// CancelEdit ends editing and leaves the original text in its slot.
func (q *Queue) CancelEdit() {
	if !q.Editing {
		return
	}
	if q.EditIndex >= 0 && q.EditIndex < len(q.Items) && q.EditOriginal != "" {
		q.Items[q.EditIndex].Text = q.EditOriginal
	}
	q.Editing = false
	q.EditIndex = 0
	q.EditOriginal = ""
}
