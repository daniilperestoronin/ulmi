package tool_test

import (
	"encoding/json"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/tool"
)

func TestNormalizeArgs_FillsCanonicalFromAlias(t *testing.T) {
	raw := json.RawMessage(`{"filename":"app.py","filecontent":"print(1)"}`)
	got := tool.NormalizeArgs(raw, map[string][]string{
		"path":    {"filename", "file", "file_path"},
		"content": {"filecontent", "text", "body"},
	})
	var m map[string]string
	if err := json.Unmarshal(got, &m); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if m["path"] != "app.py" {
		t.Fatalf("path: got %q, want app.py", m["path"])
	}
	if m["content"] != "print(1)" {
		t.Fatalf("content: got %q, want print(1)", m["content"])
	}
}

func TestNormalizeArgs_KeepsCanonical(t *testing.T) {
	raw := json.RawMessage(`{"path":"a.py","filename":"b.py","content":"x"}`)
	got := tool.NormalizeArgs(raw, map[string][]string{
		"path": {"filename"},
	})
	var m map[string]string
	if err := json.Unmarshal(got, &m); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if m["path"] != "a.py" {
		t.Fatalf("path should stay canonical, got %q", m["path"])
	}
}

func TestNormalizeArgs_InvalidJSONPassthrough(t *testing.T) {
	raw := json.RawMessage(`not-json`)
	got := tool.NormalizeArgs(raw, map[string][]string{"path": {"filename"}})
	if string(got) != "not-json" {
		t.Fatalf("expected passthrough, got %q", got)
	}
}
