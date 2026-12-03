package proj

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/daniilperestoronin/ulmi/internal/llm"
	"github.com/daniilperestoronin/ulmi/internal/mention"
	"github.com/daniilperestoronin/ulmi/internal/session"
	"github.com/daniilperestoronin/ulmi/internal/tui/sess"
	"github.com/daniilperestoronin/ulmi/internal/tui/shell"
	tuichat "github.com/daniilperestoronin/ulmi/internal/tui/ui/chat"
)

// RebuildChatFromHistory repopulates the chat view from persisted LLM history.
// The chat display format differs from the stored history: user @-mentions and
// shell commands are stored with extra context for the model but shown in a
// compact form; tool invocations and results are stored as separate history
// entries but rendered as styled tool cards in the chat.
func RebuildChatFromHistory(chat *tuichat.ChatModel, messages []llm.Message) {
	callByID := make(map[string]llm.ToolCall)

	for _, m := range messages {
		switch m.Role {
		case llm.RoleSystem:
			continue
		case llm.RoleUser:
			AppendUserHistoryMessage(chat, m.Content)
		case llm.RoleAssistant:
			if m.Content != "" {
				chat.AddMessage("assistant", m.Content)
			}
			for _, tc := range m.ToolCalls {
				callByID[tc.ID] = tc
				chat.AddMessage("tool", FormatToolCallLabel(tc))
			}
		case llm.RoleTool:
			tc, ok := callByID[m.ToolCallID]
			if !ok {
				prefix := ToolResultPrefix(m.Content)
				chat.AddMessage("tool", fmt.Sprintf("%s tool:\n%s", prefix, m.Content))
				continue
			}
			for _, msg := range FormatToolResultMessages(tc, m.Content) {
				chat.AddMessage("tool", msg)
			}
		}
	}
}

// ApplyTurnUsage paints persisted turn cost footers onto the chat transcript.
func ApplyTurnUsage(chat *tuichat.ChatModel, turns []session.TurnRecord) {
	if chat == nil || len(turns) == 0 {
		return
	}
	chat.ApplyTurnUsageLines(sess.TurnUsageLines(turns))
}

// RebuildLoadedChat clears and repopulates chat from a persisted session.
func RebuildLoadedChat(chat *tuichat.ChatModel, loaded *session.Session) {
	if chat == nil || loaded == nil {
		return
	}
	chat.Clear()
	RebuildChatFromHistory(chat, loaded.Messages)
	ApplyTurnUsage(chat, loaded.Turns)
}

// AppendUserHistoryMessage adds a stored user turn to chat in compact form.
func AppendUserHistoryMessage(chat *tuichat.ChatModel, stored string) {
	if entry, ok := shell.ParseHistoryEntry(stored); ok {
		chat.AddMessage("user", "! "+entry.Command)
		prefix := "✓"
		if entry.IsError {
			prefix = "⚠"
		}
		output := strings.TrimRight(entry.Output, "\n")
		chat.AddMessage("tool", fmt.Sprintf("%s bash: %s\n%s", prefix, entry.Command, output))
		return
	}

	text := mention.DisplayUserContent(stored)
	if text == "" {
		return
	}
	chat.AddMessage("user", text)
}

// ToolResultPrefix is the chat marker for a tool result (ok vs error).
func ToolResultPrefix(output string) string {
	if output == "permission denied" || strings.HasPrefix(output, "error:") {
		return "⚠"
	}
	return "✓"
}

// FormatToolResultMessages maps a stored tool result onto chat cards.
func FormatToolResultMessages(call llm.ToolCall, output string) []string {
	prefix := ToolResultPrefix(output)
	rawArgs := call.Arguments

	if call.Name == "read" && prefix == "✓" {
		return FormatReadResultMessages(prefix, output, rawArgs)
	}
	if call.Name == "todo_write" && prefix == "✓" {
		return FormatTodoWriteMessages(prefix, rawArgs)
	}
	if call.Name == "todo_read" && prefix == "✓" {
		return FormatTodoReadMessages(prefix, output)
	}
	if call.Name == "task" && prefix == "✓" && IsBackgroundTaskStart(output) {
		return nil
	}

	subject := ExtractSubject(call.Name, json.RawMessage(rawArgs))
	if subject != "" {
		return []string{fmt.Sprintf("%s %s: %s\n%s", prefix, call.Name, subject, output)}
	}
	return []string{fmt.Sprintf("%s %s:\n%s", prefix, call.Name, output)}
}

// FormatReadResultMessages splits multi-file read output into chat cards.
func FormatReadResultMessages(prefix, output, rawArgs string) []string {
	files := SplitMultiFileOutput(output)
	if len(files) <= 1 {
		subject := ExtractSubject("read", json.RawMessage(rawArgs))
		if subject != "" {
			return []string{fmt.Sprintf("%s read: %s\n%s", prefix, subject, output)}
		}
		return []string{fmt.Sprintf("%s read:\n%s", prefix, output)}
	}
	msgs := make([]string, 0, len(files))
	for _, f := range files {
		msgs = append(msgs, fmt.Sprintf("%s read: %s\n%s", prefix, f.Path, f.Content))
	}
	return msgs
}
