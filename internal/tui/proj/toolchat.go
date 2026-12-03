package proj

import (
	"encoding/json"
	"fmt"

	"github.com/daniilperestoronin/ulmi/internal/llm"
	"github.com/daniilperestoronin/ulmi/internal/tool"
	"github.com/daniilperestoronin/ulmi/internal/tui/sess"
	tuichat "github.com/daniilperestoronin/ulmi/internal/tui/ui/chat"
)

// BuildCallArgs indexes tool call arguments by call ID.
func BuildCallArgs(calls []llm.ToolCall) map[string]string {
	m := make(map[string]string, len(calls))
	for _, c := range calls {
		m[c.ID] = c.Arguments
	}
	return m
}

// ToolChatPaint is chat lines (or a job bind) for one tool result.
type ToolChatPaint struct {
	Lines     []string
	BindJobID string
}

// ToolChatLines formats a tool result for the transcript.
func ToolChatLines(r tool.Result, prefix, rawArgs string) ToolChatPaint {
	switch {
	case r.ToolName == "read" && !r.IsError:
		return ToolChatPaint{Lines: FormatReadMessages(prefix, r.Output, rawArgs)}
	case r.ToolName == "todo_write" && !r.IsError:
		return ToolChatPaint{Lines: FormatTodoWriteMessages(prefix, rawArgs)}
	case r.ToolName == "todo_read" && !r.IsError:
		return ToolChatPaint{Lines: FormatTodoReadMessages(prefix, r.Output)}
	case r.ToolName == "task" && !r.IsError && IsBackgroundTaskStart(r.Output):
		id, ok := ParseBackgroundJobID(r.Output)
		if ok {
			return ToolChatPaint{BindJobID: id}
		}
	}
	subject := ExtractSubject(r.ToolName, json.RawMessage(rawArgs))
	if subject != "" {
		return ToolChatPaint{Lines: []string{fmt.Sprintf("%s %s: %s\n%s", prefix, r.ToolName, subject, r.Output)}}
	}
	return ToolChatPaint{Lines: []string{fmt.Sprintf("%s %s:\n%s", prefix, r.ToolName, r.Output)}}
}

// ResultPrefix is the transcript glyph for a tool result.
func ResultPrefix(isError bool) string {
	if isError {
		return "⚠"
	}
	return "✓"
}

// ToolHistoryMessage is the LLM history row for one tool result.
func ToolHistoryMessage(r tool.Result) llm.Message {
	return llm.Message{
		Role:       llm.RoleTool,
		Content:    tool.LimitResultForModel(r.ToolName, r.Output, r.IsError),
		ToolCallID: r.CallID,
	}
}

// PaintToolResult paints one tool result onto chat (or binds a background job).
func PaintToolResult(chat *tuichat.ChatModel, r tool.Result, prefix, rawArgs string) {
	if chat == nil {
		return
	}
	paint := ToolChatLines(r, prefix, rawArgs)
	if paint.BindJobID != "" {
		chat.BindSubagentJob(paint.BindJobID)
		return
	}
	for _, line := range paint.Lines {
		chat.AddMessage("tool", line)
	}
}

// FoldToolResults paints tool results and appends history. skillUpdated is true
// when a skill tool succeeded.
func FoldToolResults(chat *tuichat.ChatModel, runtime *sess.Runtime, results []tool.Result, callArgs map[string]string) (skillUpdated bool) {
	for _, r := range results {
		if r.ToolName == "skill" && !r.IsError {
			skillUpdated = true
		}
		PaintToolResult(chat, r, ResultPrefix(r.IsError), callArgs[r.CallID])
		if runtime != nil {
			runtime.Append(ToolHistoryMessage(r))
		}
	}
	return skillUpdated
}
