package proj

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/daniilperestoronin/ulmi/internal/llm"
	"github.com/daniilperestoronin/ulmi/internal/permission"
	"github.com/daniilperestoronin/ulmi/internal/slash"
	todotool "github.com/daniilperestoronin/ulmi/internal/tool/tools/todo"
)

// TaskParams mirrors the task tool JSON schema for label formatting.
type TaskParams struct {
	Prompt      string `json:"prompt"`
	Description string `json:"description"`
	Agent       string `json:"agent"`
	Background  bool   `json:"background"`
	Wait        bool   `json:"wait"`
	Worktree    bool   `json:"worktree"`
	Grade       bool   `json:"grade"`
}

// ParseTaskParams extracts task-tool arguments from JSON.
func ParseTaskParams(raw json.RawMessage) TaskParams {
	var p TaskParams
	_ = json.Unmarshal(raw, &p)
	return p
}

// ApplyTaskDefaults sets background by default; wait forces foreground.
func ApplyTaskDefaults(p *TaskParams) {
	if p == nil {
		return
	}
	if p.Wait {
		p.Background = false
		return
	}
	p.Background = true
}

// IsBackgroundTaskStart reports whether a task-tool result is only the
// background-start acknowledgement (not a final answer).
func IsBackgroundTaskStart(output string) bool {
	return strings.HasPrefix(strings.TrimSpace(output), "Background sub-agent started")
}

// ParseBackgroundJobID extracts the job id from a background-start ack.
// Example: "Background sub-agent started (id: abc-123, agent: explore)".
func ParseBackgroundJobID(output string) (string, bool) {
	const marker = "(id: "
	s := strings.TrimSpace(output)
	i := strings.Index(s, marker)
	if i < 0 {
		return "", false
	}
	rest := s[i+len(marker):]
	end := strings.IndexAny(rest, ",)")
	if end <= 0 {
		return "", false
	}
	id := strings.TrimSpace(rest[:end])
	if id == "" {
		return "", false
	}
	return id, true
}

// FormatTaskToolLabel returns a rich one-line task invocation label.
func FormatTaskToolLabel(call llm.ToolCall) string {
	p := ParseTaskParams(json.RawMessage(call.Arguments))
	ApplyTaskDefaults(&p)

	agent := p.Agent
	if agent == "" {
		agent = "general"
	}
	desc := strings.TrimSpace(p.Description)
	if desc == "" {
		desc = TruncateTaskPrompt(p.Prompt, 48)
	}

	var flags []string
	switch {
	case p.Wait:
		flags = append(flags, "wait")
	case p.Background:
		flags = append(flags, "bg")
	}
	if p.Grade {
		flags = append(flags, "grade")
	}
	if p.Worktree {
		flags = append(flags, "worktree")
	}

	label := fmt.Sprintf("⚒ task %s · %s", agent, desc)
	if len(flags) > 0 {
		label += " (" + strings.Join(flags, ", ") + ")"
	}
	return label
}

// TruncateTaskPrompt shortens a task prompt for the invocation label.
func TruncateTaskPrompt(s string, limit int) string {
	s = strings.Join(strings.Fields(s), " ")
	if len(s) <= limit {
		return s
	}
	return s[:limit] + "…"
}

// BuildToolInvokeLabels returns chat labels for a batch of tool calls.
// Multiple task invocations collapse into one summary line.
func BuildToolInvokeLabels(calls []llm.ToolCall) []string {
	if len(calls) == 0 {
		return nil
	}

	var taskCalls []llm.ToolCall
	var other []llm.ToolCall
	for _, c := range calls {
		if c.Name == "task" {
			taskCalls = append(taskCalls, c)
		} else {
			other = append(other, c)
		}
	}

	var labels []string
	switch len(taskCalls) {
	case 0:
	case 1:
		labels = append(labels, FormatTaskToolLabel(taskCalls[0]))
	default:
		labels = append(labels, FormatCollapsedTaskSummary(taskCalls))
	}
	for _, c := range other {
		labels = append(labels, FormatToolCallLabel(c))
	}
	return labels
}

// FormatCollapsedTaskSummary is one chat line for several concurrent task calls.
func FormatCollapsedTaskSummary(calls []llm.ToolCall) string {
	agents := make([]string, 0, len(calls))
	seen := make(map[string]struct{}, len(calls))
	for _, c := range calls {
		p := ParseTaskParams(json.RawMessage(c.Arguments))
		agent := p.Agent
		if agent == "" {
			agent = "general"
		}
		if _, ok := seen[agent]; ok {
			continue
		}
		seen[agent] = struct{}{}
		agents = append(agents, agent)
	}
	return fmt.Sprintf("▶ %d sub-agents · %s → /tasks", len(calls), strings.Join(agents, ", "))
}

// AgentBusy reports whether the parent agent is generating or running tools.
func AgentBusy(streaming, toolRunning, toolRunningSoft bool) bool {
	return streaming || toolRunning || toolRunningSoft
}

// ShouldQueueUserMessage reports whether a non-slash user message should be
// queued instead of sent immediately.
func ShouldQueueUserMessage(streaming, toolRunning, toolRunningSoft bool) bool {
	return AgentBusy(streaming, toolRunning, toolRunningSoft)
}

// IsBusySafeSlash reports whether text is a slash command that may run while
// the parent agent is streaming or executing tools (e.g. /tasks monitoring).
func IsBusySafeSlash(text string, reg *slash.Registry) bool {
	if reg == nil {
		return false
	}
	cmd, _, ok := reg.ParseWithArgs(text)
	if !ok {
		cmd, ok = reg.Parse(text)
	}
	if !ok {
		return false
	}
	switch cmd.Action {
	case slash.ActionTasks, slash.ActionPs, slash.ActionHelp, slash.ActionDetails,
		slash.ActionStatus, slash.ActionContext, slash.ActionUsage,
		slash.ActionCopy:
		return true
	default:
		return false
	}
}

// MultiFileEntry is one file from a "==> path <==" delimited tool result.
type MultiFileEntry struct {
	Path    string
	Content string
}

// SplitMultiFileOutput splits output delimited by "==> path <==" markers
// into individual file entries.
func SplitMultiFileOutput(output string) []MultiFileEntry {
	const marker = "==> "
	const suffix = " <=="

	if !strings.Contains(output, marker) {
		return nil
	}

	var entries []MultiFileEntry
	var current *MultiFileEntry
	for _, line := range strings.Split(output, "\n") {
		if strings.HasPrefix(line, marker) && strings.HasSuffix(line, suffix) {
			path := line[len(marker) : len(line)-len(suffix)]
			if current != nil {
				current.Content = strings.TrimRight(current.Content, "\n")
				entries = append(entries, *current)
			}
			current = &MultiFileEntry{Path: path}
			continue
		}
		if current != nil {
			current.Content += line + "\n"
		}
	}
	if current != nil {
		current.Content = strings.TrimRight(current.Content, "\n")
		entries = append(entries, *current)
	}
	return entries
}

// ExtractSubject is the permission-subject line for a tool invocation label.
func ExtractSubject(toolName string, params json.RawMessage) string {
	return permission.ExtractSubject(toolName, params)
}

// ParseReadPaths extracts file paths from read-tool arguments (path or paths).
func ParseReadPaths(params json.RawMessage) []string {
	var p map[string]json.RawMessage
	if err := json.Unmarshal(params, &p); err != nil {
		return nil
	}
	if raw, ok := p["path"]; ok {
		var s string
		if err := json.Unmarshal(raw, &s); err == nil && s != "" {
			return []string{s}
		}
	}
	if raw, ok := p["paths"]; ok {
		return ParseReadPathsArray(raw)
	}
	return nil
}

// ParseReadPathsArray extracts paths from a read-tool "paths" JSON array.
func ParseReadPathsArray(raw json.RawMessage) []string {
	var items []struct {
		Path string `json:"path"`
	}
	if err := json.Unmarshal(raw, &items); err != nil {
		return nil
	}
	paths := make([]string, 0, len(items))
	for _, it := range items {
		if it.Path != "" {
			paths = append(paths, it.Path)
		}
	}
	return paths
}

// FormatToolCallLabel returns a clean one-line invocation label such as
// "⚒ read app.py" instead of the raw JSON arguments.
// For multi-file reads it lists each path on a separate line.
func FormatToolCallLabel(call llm.ToolCall) string {
	if call.Name == "task" {
		return FormatTaskToolLabel(call)
	}
	if paths := ParseReadPaths(json.RawMessage(call.Arguments)); len(paths) > 1 {
		var sb strings.Builder
		fmt.Fprintf(&sb, "⚒ %s %d files", call.Name, len(paths))
		for _, p := range paths {
			fmt.Fprintf(&sb, "\n   • %s", p)
		}
		return sb.String()
	}
	if call.Name == "todo_write" {
		if items, err := todotool.ParseWriteArgs(json.RawMessage(call.Arguments)); err == nil {
			return fmt.Sprintf("⚒ %s %d items", call.Name, len(TodoItemsFromTool(items)))
		}
	}
	subject := ExtractSubject(call.Name, json.RawMessage(call.Arguments))
	if subject == "" {
		return fmt.Sprintf("⚒ %s", call.Name)
	}
	return fmt.Sprintf("⚒ %s %s", call.Name, subject)
}
