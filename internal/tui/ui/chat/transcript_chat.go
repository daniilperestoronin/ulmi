package chat

import (
	"strings"
)

// TranscriptEntry is one append-only line used to rebuild Session-view chat
// cards. Kind values match views.TaskTranscriptKind strings.
type TranscriptEntry struct {
	Kind    string
	Text    string
	Body    string
	IsError bool
}

// JobChat is the Session-view fields needed to rebuild chat messages.
type JobChat struct {
	Prompt     string
	Status     string
	Result     string
	Error      string
	Transcript []TranscriptEntry
}

const (
	transcriptProgress   = "progress"
	transcriptUser       = "user"
	transcriptAssistant  = "assistant"
	transcriptToolInvoke = "tool_invoke"
	transcriptToolResult = "tool_result"
)

// TranscriptToChatMsgs maps a sub-agent transcript into main-chat message cards.
// Tool invoke/result lines become Role "tool" so ChatModel renders the same
// cards as the parent session. Progress lines are kept as compact tool rows.
func TranscriptToChatMsgs(entries []TranscriptEntry) []ChatMsg {
	if len(entries) == 0 {
		return nil
	}
	out := make([]ChatMsg, 0, len(entries))
	for _, e := range entries {
		if msg, ok := transcriptEntryToChatMsg(e); ok {
			out = append(out, msg)
		}
	}
	return out
}

// JobTranscriptToChatMsgs builds chat messages for a job, appending terminal
// Result/Error when they are not already present as the last assistant text.
func JobTranscriptToChatMsgs(j JobChat) []ChatMsg {
	msgs := TranscriptToChatMsgs(j.Transcript)
	if j.Prompt != "" && !hasUserPrompt(msgs, j.Prompt) {
		msgs = append([]ChatMsg{{Role: "user", Content: j.Prompt}}, msgs...)
	}
	if j.Status == liveRunning || j.Status == livePending {
		return msgs
	}
	lastAssistant := lastRoleContent(msgs, "assistant")
	if j.Result != "" && strings.TrimSpace(j.Result) != strings.TrimSpace(lastAssistant) {
		msgs = append(msgs, ChatMsg{Role: "assistant", Content: j.Result})
	}
	if j.Error != "" {
		msgs = append(msgs, ChatMsg{Role: "tool", Content: "⚠ " + j.Error})
	}
	return msgs
}

func transcriptEntryToChatMsg(e TranscriptEntry) (ChatMsg, bool) {
	text := strings.TrimSpace(e.Text)
	switch e.Kind {
	case transcriptUser:
		if text == "" {
			return ChatMsg{}, false
		}
		return ChatMsg{Role: "user", Content: e.Text}, true
	case transcriptAssistant:
		if text == "" {
			return ChatMsg{}, false
		}
		return ChatMsg{Role: "assistant", Content: e.Text}, true
	case transcriptToolInvoke:
		if text == "" {
			return ChatMsg{}, false
		}
		return ChatMsg{Role: "tool", Content: "⚒ " + e.Text}, true
	case transcriptToolResult:
		if text == "" && e.Body == "" {
			return ChatMsg{}, false
		}
		return ChatMsg{Role: "tool", Content: formatTaskToolResultChatContent(e)}, true
	case transcriptProgress:
		if text == "" {
			return ChatMsg{}, false
		}
		return ChatMsg{Role: "tool", Content: "… " + e.Text}, true
	default:
		if text == "" {
			return ChatMsg{}, false
		}
		return ChatMsg{Role: "assistant", Content: e.Text}, true
	}
}

func formatTaskToolResultChatContent(e TranscriptEntry) string {
	header := e.Text
	if header == "" {
		prefix := "✓"
		if e.IsError {
			prefix = "⚠"
		}
		header = prefix + " tool"
	}
	if e.Body == "" {
		return header
	}
	return header + ":\n" + e.Body
}

func hasUserPrompt(msgs []ChatMsg, prompt string) bool {
	want := strings.TrimSpace(prompt)
	for _, m := range msgs {
		if m.Role == "user" && strings.TrimSpace(m.Content) == want {
			return true
		}
	}
	return false
}

func lastRoleContent(msgs []ChatMsg, role string) string {
	for i := len(msgs) - 1; i >= 0; i-- {
		if msgs[i].Role == role {
			return msgs[i].Content
		}
	}
	return ""
}
