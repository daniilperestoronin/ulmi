package ollama

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"github.com/daniilperestoronin/ulmi/internal/llm"
)

var (
	xmlFunctionRe = regexp.MustCompile(`(?s)<function=([^>\s]+)>(.*?)(?:</function>|</tool_call>)`)
	xmlParamRe    = regexp.MustCompile(`(?s)<parameter=([^>\s]+)>\s*(.*?)\s*</parameter>`)
)

// parseXMLToolCalls extracts qwen3-coder XML tool invocations embedded in
// plain-text content. Returns parsed calls and content with XML blocks removed.
// When no XML tool calls are found, cleanContent equals content unchanged.
func parseXMLToolCalls(content string) ([]llm.ToolCall, string) {
	if !strings.Contains(content, "<function=") {
		return nil, content
	}

	matches := xmlFunctionRe.FindAllStringSubmatch(content, -1)
	if len(matches) == 0 {
		return nil, content
	}

	calls := make([]llm.ToolCall, 0, len(matches))
	for i, m := range matches {
		name := normalizeToolName(m[1])
		if name == "" {
			continue
		}

		args := make(map[string]any)
		for _, pm := range xmlParamRe.FindAllStringSubmatch(m[2], -1) {
			key := strings.TrimSpace(pm[1])
			if key == "" {
				continue
			}
			args[key] = coerceXMLParamValue(strings.TrimSpace(pm[2]))
		}

		argJSON, err := json.Marshal(args)
		if err != nil {
			continue
		}

		calls = append(calls, llm.ToolCall{
			ID:        fmt.Sprintf("call_xml_%d", i),
			Name:      name,
			Arguments: string(argJSON),
		})
	}

	if len(calls) == 0 {
		return nil, content
	}

	return calls, stripXMLToolBlocks(content)
}

// normalizeToolName repairs qwen/Ollama tool-name leakage from the XML
// template `<function=name>`. Models sometimes emit the structured name as
// "task=task" or "function=task" instead of "task".
func normalizeToolName(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return name
	}
	before, after, ok := strings.Cut(name, "=")
	if !ok {
		return name
	}
	before = strings.TrimSpace(before)
	after = strings.TrimSpace(after)
	if after == "" {
		return name
	}
	switch before {
	case after:
		return after
	case "function", "tool", "name":
		return after
	default:
		return name
	}
}

// coerceXMLParamValue maps XML parameter text to the closest JSON type.
// qwen2-coder emits all values as plain text; boolean tool params must be
// real JSON booleans so downstream json.Unmarshal into bool fields succeeds.
func coerceXMLParamValue(s string) any {
	switch strings.ToLower(s) {
	case "true":
		return true
	case "false":
		return false
	default:
		return s
	}
}

// stripXMLToolBlocks removes qwen3-coder XML tool-call markup from content,
// keeping any assistant prose that precedes the first tool block.
func stripXMLToolBlocks(content string) string {
	idx := strings.Index(content, "<tool_call>")
	if idx == -1 {
		idx = strings.Index(content, "<function=")
	}
	if idx == -1 {
		return content
	}
	return strings.TrimSpace(content[:idx])
}

// mergeToolCalls prefers structured API tool_calls; falls back to XML parsing
// of plain-text content when the model emits qwen3-coder XML instead.
//
// qwen/Ollama often emit BOTH: native tool_calls and the same invocation as
// `<function=…>` markup in message content. Prefer structured calls, but always
// strip XML tool blocks from visible content so they do not leak into the TUI.
func mergeToolCalls(structured []ollamaToolCall, content string) ([]llm.ToolCall, string) {
	if len(structured) > 0 {
		return convertToolCalls(structured), stripXMLToolBlocks(content)
	}
	calls, clean := parseXMLToolCalls(content)
	return calls, clean
}
