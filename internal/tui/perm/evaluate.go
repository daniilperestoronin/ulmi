package perm

import (
	"encoding/json"
	"strings"

	"github.com/daniilperestoronin/ulmi/internal/llm"
	"github.com/daniilperestoronin/ulmi/internal/permission"
)

// Evaluate pre-screens a tool call against the live permission evaluator.
func (p *State) Evaluate(call llm.ToolCall) (permission.Level, string) {
	if p == nil || p.Eval == nil {
		return permission.Allow, ""
	}
	if paths := ParseReadPaths(json.RawMessage(call.Arguments)); len(paths) > 0 {
		subject := FormatPathsSubject(paths)
		level := permission.Allow
		for _, pth := range paths {
			l := p.Eval.Evaluate(call.Name, pth)
			if l == permission.Deny {
				return permission.Deny, subject
			}
			if l == permission.Ask {
				level = permission.Ask
			}
		}
		return level, subject
	}
	subject := permission.ExtractSubject(call.Name, json.RawMessage(call.Arguments))
	return p.Eval.Evaluate(call.Name, subject), subject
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
		return parseReadPathsArray(raw)
	}
	return nil
}

func parseReadPathsArray(raw json.RawMessage) []string {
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

// FormatPathsSubject builds a display label for one or more file paths.
// Multiple paths are shown as a bullet list, one path per line.
func FormatPathsSubject(paths []string) string {
	if len(paths) == 0 {
		return ""
	}
	if len(paths) == 1 {
		return paths[0]
	}
	var b strings.Builder
	for _, p := range paths {
		b.WriteString("- ")
		b.WriteString(p)
		b.WriteByte('\n')
	}
	return strings.TrimRight(b.String(), "\n")
}
