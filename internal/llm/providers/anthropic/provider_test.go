package anthropic_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/llm"
	"github.com/daniilperestoronin/ulmi/internal/llm/providers/anthropic"
)

// ── helpers ───────────────────────────────────────────────────────────────────

func newProvider(srv *httptest.Server) *anthropic.Provider {
	return anthropic.New(srv.URL, "test-key", anthropic.WithHTTPClient(srv.Client()))
}

func userReq(model, text string) *llm.Request {
	return &llm.Request{
		Model:    model,
		Messages: []llm.Message{{Role: llm.RoleUser, Content: text}},
	}
}

// sendFixture issues Send for tests that assert on the captured HTTP body.
func sendFixture(t *testing.T, srv *httptest.Server, req *llm.Request) {
	t.Helper()
	if _, err := newProvider(srv).Send(t.Context(), req); err != nil {
		t.Fatalf("Send: %v", err)
	}
}

// anthropicResponseJSON builds a minimal Anthropic Messages API response body.
func anthropicResponseJSON(model, text string) string {
	return fmt.Sprintf(`{
		"id":"msg_test",
		"type":"message",
		"role":"assistant",
		"model":%q,
		"content":[{"type":"text","text":%q}],
		"stop_reason":"end_turn",
		"usage":{"input_tokens":10,"output_tokens":6}
	}`, model, text)
}

// anthropicStreamChunks produces a minimal SSE stream with the given text tokens.
func anthropicStreamChunks(tokens ...string) string {
	var sb strings.Builder

	// message_start
	sb.WriteString("event: message_start\ndata: {\"type\":\"message_start\",\"message\":{\"id\":\"msg_test\",\"type\":\"message\",\"role\":\"assistant\",\"content\":[],\"model\":\"claude-sonnet-4-5\",\"stop_reason\":null,\"usage\":{\"input_tokens\":10,\"output_tokens\":0}}}\n\n")

	// content_block_start
	sb.WriteString("event: content_block_start\ndata: {\"type\":\"content_block_start\",\"index\":0,\"content_block\":{\"type\":\"text\",\"text\":\"\"}}\n\n")

	// one delta per token
	for _, tok := range tokens {
		chunk := fmt.Sprintf(`{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":%q}}`, tok)
		sb.WriteString("event: content_block_delta\ndata: " + chunk + "\n\n")
	}

	// content_block_stop
	sb.WriteString("event: content_block_stop\ndata: {\"type\":\"content_block_stop\",\"index\":0}\n\n")

	// message_delta
	sb.WriteString("event: message_delta\ndata: {\"type\":\"message_delta\",\"delta\":{\"stop_reason\":\"end_turn\",\"stop_sequence\":null},\"usage\":{\"output_tokens\":6}}\n\n")

	// message_stop
	sb.WriteString("event: message_stop\ndata: {\"type\":\"message_stop\"}\n\n")

	return sb.String()
}

// anthropicThinkingStreamChunks produces a stream with a thinking block followed by a text block.
func anthropicThinkingStreamChunks(thinking, text string) string {
	var sb strings.Builder

	// message_start
	sb.WriteString("event: message_start\ndata: {\"type\":\"message_start\",\"message\":{\"id\":\"msg_t\",\"type\":\"message\",\"role\":\"assistant\",\"content\":[],\"model\":\"claude-sonnet-4-5\",\"stop_reason\":null,\"usage\":{\"input_tokens\":15,\"output_tokens\":0}}}\n\n")

	// thinking block
	sb.WriteString("event: content_block_start\ndata: {\"type\":\"content_block_start\",\"index\":0,\"content_block\":{\"type\":\"thinking\",\"thinking\":\"\"}}\n\n")
	chunk := fmt.Sprintf(`{"type":"content_block_delta","index":0,"delta":{"type":"thinking_delta","thinking":%q}}`, thinking)
	sb.WriteString("event: content_block_delta\ndata: " + chunk + "\n\n")
	sb.WriteString("event: content_block_stop\ndata: {\"type\":\"content_block_stop\",\"index\":0}\n\n")

	// text block
	sb.WriteString("event: content_block_start\ndata: {\"type\":\"content_block_start\",\"index\":1,\"content_block\":{\"type\":\"text\",\"text\":\"\"}}\n\n")
	chunk = fmt.Sprintf(`{"type":"content_block_delta","index":1,"delta":{"type":"text_delta","text":%q}}`, text)
	sb.WriteString("event: content_block_delta\ndata: " + chunk + "\n\n")
	sb.WriteString("event: content_block_stop\ndata: {\"type\":\"content_block_stop\",\"index\":1}\n\n")

	// message_delta + stop
	sb.WriteString("event: message_delta\ndata: {\"type\":\"message_delta\",\"delta\":{\"stop_reason\":\"end_turn\"},\"usage\":{\"output_tokens\":20}}\n\n")
	sb.WriteString("event: message_stop\ndata: {\"type\":\"message_stop\"}\n\n")

	return sb.String()
}

// ── provider identity ─────────────────────────────────────────────────────────

func TestProvider_ID(t *testing.T) {
	p := anthropic.New("", "key")
	if p.ID() != "anthropic" {
		t.Errorf("expected ID 'anthropic', got %q", p.ID())
	}
}

func TestProvider_SupportsTools(t *testing.T) {
	if !anthropic.New("", "").SupportsTools() {
		t.Error("expected SupportsTools=true")
	}
}

func TestProvider_IsNotCataloger(t *testing.T) {
	t.Parallel()
	var p llm.Provider = anthropic.New("", "")
	if _, ok := p.(llm.Cataloger); ok {
		t.Fatal("anthropic.Provider must not implement llm.Cataloger")
	}
}

// ── Send ──────────────────────────────────────────────────────────────────────

func TestProvider_Send_Success(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("expected POST, got %s", r.Method)
		}
		if !strings.HasSuffix(r.URL.Path, "/messages") {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		if r.Header.Get("x-api-key") != "test-key" {
			t.Errorf("missing or wrong x-api-key header")
		}
		if r.Header.Get("anthropic-version") == "" {
			t.Error("missing anthropic-version header")
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, anthropicResponseJSON("claude-sonnet-4-5", "Hello from Claude"))
	}))
	defer srv.Close()

	p := newProvider(srv)
	resp, err := p.Send(context.Background(), userReq("anthropic/claude-sonnet-4-5", "Hi"))
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	if resp.Content != "Hello from Claude" {
		t.Errorf("content: want %q, got %q", "Hello from Claude", resp.Content)
	}
	if resp.Usage.InputTokens != 10 || resp.Usage.OutputTokens != 6 {
		t.Errorf("unexpected usage: %+v", resp.Usage)
	}
}

func TestProvider_Send_ModelPrefixStripped(t *testing.T) {
	var gotModel string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		json.NewDecoder(r.Body).Decode(&body) //nolint:errcheck
		gotModel, _ = body["model"].(string)
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, anthropicResponseJSON("claude-haiku-3-5", "ok"))
	}))
	defer srv.Close()

	sendFixture(t, srv, userReq("anthropic/claude-haiku-3-5", "hi"))

	if gotModel != "claude-haiku-3-5" {
		t.Errorf("expected model 'claude-haiku-3-5' sent to API, got %q", gotModel)
	}
}

func TestProvider_Send_SystemPromptExtracted(t *testing.T) {
	var body map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewDecoder(r.Body).Decode(&body) //nolint:errcheck
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, anthropicResponseJSON("claude-sonnet-4-5", "ok"))
	}))
	defer srv.Close()

	req := &llm.Request{
		Model: "anthropic/claude-sonnet-4-5",
		Messages: []llm.Message{
			{Role: llm.RoleSystem, Content: "You are a helpful assistant."},
			{Role: llm.RoleUser, Content: "Hi"},
		},
	}
	sendFixture(t, srv, req)

	if body["system"] != "You are a helpful assistant." {
		t.Errorf("expected system field to be extracted, got: %v", body["system"])
	}
	// Messages array should not contain the system message.
	msgs, _ := body["messages"].([]any)
	if len(msgs) != 1 {
		t.Errorf("expected 1 message in array (system excluded), got %d", len(msgs))
	}
}

func TestProvider_Send_HTTPError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, `{"type":"error","error":{"type":"authentication_error","message":"invalid api key"}}`, http.StatusUnauthorized)
	}))
	defer srv.Close()

	_, err := newProvider(srv).Send(context.Background(), userReq("anthropic/claude-sonnet-4-5", "hi"))
	if err == nil {
		t.Fatal("expected error for 401")
	}
	if !strings.Contains(err.Error(), "401") {
		t.Errorf("error should mention 401, got: %v", err)
	}
}

// ── Stream ────────────────────────────────────────────────────────────────────

func TestProvider_Stream_Success(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		json.NewDecoder(r.Body).Decode(&body) //nolint:errcheck
		if s, _ := body["stream"].(bool); !s {
			t.Error("expected stream=true in request body")
		}
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = fmt.Fprint(w, anthropicStreamChunks("Hello", ",", " World"))
	}))
	defer srv.Close()

	req := userReq("anthropic/claude-sonnet-4-5", "hi")
	req.Stream = true

	iter, err := newProvider(srv).Stream(context.Background(), req)
	if err != nil {
		t.Fatalf("Stream: %v", err)
	}
	defer iter.Close() //nolint:errcheck

	var collected strings.Builder
	for {
		ev, err := iter.Next(t.Context())
		if err != nil {
			t.Fatalf("Next: %v", err)
		}
		if ev.Type == llm.EventDone {
			break
		}
		if ev.Type == llm.EventTextDelta {
			collected.WriteString(ev.Content)
		}
	}

	if got := collected.String(); got != "Hello, World" {
		t.Errorf("want %q, got %q", "Hello, World", got)
	}
}

func TestProvider_Stream_IncludesUsage(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = fmt.Fprint(w, anthropicStreamChunks("Hi"))
	}))
	defer srv.Close()

	iter, err := newProvider(srv).Stream(context.Background(), userReq("anthropic/claude-sonnet-4-5", "hi"))
	if err != nil {
		t.Fatalf("Stream: %v", err)
	}
	defer iter.Close() //nolint:errcheck

	for {
		ev, err := iter.Next(t.Context())
		if err != nil {
			t.Fatalf("Next: %v", err)
		}
		if ev.Type != llm.EventDone {
			continue
		}
		if ev.Usage == nil {
			t.Fatal("expected usage on EventDone")
		}
		if ev.Usage.InputTokens != 10 || ev.Usage.OutputTokens != 6 {
			t.Errorf("usage: want 10/6, got %+v", ev.Usage)
		}
		return
	}
}

func TestProvider_Stream_CacheTokens(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		var sb strings.Builder
		sb.WriteString("event: message_start\ndata: {\"type\":\"message_start\",\"message\":{\"usage\":{\"input_tokens\":20,\"output_tokens\":0,\"cache_read_input_tokens\":100,\"cache_creation_input_tokens\":50}}}\n\n")
		sb.WriteString("event: content_block_start\ndata: {\"type\":\"content_block_start\",\"index\":0,\"content_block\":{\"type\":\"text\",\"text\":\"\"}}\n\n")
		sb.WriteString("event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"index\":0,\"delta\":{\"type\":\"text_delta\",\"text\":\"Hi\"}}\n\n")
		sb.WriteString("event: content_block_stop\ndata: {\"type\":\"content_block_stop\",\"index\":0}\n\n")
		sb.WriteString("event: message_delta\ndata: {\"type\":\"message_delta\",\"delta\":{\"stop_reason\":\"end_turn\"},\"usage\":{\"output_tokens\":3}}\n\n")
		sb.WriteString("event: message_stop\ndata: {\"type\":\"message_stop\"}\n\n")
		_, _ = fmt.Fprint(w, sb.String())
	}))
	defer srv.Close()

	iter, err := newProvider(srv).Stream(context.Background(), userReq("anthropic/claude-sonnet-4-5", "hi"))
	if err != nil {
		t.Fatalf("Stream: %v", err)
	}
	defer iter.Close() //nolint:errcheck

	for {
		ev, err := iter.Next(t.Context())
		if err != nil {
			t.Fatalf("Next: %v", err)
		}
		if ev.Type != llm.EventDone {
			continue
		}
		if ev.Usage == nil {
			t.Fatal("expected usage")
		}
		if ev.Usage.InputTokens != 20 || ev.Usage.OutputTokens != 3 {
			t.Errorf("in/out: %+v", ev.Usage)
		}
		if ev.Usage.CacheReadTokens != 100 || ev.Usage.CacheWriteTokens != 50 {
			t.Errorf("cache: %+v", ev.Usage)
		}
		return
	}
}

func TestProvider_Stream_ToolUse_IncludesUsage(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = fmt.Fprint(w, anthropicToolUseStreamChunks("Checking.", "toolu_1", "ls", `{"path":"/"}`))
	}))
	defer srv.Close()

	iter, err := newProvider(srv).Stream(context.Background(), userReq("anthropic/claude-sonnet-4-6", "list"))
	if err != nil {
		t.Fatalf("Stream: %v", err)
	}
	defer iter.Close() //nolint:errcheck

	for {
		ev, err := iter.Next(t.Context())
		if err != nil {
			t.Fatalf("Next: %v", err)
		}
		if ev.Type != llm.EventDone {
			continue
		}
		if len(ev.ToolCalls) != 1 {
			t.Fatalf("tool_calls: want 1, got %d", len(ev.ToolCalls))
		}
		if ev.Usage == nil || ev.Usage.InputTokens != 10 || ev.Usage.OutputTokens != 20 {
			t.Errorf("usage on tool_use Done: %+v", ev.Usage)
		}
		return
	}
}

func TestProvider_Stream_ContextCancelled(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer srv.Close()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := newProvider(srv).Stream(ctx, userReq("anthropic/claude-sonnet-4-5", "hi"))
	if err == nil {
		t.Error("expected error for cancelled context")
	}
}

// ── Extended thinking ─────────────────────────────────────────────────────────

func TestProvider_Send_ExtendedThinking(t *testing.T) {
	var gotBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewDecoder(r.Body).Decode(&gotBody) //nolint:errcheck
		w.Header().Set("Content-Type", "application/json")
		// Response includes both thinking and text blocks.
		_, _ = fmt.Fprint(w, `{
			"id":"msg_t",
			"type":"message",
			"role":"assistant",
			"model":"claude-sonnet-4-5",
			"content":[
				{"type":"thinking","thinking":"Let me reason step by step…"},
				{"type":"text","text":"The answer is 42."}
			],
			"stop_reason":"end_turn",
			"usage":{"input_tokens":20,"output_tokens":30}
		}`)
	}))
	defer srv.Close()

	req := userReq("anthropic/claude-sonnet-4-5", "What is the answer?")
	req.ThinkingBudget = 2048

	resp, err := newProvider(srv).Send(context.Background(), req)
	if err != nil {
		t.Fatalf("Send: %v", err)
	}

	if resp.Content != "The answer is 42." {
		t.Errorf("content: want %q, got %q", "The answer is 42.", resp.Content)
	}
	if resp.ThinkingContent != "Let me reason step by step…" {
		t.Errorf("thinking: want %q, got %q", "Let me reason step by step…", resp.ThinkingContent)
	}

	// Verify the request had thinking enabled.
	thinking, _ := gotBody["thinking"].(map[string]any)
	if thinking == nil {
		t.Fatal("expected 'thinking' field in request body")
	}
	if thinking["type"] != "enabled" {
		t.Errorf("thinking.type: want 'enabled', got %v", thinking["type"])
	}
	if budget, _ := thinking["budget_tokens"].(float64); budget != 2048 {
		t.Errorf("thinking.budget_tokens: want 2048, got %v", budget)
	}
	// Temperature must be forced to 1 for extended thinking.
	if temp, _ := gotBody["temperature"].(float64); temp != 1 {
		t.Errorf("temperature: want 1, got %v", temp)
	}
}

func TestProvider_Send_StripsTopLevelSchemaCombinators(t *testing.T) {
	var gotBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewDecoder(r.Body).Decode(&gotBody) //nolint:errcheck
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, anthropicResponseJSON("claude-sonnet-4-5", "ok"))
	}))
	defer srv.Close()

	req := userReq("anthropic/claude-sonnet-4-5", "hi")
	req.Tools = []llm.ToolDefinition{{
		Name:        "read",
		Description: "Read a file.",
		Parameters: json.RawMessage(`{
			"type":"object",
			"properties":{"path":{"type":"string"}},
			"oneOf":[{"required":["path"]}]
		}`),
	}}
	if _, err := newProvider(srv).Send(context.Background(), req); err != nil {
		t.Fatalf("Send: %v", err)
	}

	tools, _ := gotBody["tools"].([]any)
	if len(tools) != 1 {
		t.Fatalf("tools: want 1, got %d", len(tools))
	}
	tool, _ := tools[0].(map[string]any)
	schema, _ := tool["input_schema"].(map[string]any)
	if _, ok := schema["oneOf"]; ok {
		t.Fatal("input_schema still has top-level oneOf")
	}
	if schema["type"] != "object" {
		t.Errorf("input_schema.type: want object, got %v", schema["type"])
	}
}

func TestProvider_Send_ThinkingBudgetMinimumEnforced(t *testing.T) {
	var gotBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewDecoder(r.Body).Decode(&gotBody) //nolint:errcheck
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, anthropicResponseJSON("claude-sonnet-4-5", "ok"))
	}))
	defer srv.Close()

	req := userReq("anthropic/claude-sonnet-4-5", "hi")
	req.ThinkingBudget = 100 // below minimum (1024)

	sendFixture(t, srv, req)

	thinking, _ := gotBody["thinking"].(map[string]any)
	if budget, _ := thinking["budget_tokens"].(float64); budget < 1024 {
		t.Errorf("budget should be clamped to ≥1024, got %v", budget)
	}
}

func TestProvider_Stream_ExtendedThinking(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = fmt.Fprint(w, anthropicThinkingStreamChunks("I'm thinking…", "The result is 7."))
	}))
	defer srv.Close()

	req := userReq("anthropic/claude-sonnet-4-5", "What is 3+4?")
	req.ThinkingBudget = 2048

	iter, err := newProvider(srv).Stream(context.Background(), req)
	if err != nil {
		t.Fatalf("Stream: %v", err)
	}
	defer iter.Close() //nolint:errcheck

	var text, thinking strings.Builder
	for {
		ev, err := iter.Next(t.Context())
		if err != nil {
			t.Fatalf("Next: %v", err)
		}
		if ev.Type == llm.EventDone {
			break
		}
		switch ev.Type {
		case llm.EventTextDelta:
			text.WriteString(ev.Content)
		case llm.EventThinkingDelta:
			thinking.WriteString(ev.Content)
		}
	}

	if got := text.String(); got != "The result is 7." {
		t.Errorf("text: want %q, got %q", "The result is 7.", got)
	}
	if got := thinking.String(); got != "I'm thinking…" {
		t.Errorf("thinking: want %q, got %q", "I'm thinking…", got)
	}
}

// anthropicToolUseStreamChunks produces a stream with a text preamble and a tool_use block.
func anthropicToolUseStreamChunks(text, toolID, toolName, toolArgs string) string {
	var sb strings.Builder

	sb.WriteString("event: message_start\ndata: {\"type\":\"message_start\",\"message\":{\"id\":\"msg_test\",\"type\":\"message\",\"role\":\"assistant\",\"content\":[],\"model\":\"claude-sonnet-4-6\",\"stop_reason\":null,\"usage\":{\"input_tokens\":10,\"output_tokens\":0}}}\n\n")

	sb.WriteString("event: content_block_start\ndata: {\"type\":\"content_block_start\",\"index\":0,\"content_block\":{\"type\":\"text\",\"text\":\"\"}}\n\n")
	chunk := fmt.Sprintf(`{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":%q}}`, text)
	sb.WriteString("event: content_block_delta\ndata: " + chunk + "\n\n")
	sb.WriteString("event: content_block_stop\ndata: {\"type\":\"content_block_stop\",\"index\":0}\n\n")

	sb.WriteString("event: content_block_start\ndata: {\"type\":\"content_block_start\",\"index\":1,\"content_block\":{\"type\":\"tool_use\",\"id\":\"" + toolID + "\",\"name\":\"" + toolName + "\",\"input\":{}}}\n\n")
	sb.WriteString("event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"index\":1,\"delta\":{\"type\":\"input_json_delta\",\"partial_json\":\"\"}}\n\n")
	chunk = fmt.Sprintf(`{"type":"content_block_delta","index":1,"delta":{"type":"input_json_delta","partial_json":%q}}`, toolArgs)
	sb.WriteString("event: content_block_delta\ndata: " + chunk + "\n\n")
	sb.WriteString("event: content_block_stop\ndata: {\"type\":\"content_block_stop\",\"index\":1}\n\n")

	sb.WriteString("event: message_delta\ndata: {\"type\":\"message_delta\",\"delta\":{\"stop_reason\":\"tool_use\"},\"usage\":{\"output_tokens\":20}}\n\n")
	sb.WriteString("event: message_stop\ndata: {\"type\":\"message_stop\"}\n\n")

	return sb.String()
}

func TestProvider_Stream_ToolUse(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = fmt.Fprint(w, anthropicToolUseStreamChunks(
			"Checking directory.",
			"toolu_test123",
			"ls",
			`{"path": "/"}`,
		))
	}))
	defer srv.Close()

	iter, err := newProvider(srv).Stream(context.Background(), userReq("anthropic/claude-sonnet-4-6", "list files"))
	if err != nil {
		t.Fatalf("Stream: %v", err)
	}
	defer iter.Close() //nolint:errcheck

	var text strings.Builder
	var toolCalls []llm.ToolCall
	for {
		ev, err := iter.Next(t.Context())
		if err != nil {
			t.Fatalf("Next: %v", err)
		}
		switch ev.Type {
		case llm.EventTextDelta:
			text.WriteString(ev.Content)
		case llm.EventDone:
			toolCalls = ev.ToolCalls
		}
		if ev.Type == llm.EventDone {
			break
		}
	}

	if got := text.String(); got != "Checking directory." {
		t.Errorf("text: want %q, got %q", "Checking directory.", got)
	}
	if len(toolCalls) != 1 {
		t.Fatalf("tool_calls: want 1, got %d", len(toolCalls))
	}
	if toolCalls[0].ID != "toolu_test123" {
		t.Errorf("tool id: want %q, got %q", "toolu_test123", toolCalls[0].ID)
	}
	if toolCalls[0].Name != "ls" {
		t.Errorf("tool name: want %q, got %q", "ls", toolCalls[0].Name)
	}
	if toolCalls[0].Arguments != `{"path": "/"}` {
		t.Errorf("tool args: want %q, got %q", `{"path": "/"}`, toolCalls[0].Arguments)
	}
}

func TestProvider_Send_ToolUse(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{
			"id":"msg_test",
			"type":"message",
			"role":"assistant",
			"model":"claude-sonnet-4-6",
			"content":[
				{"type":"text","text":"Let me check."},
				{"type":"tool_use","id":"toolu_abc","name":"ls","input":{"path":"."}}
			],
			"stop_reason":"tool_use",
			"usage":{"input_tokens":10,"output_tokens":5}
		}`)
	}))
	defer srv.Close()

	resp, err := newProvider(srv).Send(context.Background(), userReq("anthropic/claude-sonnet-4-6", "list files"))
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	if resp.Content != "Let me check." {
		t.Errorf("content: want %q, got %q", "Let me check.", resp.Content)
	}
	if len(resp.ToolCalls) != 1 {
		t.Fatalf("tool_calls: want 1, got %d", len(resp.ToolCalls))
	}
	if resp.ToolCalls[0].Name != "ls" {
		t.Errorf("tool name: want %q, got %q", "ls", resp.ToolCalls[0].Name)
	}
	if resp.ToolCalls[0].Arguments != `{"path":"."}` {
		t.Errorf("tool args: want %q, got %q", `{"path":"."}`, resp.ToolCalls[0].Arguments)
	}
}

func TestProvider_Send_ToolResultHistory(t *testing.T) {
	var gotBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewDecoder(r.Body).Decode(&gotBody) //nolint:errcheck
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, anthropicResponseJSON("claude-sonnet-4-6", "Done."))
	}))
	defer srv.Close()

	req := &llm.Request{
		Model: "anthropic/claude-sonnet-4-6",
		Messages: []llm.Message{
			{Role: llm.RoleUser, Content: "list files"},
			{
				Role:      llm.RoleAssistant,
				Content:   "Let me check.",
				ToolCalls: []llm.ToolCall{{ID: "toolu_abc", Name: "ls", Arguments: `{"path":"."}`}},
			},
			{Role: llm.RoleTool, Content: "main.go\n", ToolCallID: "toolu_abc"},
		},
	}

	resp, err := newProvider(srv).Send(context.Background(), req)
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	if resp.Content != "Done." {
		t.Errorf("content: want %q, got %q", "Done.", resp.Content)
	}

	rawMsgs, ok := gotBody["messages"].([]any)
	if !ok || len(rawMsgs) != 3 {
		t.Fatalf("messages: want 3 entries, got %#v", gotBody["messages"])
	}

	assistant, _ := rawMsgs[1].(map[string]any)
	assistantContent, ok := assistant["content"].([]any)
	if !ok || len(assistantContent) != 2 {
		t.Fatalf("assistant content blocks: want 2, got %#v", assistant["content"])
	}
	toolUse, _ := assistantContent[1].(map[string]any)
	if toolUse["type"] != "tool_use" {
		t.Errorf("assistant block type: want tool_use, got %v", toolUse["type"])
	}

	toolResults, ok := rawMsgs[2].(map[string]any)
	if !ok || toolResults["role"] != "user" {
		t.Fatalf("tool results message role: want user, got %#v", toolResults)
	}
	results, ok := toolResults["content"].([]any)
	if !ok || len(results) != 1 {
		t.Fatalf("tool result blocks: want 1, got %#v", toolResults["content"])
	}
	result, _ := results[0].(map[string]any)
	if result["type"] != "tool_result" {
		t.Errorf("result block type: want tool_result, got %v", result["type"])
	}
	if result["tool_use_id"] != "toolu_abc" {
		t.Errorf("tool_use_id: want toolu_abc, got %v", result["tool_use_id"])
	}
}

func captureAnthropicBody(t *testing.T, req *llm.Request) (map[string]any, http.Header) {
	t.Helper()
	var body map[string]any
	var hdr http.Header
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hdr = r.Header.Clone()
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode body: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, anthropicResponseJSON("claude-sonnet-4-5", "ok"))
	}))
	t.Cleanup(srv.Close)
	if _, err := newProvider(srv).Send(context.Background(), req); err != nil {
		t.Fatalf("Send: %v", err)
	}
	return body, hdr
}

func cacheControlMap(v any) map[string]any {
	m, _ := v.(map[string]any)
	if m == nil {
		return nil
	}
	cc, _ := m["cache_control"].(map[string]any)
	return cc
}

func TestProvider_Send_CacheDisabledOmitsCacheControl(t *testing.T) {
	req := &llm.Request{
		Model: "anthropic/claude-sonnet-4-5",
		Messages: []llm.Message{
			{Role: llm.RoleSystem, Content: "base"},
			{Role: llm.RoleUser, Content: "hi"},
		},
		Tools: []llm.ToolDefinition{{Name: "read", Description: "d", Parameters: json.RawMessage(`{"type":"object"}`)}},
	}
	body, _ := captureAnthropicBody(t, req)
	if _, ok := body["system"].(string); !ok {
		t.Errorf("uncached system should stay a string, got %T", body["system"])
	}
	raw, _ := json.Marshal(body)
	if strings.Contains(string(raw), "cache_control") {
		t.Errorf("disabled cache must omit cache_control, got %s", raw)
	}
}

func TestProvider_Send_CacheControlOnToolsAndSystem(t *testing.T) {
	req := &llm.Request{
		Model: "anthropic/claude-sonnet-4-5",
		Cache: llm.CacheConfig{Enabled: true},
		Messages: []llm.Message{
			{Role: llm.RoleSystem, Content: "stable"},
			{Role: llm.RoleUser, Content: "hi"},
		},
		Tools: []llm.ToolDefinition{
			{Name: "read", Description: "d", Parameters: json.RawMessage(`{"type":"object"}`)},
			{Name: "bash", Description: "d", Parameters: json.RawMessage(`{"type":"object"}`)},
		},
	}
	body, _ := captureAnthropicBody(t, req)
	tools, _ := body["tools"].([]any)
	if len(tools) != 2 {
		t.Fatalf("tools: want 2, got %d", len(tools))
	}
	if cc := cacheControlMap(tools[0]); cc != nil {
		t.Errorf("first tool must not carry cache_control, got %v", cc)
	}
	if cc := cacheControlMap(tools[1]); cc["type"] != "ephemeral" {
		t.Errorf("last tool cache_control: want ephemeral, got %v", cc)
	}
	sys, ok := body["system"].([]any)
	if !ok || len(sys) != 1 {
		t.Fatalf("system: want 1 block, got %#v", body["system"])
	}
	if cc := cacheControlMap(sys[0]); cc["type"] != "ephemeral" {
		t.Errorf("system cache_control: want ephemeral, got %v", cc)
	}
}

func TestProvider_Send_CacheFirstSystemWhenMultiple(t *testing.T) {
	req := &llm.Request{
		Model: "anthropic/claude-sonnet-4-5",
		Cache: llm.CacheConfig{Enabled: true},
		Messages: []llm.Message{
			{Role: llm.RoleSystem, Content: "stable"},
			{Role: llm.RoleSystem, Content: "volatile goal"},
			{Role: llm.RoleUser, Content: "hi"},
		},
	}
	body, _ := captureAnthropicBody(t, req)
	sys, ok := body["system"].([]any)
	if !ok || len(sys) != 2 {
		t.Fatalf("system: want 2 blocks, got %#v", body["system"])
	}
	if cc := cacheControlMap(sys[0]); cc["type"] != "ephemeral" {
		t.Errorf("stable system must be cached, got %v", cc)
	}
	if cc := cacheControlMap(sys[1]); cc != nil {
		t.Errorf("volatile system must not be cached, got %v", cc)
	}
}

func TestProvider_Send_CacheTTL1h(t *testing.T) {
	req := &llm.Request{
		Model: "anthropic/claude-sonnet-4-5",
		Cache: llm.CacheConfig{Enabled: true, TTL: llm.CacheTTL1h},
		Messages: []llm.Message{
			{Role: llm.RoleSystem, Content: "stable"},
			{Role: llm.RoleUser, Content: "hi"},
		},
	}
	body, hdr := captureAnthropicBody(t, req)
	sys, _ := body["system"].([]any)
	cc := cacheControlMap(sys[0])
	if cc["ttl"] != "1h" {
		t.Errorf("ttl: want 1h, got %v", cc)
	}
	if got := hdr.Get("anthropic-beta"); !strings.Contains(got, "extended-cache-ttl") {
		t.Errorf("1h TTL requires anthropic-beta header, got %q", got)
	}
}

func TestProvider_Send_CacheSkippedBelowMinTokens(t *testing.T) {
	req := &llm.Request{
		Model: "anthropic/claude-sonnet-4-5",
		Cache: llm.CacheConfig{Enabled: true, MinTokens: 5000},
		Messages: []llm.Message{
			{Role: llm.RoleSystem, Content: "short base"},
			{Role: llm.RoleUser, Content: "hi"},
		},
	}
	body, hdr := captureAnthropicBody(t, req)
	if _, ok := body["system"].(string); !ok {
		t.Errorf("tiny prompt should stay uncached (system as plain string), got %T", body["system"])
	}
	raw, _ := json.Marshal(body)
	if strings.Contains(string(raw), "cache_control") {
		t.Errorf("prompt below MinTokens must not carry cache_control: %s", raw)
	}
	if hdr.Get("anthropic-beta") != "" {
		t.Errorf("no cache beta header when caching is skipped, got %q", hdr.Get("anthropic-beta"))
	}
}

func TestProvider_Send_CacheAppliedAboveMinTokens(t *testing.T) {
	req := &llm.Request{
		Model: "anthropic/claude-sonnet-4-5",
		Cache: llm.CacheConfig{Enabled: true, MinTokens: 100},
		Messages: []llm.Message{
			{Role: llm.RoleSystem, Content: strings.Repeat("stable base prompt ", 100)},
			{Role: llm.RoleUser, Content: "hi"},
		},
	}
	body, _ := captureAnthropicBody(t, req)
	sys, ok := body["system"].([]any)
	if !ok || len(sys) == 0 {
		t.Fatalf("large prompt should be cached as system blocks, got %#v", body["system"])
	}
	if cc := cacheControlMap(sys[0]); cc["type"] != "ephemeral" {
		t.Errorf("system above MinTokens must be cached, got %v", cc)
	}
}

func TestProvider_Send_CacheDefaultTTLIs1h(t *testing.T) {
	req := &llm.Request{
		Model: "anthropic/claude-sonnet-4-5",
		Cache: llm.CacheConfig{Enabled: true}, // no explicit TTL → DefaultCacheTTL
		Messages: []llm.Message{
			{Role: llm.RoleSystem, Content: "stable"},
			{Role: llm.RoleUser, Content: "hi"},
		},
	}
	body, hdr := captureAnthropicBody(t, req)
	sys, _ := body["system"].([]any)
	if cc := cacheControlMap(sys[0]); cc["ttl"] != "1h" {
		t.Errorf("default ttl: want 1h, got %v", cc)
	}
	if got := hdr.Get("anthropic-beta"); !strings.Contains(got, "extended-cache-ttl") {
		t.Errorf("default 1h TTL requires anthropic-beta header, got %q", got)
	}
}

func TestProvider_Send_CacheRollingBreakpoint(t *testing.T) {
	req := &llm.Request{
		Model: "anthropic/claude-sonnet-4-5",
		Cache: llm.CacheConfig{Enabled: true},
		Messages: []llm.Message{
			{Role: llm.RoleSystem, Content: "stable"},
			{Role: llm.RoleUser, Content: "first"},
			{Role: llm.RoleAssistant, Content: "ok"},
			{Role: llm.RoleUser, Content: "current"},
		},
	}
	body, _ := captureAnthropicBody(t, req)
	msgs, _ := body["messages"].([]any)
	if len(msgs) != 3 {
		t.Fatalf("messages: want 3, got %d", len(msgs))
	}
	if cc := cacheControlMap(msgs[2]); cc != nil {
		t.Errorf("current user turn must not be cached, got %v", cc)
	}
	assistant, _ := msgs[1].(map[string]any)
	content, ok := assistant["content"].([]any)
	if !ok || len(content) == 0 {
		t.Fatalf("assistant content: %#v", assistant["content"])
	}
	if cc := cacheControlMap(content[len(content)-1]); cc["type"] != "ephemeral" {
		t.Errorf("last stable message must carry rolling cache_control, got %v", cc)
	}
}

func TestProvider_Send_CacheExplicitMessageMarker(t *testing.T) {
	req := &llm.Request{
		Model: "anthropic/claude-sonnet-4-5",
		Cache: llm.CacheConfig{Enabled: true},
		Messages: []llm.Message{
			{Role: llm.RoleSystem, Content: "stable"},
			{Role: llm.RoleUser, Content: "old", CacheControl: &llm.CacheControl{TTL: llm.CacheTTL5m}},
			{Role: llm.RoleAssistant, Content: "ok"},
			{Role: llm.RoleUser, Content: "current"},
		},
	}
	body, _ := captureAnthropicBody(t, req)
	msgs, _ := body["messages"].([]any)
	user, _ := msgs[0].(map[string]any)
	content, ok := user["content"].([]any)
	if !ok || len(content) == 0 {
		t.Fatalf("user content: %#v", user["content"])
	}
	if cc := cacheControlMap(content[0]); cc["type"] != "ephemeral" {
		t.Errorf("explicit marker must set cache_control, got %v", cc)
	}
}

func TestProvider_Send_CacheLookbackBreakpoint(t *testing.T) {
	msgs := []llm.Message{{Role: llm.RoleSystem, Content: "stable"}}
	for i := range 22 {
		msgs = append(msgs,
			llm.Message{Role: llm.RoleUser, Content: fmt.Sprintf("u%d", i)},
			llm.Message{Role: llm.RoleAssistant, Content: fmt.Sprintf("a%d", i)},
		)
	}
	req := &llm.Request{
		Model:    "anthropic/claude-sonnet-4-5",
		Cache:    llm.CacheConfig{Enabled: true},
		Messages: msgs,
	}
	body, _ := captureAnthropicBody(t, req)
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	n := strings.Count(string(raw), `"cache_control"`)
	if n < 3 || n > 4 {
		t.Errorf("cache_control count = %d, want 3 or 4 (system + lookback + rolling, max 4)", n)
	}
}
