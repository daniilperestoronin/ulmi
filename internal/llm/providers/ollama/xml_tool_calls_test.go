package ollama

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestParseXMLToolCalls_SingleFunction(t *testing.T) {
	content := `<function=ls>
<parameter=path>
.
</parameter>
</function>
</tool_call>`

	calls, clean := parseXMLToolCalls(content)
	if len(calls) != 1 {
		t.Fatalf("calls: want 1, got %d", len(calls))
	}
	if calls[0].Name != "ls" {
		t.Errorf("name: want %q, got %q", "ls", calls[0].Name)
	}

	var args map[string]string
	if err := json.Unmarshal([]byte(calls[0].Arguments), &args); err != nil {
		t.Fatalf("arguments JSON: %v", err)
	}
	if args["path"] != "." {
		t.Errorf("path: want %q, got %q", ".", args["path"])
	}
	if clean != "" {
		t.Errorf("clean content: want empty, got %q", clean)
	}
}

func TestParseXMLToolCalls_WithPreamble(t *testing.T) {
	content := "Сначала посмотрю содержимое директории.\n\n<function=ls>\n<parameter=path>\n.\n</parameter>\n</function>\n</tool_call>"

	calls, clean := parseXMLToolCalls(content)
	if len(calls) != 1 {
		t.Fatalf("calls: want 1, got %d", len(calls))
	}
	if calls[0].Name != "ls" {
		t.Errorf("name: want %q, got %q", "ls", calls[0].Name)
	}
	wantClean := "Сначала посмотрю содержимое директории."
	if clean != wantClean {
		t.Errorf("clean: want %q, got %q", wantClean, clean)
	}
}

func TestParseXMLToolCalls_MultipleParams(t *testing.T) {
	content := `<function=write>
<parameter=path>/tmp/x.txt</parameter>
<parameter=content>hello</parameter>
</function>`

	calls, _ := parseXMLToolCalls(content)
	if len(calls) != 1 {
		t.Fatalf("calls: want 1, got %d", len(calls))
	}
	if calls[0].Name != "write" {
		t.Errorf("name: want %q, got %q", "write", calls[0].Name)
	}

	var args map[string]string
	if err := json.Unmarshal([]byte(calls[0].Arguments), &args); err != nil {
		t.Fatalf("arguments JSON: %v", err)
	}
	if args["path"] != "/tmp/x.txt" {
		t.Errorf("path: want %q, got %q", "/tmp/x.txt", args["path"])
	}
	if args["content"] != "hello" {
		t.Errorf("content: want %q, got %q", "hello", args["content"])
	}
}

func TestParseXMLToolCalls_MultipleFunctions(t *testing.T) {
	content := `<function=ls>
<parameter=path>.</parameter>
</function>
<function=read>
<parameter=path>main.go</parameter>
</function>`

	calls, _ := parseXMLToolCalls(content)
	if len(calls) != 2 {
		t.Fatalf("calls: want 2, got %d", len(calls))
	}
	if calls[0].Name != "ls" || calls[1].Name != "read" {
		t.Errorf("names: got %q, %q", calls[0].Name, calls[1].Name)
	}
}

func TestParseXMLToolCalls_NoMatch(t *testing.T) {
	content := "Just a normal response without tools."
	calls, clean := parseXMLToolCalls(content)
	if len(calls) != 0 {
		t.Fatalf("calls: want 0, got %d", len(calls))
	}
	if clean != content {
		t.Errorf("clean should equal input unchanged")
	}
}

func TestParseXMLToolCalls_ToolCallWrapper(t *testing.T) {
	content := `<tool_call>
<function=read>
<parameter=path>server.py</parameter>
</function>
</tool_call>`

	calls, _ := parseXMLToolCalls(content)
	if len(calls) != 1 {
		t.Fatalf("calls: want 1, got %d", len(calls))
	}
	if calls[0].Name != "read" {
		t.Errorf("name: want %q, got %q", "read", calls[0].Name)
	}
}

func TestCoerceXMLParamValue(t *testing.T) {
	tests := []struct {
		in   string
		want any
	}{
		{"true", true},
		{"True", true},
		{"false", false},
		{"FALSE", false},
		{"explore", "explore"},
		{"false alarm", "false alarm"},
	}
	for _, tc := range tests {
		t.Run(tc.in, func(t *testing.T) {
			got := coerceXMLParamValue(tc.in)
			if got != tc.want {
				t.Errorf("coerceXMLParamValue(%q): want %#v, got %#v", tc.in, tc.want, got)
			}
		})
	}
}

func TestNormalizeToolName(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{"task", "task"},
		{"task=task", "task"},
		{"function=task", "task"},
		{"tool=read", "read"},
		{"name=grep", "grep"},
		{"  task=task  ", "task"},
		{"agent=explore", "agent=explore"}, // not a duplicated/XML wrapper form
		{"", ""},
	}
	for _, tc := range tests {
		t.Run(tc.in, func(t *testing.T) {
			got := normalizeToolName(tc.in)
			if got != tc.want {
				t.Errorf("normalizeToolName(%q): want %q, got %q", tc.in, tc.want, got)
			}
		})
	}
}

func TestParseXMLToolCalls_DuplicatedName(t *testing.T) {
	content := `<function=task=task>
<parameter=prompt>explore repo</parameter>
<parameter=agent>explore</parameter>
</function>`

	calls, _ := parseXMLToolCalls(content)
	if len(calls) != 1 {
		t.Fatalf("calls: want 1, got %d", len(calls))
	}
	if calls[0].Name != "task" {
		t.Errorf("name: want %q, got %q", "task", calls[0].Name)
	}
}

func TestParseXMLToolCalls_BooleanCoercion(t *testing.T) {
	content := `<function=task>
<parameter=prompt>read README</parameter>
<parameter=background>false</parameter>
<parameter=agent>explore</parameter>
</function>`

	calls, _ := parseXMLToolCalls(content)
	if len(calls) != 1 {
		t.Fatalf("calls: want 1, got %d", len(calls))
	}
	if calls[0].Name != "task" {
		t.Errorf("name: want %q, got %q", "task", calls[0].Name)
	}

	var args struct {
		Prompt     string `json:"prompt"`
		Background bool   `json:"background"`
		Agent      string `json:"agent"`
	}
	if err := json.Unmarshal([]byte(calls[0].Arguments), &args); err != nil {
		t.Fatalf("arguments JSON: %v", err)
	}
	if args.Prompt != "read README" {
		t.Errorf("prompt: want %q, got %q", "read README", args.Prompt)
	}
	if args.Background {
		t.Errorf("background: want false, got true")
	}
	if args.Agent != "explore" {
		t.Errorf("agent: want %q, got %q", "explore", args.Agent)
	}
}

func TestStripXMLToolBlocks(t *testing.T) {
	content := "Intro text\n\n<function=ls>\n<parameter=path>.</parameter>\n</function>"
	got := stripXMLToolBlocks(content)
	want := "Intro text"
	if got != want {
		t.Errorf("strip: want %q, got %q", want, got)
	}
}

func TestMergeToolCalls_StripsXMLWhenStructuredPresent(t *testing.T) {
	// Models often echo the XML template even when Ollama also returns
	// structured tool_calls. Visible content must still be cleaned.
	content := "I'll explore next.\n\n<function=task>\n<parameter=prompt>\nAnalyze the Python files.\n</parameter>\n<parameter=agent>\nexplore\n</parameter>\n</function>"
	structured := []ollamaToolCall{{
		Function: ollamaToolCallFn{
			Name:      "task",
			Arguments: json.RawMessage(`{"prompt":"Analyze the Python files.","agent":"explore"}`),
		},
	}}

	calls, clean := mergeToolCalls(structured, content)
	if len(calls) != 1 {
		t.Fatalf("calls: want 1, got %d", len(calls))
	}
	if calls[0].Name != "task" {
		t.Errorf("name: want %q, got %q", "task", calls[0].Name)
	}
	wantClean := "I'll explore next."
	if clean != wantClean {
		t.Errorf("clean: want %q, got %q", wantClean, clean)
	}
	if strings.Contains(clean, "<function=") || strings.Contains(clean, "<parameter=") {
		t.Errorf("clean still contains XML markup: %q", clean)
	}
}
