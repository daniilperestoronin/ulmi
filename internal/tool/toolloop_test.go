package tool_test

// Integration tests for the tool loop: mock provider + real tool execution.
// Simulates: LLM → tool_call → execute → result → LLM (read + edit file cycle).

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/llm"
	"github.com/daniilperestoronin/ulmi/internal/tool"
	"github.com/daniilperestoronin/ulmi/internal/tool/tools/edit"
	"github.com/daniilperestoronin/ulmi/internal/tool/tools/read"
	"github.com/daniilperestoronin/ulmi/internal/tool/tools/write"
)

// ── mock streaming provider ───────────────────────────────────────────────────

// toolLoopProvider simulates an LLM that:
//  1. On the first call returns a tool_call (read).
//  2. On subsequent calls (with tool results) returns a text response.
type toolLoopProvider struct {
	id    string
	turns []providerTurn // one per LLM call; consumed in order
}

type providerTurn struct {
	toolCalls []llm.ToolCall // non-empty → model wants to call tools
	reply     string         // non-empty → model returns text
}

func (p *toolLoopProvider) ID() string          { return p.id }
func (p *toolLoopProvider) SupportsTools() bool { return true }

func (p *toolLoopProvider) Send(_ context.Context, _ *llm.Request) (*llm.Response, error) {
	if len(p.turns) == 0 {
		return &llm.Response{Content: "(no more turns)"}, nil
	}
	turn := p.turns[0]
	p.turns = p.turns[1:]
	return &llm.Response{
		Content:   turn.reply,
		ToolCalls: turn.toolCalls,
	}, nil
}

func (p *toolLoopProvider) Stream(_ context.Context, _ *llm.Request) (llm.StreamIterator, error) {
	if len(p.turns) == 0 {
		return &singleEventIter{ev: llm.StreamEvent{Type: llm.EventDone}}, nil
	}
	turn := p.turns[0]
	p.turns = p.turns[1:]
	return &singleEventIter{ev: llm.StreamEvent{Type: llm.EventDone, ToolCalls: turn.toolCalls,
		Content: turn.reply}}, nil
}

// singleEventIter emits one event then done.
type singleEventIter struct {
	ev   llm.StreamEvent
	sent bool
}

func (s *singleEventIter) Next(context.Context) (llm.StreamEvent, error) {
	if s.sent {
		return llm.StreamEvent{Type: llm.EventDone}, nil
	}
	s.sent = true
	if s.ev.Content != "" {
		return llm.StreamEvent{Type: llm.EventTextDelta, Content: s.ev.Content}, nil
	}
	return s.ev, nil
}
func (s *singleEventIter) Close() error { return nil }

// ── helpers ───────────────────────────────────────────────────────────────────

func marshalArgs(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

// runToolLoop simulates the tool loop: LLM call → execute tools → feed back → repeat.
// Returns the final text response from the model.
func runToolLoop(t *testing.T, provider llm.Provider, reg *tool.Registry, history []llm.Message, workspace string) string {
	t.Helper()
	ctx := tool.EnsureReadTracker(context.Background())
	if workspace != "" {
		ctx = tool.WithWorkspace(ctx, workspace)
	}

	for range 10 { // guard against infinite loops
		// Non-streaming Send for simplicity in tests.
		resp, err := provider.Send(ctx, &llm.Request{
			Model:    "test/model",
			Messages: history,
			Tools:    reg.Definitions(),
		})
		if err != nil {
			t.Fatalf("Send: %v", err)
		}

		// If model returned text (no tool calls) → done.
		if len(resp.ToolCalls) == 0 {
			return resp.Content
		}

		// Add assistant message with tool calls to history.
		history = append(history, llm.Message{
			Role:      llm.RoleAssistant,
			ToolCalls: resp.ToolCalls,
		})

		// Execute all tool calls.
		results := reg.ExecuteAll(ctx, resp.ToolCalls)
		for _, r := range results {
			history = append(history, llm.Message{
				Role:       llm.RoleTool,
				Content:    r.Output,
				ToolCallID: r.CallID,
			})
		}
	}
	t.Fatal("tool loop did not terminate")
	return ""
}

// ── tests ─────────────────────────────────────────────────────────────────────

func TestToolLoop_ReadThenReply(t *testing.T) {
	// Create a temp file for the model to read.
	dir := t.TempDir()
	filePath := filepath.Join(dir, "hello.txt")
	os.WriteFile(filePath, []byte("hello world\n"), 0o644) //nolint:errcheck

	readArgs := marshalArgs(map[string]any{"path": filePath})

	provider := &toolLoopProvider{
		id: "mock",
		turns: []providerTurn{
			// Turn 1: model wants to read the file.
			{toolCalls: []llm.ToolCall{{ID: "c1", Name: "read", Arguments: readArgs}}},
			// Turn 2: model replies after reading.
			{reply: "The file says: hello world"},
		},
	}

	reg := tool.NewRegistry()
	reg.Register(read.New())

	history := []llm.Message{{Role: llm.RoleUser, Content: "What does the file say?"}}
	result := runToolLoop(t, provider, reg, history, "")

	if result != "The file says: hello world" {
		t.Errorf("unexpected reply: %q", result)
	}
}

func TestToolLoop_ReadEditCycle(t *testing.T) {
	// Full "read → edit → confirm" cycle.
	dir := t.TempDir()
	filePath := filepath.Join(dir, "source.go")
	os.WriteFile(filePath, []byte("var answer = 41\n"), 0o644) //nolint:errcheck

	readArgs := marshalArgs(map[string]any{"path": filePath})
	editArgs := marshalArgs(map[string]any{
		"path":       filePath,
		"old_string": "var answer = 41",
		"new_string": "var answer = 42",
	})

	provider := &toolLoopProvider{
		id: "mock",
		turns: []providerTurn{
			// Turn 1: read the file.
			{toolCalls: []llm.ToolCall{{ID: "c1", Name: "read", Arguments: readArgs}}},
			// Turn 2: edit the file.
			{toolCalls: []llm.ToolCall{{ID: "c2", Name: "edit", Arguments: editArgs}}},
			// Turn 3: done.
			{reply: "Done. Changed answer from 41 to 42."},
		},
	}

	reg := tool.NewRegistry()
	reg.Register(read.New())
	reg.Register(edit.New())

	history := []llm.Message{{Role: llm.RoleUser, Content: "Fix the answer to be 42."}}
	result := runToolLoop(t, provider, reg, history, dir)

	if !strings.Contains(result, "42") {
		t.Errorf("unexpected reply: %q", result)
	}

	// Verify the file was actually modified.
	got, _ := os.ReadFile(filePath)
	if !strings.Contains(string(got), "var answer = 42") {
		t.Errorf("file was not modified: %q", string(got))
	}
}

func TestToolLoop_WriteAndVerify(t *testing.T) {
	dir := t.TempDir()
	newFile := filepath.Join(dir, "new.txt")

	writeArgs := marshalArgs(map[string]any{
		"path":    newFile,
		"content": "# New file\ncreated by agent\n",
	})

	provider := &toolLoopProvider{
		id: "mock",
		turns: []providerTurn{
			{toolCalls: []llm.ToolCall{{ID: "c1", Name: "write", Arguments: writeArgs}}},
			{reply: "File created."},
		},
	}

	reg := tool.NewRegistry()
	reg.Register(write.New())

	history := []llm.Message{{Role: llm.RoleUser, Content: "Create the file."}}
	runToolLoop(t, provider, reg, history, dir)

	if _, err := os.Stat(newFile); err != nil {
		t.Errorf("file should have been created: %v", err)
	}
}

func TestToolLoop_ToolNotFound(t *testing.T) {
	provider := &toolLoopProvider{
		id: "mock",
		turns: []providerTurn{
			{toolCalls: []llm.ToolCall{{ID: "c1", Name: "ghost", Arguments: "{}"}}},
			{reply: "I got an error."},
		},
	}

	reg := tool.NewRegistry() // ghost not registered
	history := []llm.Message{{Role: llm.RoleUser, Content: "Use ghost tool."}}

	// The loop should handle the missing tool gracefully (error in result, then continue).
	result := runToolLoop(t, provider, reg, history, "")
	if result != "I got an error." {
		t.Errorf("unexpected reply: %q", result)
	}
}

func TestToolLoop_RegistryDefinitionsPassedToRequest(t *testing.T) {
	// Verify Definitions() produces valid llm.ToolDefinition values.
	reg := tool.NewRegistry()
	reg.Register(read.New())
	reg.Register(write.New())
	reg.Register(edit.New())

	defs := reg.Definitions()
	if len(defs) != 3 {
		t.Fatalf("want 3 definitions, got %d", len(defs))
	}

	for _, d := range defs {
		if d.Name == "" {
			t.Error("definition must have a name")
		}
		if d.Description == "" {
			t.Errorf("%s: description must not be empty", d.Name)
		}
		var schema map[string]any
		if err := json.Unmarshal(d.Parameters, &schema); err != nil {
			t.Errorf("%s: schema is not valid JSON: %v", d.Name, err)
		}
		if schema["type"] != "object" {
			t.Errorf("%s: schema root should be type 'object'", d.Name)
		}
		fmt.Printf("  ✓ %s: %s\n", d.Name, d.Description[:min(50, len(d.Description))])
	}
}
