package ollama_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/llm"
	"github.com/daniilperestoronin/ulmi/internal/llm/providers/ollama"
)

// mockOllamaServer returns a test server that simulates Ollama's /api/chat and /api/tags.
func mockOllamaServer(t *testing.T, streamChunks []string) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/tags":
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(map[string]interface{}{ //nolint:errcheck
				"models": []map[string]interface{}{
					{"name": "qwen3", "size": 1234567},
					{"name": "llama3.2", "size": 2345678},
				},
			})

		case "/api/chat":
			var reqBody map[string]interface{}
			json.NewDecoder(r.Body).Decode(&reqBody) //nolint:errcheck

			w.Header().Set("Content-Type", "application/x-ndjson")
			flusher, _ := w.(http.Flusher)

			for i, chunk := range streamChunks {
				_, _ = fmt.Fprint(w, chunk+"\n")
				if flusher != nil {
					flusher.Flush()
				}
				_ = i
			}

		default:
			http.NotFound(w, r)
		}
	}))
}

func streamingChunks(words []string) []string {
	chunks := make([]string, 0, len(words)+1)
	for _, w := range words {
		data, _ := json.Marshal(map[string]interface{}{
			"model":   "qwen3",
			"message": map[string]string{"role": "assistant", "content": w},
			"done":    false,
		})
		chunks = append(chunks, string(data))
	}
	// final done chunk
	data, _ := json.Marshal(map[string]interface{}{
		"model":             "qwen3",
		"message":           map[string]string{"role": "assistant", "content": ""},
		"done":              true,
		"prompt_eval_count": 5,
		"eval_count":        10,
	})
	chunks = append(chunks, string(data))
	return chunks
}

// ── Send ──────────────────────────────────────────────────────────────────────

func TestProvider_Send_Success(t *testing.T) {
	// For non-streaming Send, mock returns a single complete chunk.
	singleResp, _ := json.Marshal(map[string]interface{}{
		"model":             "qwen3",
		"message":           map[string]string{"role": "assistant", "content": "Hello world"},
		"done":              true,
		"prompt_eval_count": 5,
		"eval_count":        10,
	})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write(singleResp) //nolint:errcheck
	}))
	defer srv.Close()

	p := ollama.New(srv.URL)
	resp, err := p.Send(context.Background(), &llm.Request{
		Model:    "qwen3",
		Messages: []llm.Message{{Role: llm.RoleUser, Content: "Hi"}},
	})
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	if resp.Content != "Hello world" {
		t.Errorf("content: want %q, got %q", "Hello world", resp.Content)
	}
	if resp.Usage.InputTokens != 5 {
		t.Errorf("input_tokens: want 5, got %d", resp.Usage.InputTokens)
	}
	if resp.Usage.OutputTokens != 10 {
		t.Errorf("output_tokens: want 10, got %d", resp.Usage.OutputTokens)
	}
}

func TestProvider_Send_HTTPError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "model not found", http.StatusNotFound)
	}))
	defer srv.Close()

	p := ollama.New(srv.URL)
	_, err := p.Send(context.Background(), &llm.Request{
		Model:    "nonexistent",
		Messages: []llm.Message{{Role: llm.RoleUser, Content: "Hi"}},
	})
	if err == nil {
		t.Fatal("expected error for HTTP 404")
	}
	if !strings.Contains(err.Error(), "404") {
		t.Errorf("error should mention 404, got: %v", err)
	}
}

func TestProvider_Send_Unreachable(t *testing.T) {
	p := ollama.New("http://127.0.0.1:19999") // nothing listening there
	_, err := p.Send(context.Background(), &llm.Request{
		Model:    "qwen3",
		Messages: []llm.Message{{Role: llm.RoleUser, Content: "Hi"}},
	})
	if err == nil {
		t.Fatal("expected error when Ollama is unreachable")
	}
}

// ── Stream ────────────────────────────────────────────────────────────────────

func TestProvider_Stream_Success(t *testing.T) {
	words := []string{"Hello", " ", "world", "!"}
	srv := mockOllamaServer(t, streamingChunks(words))
	defer srv.Close()

	p := ollama.New(srv.URL)
	iter, err := p.Stream(context.Background(), &llm.Request{
		Model:    "qwen3",
		Messages: []llm.Message{{Role: llm.RoleUser, Content: "Hi"}},
	})
	if err != nil {
		t.Fatalf("Stream: %v", err)
	}
	defer func() { _ = iter.Close() }()

	var got strings.Builder
	var finalUsage *llm.Usage
	for {
		ev, err := iter.Next(t.Context())
		if err != nil {
			t.Fatalf("Next: %v", err)
		}
		switch ev.Type {
		case llm.EventTextDelta:
			got.WriteString(ev.Content)
		case llm.EventDone:
			finalUsage = ev.Usage
			goto done
		}
	}
done:
	if got.String() != strings.Join(words, "") {
		t.Errorf("streamed content: want %q, got %q", strings.Join(words, ""), got.String())
	}
	if finalUsage == nil {
		t.Fatal("expected usage in EventDone")
	} else if finalUsage.OutputTokens != 10 {
		t.Errorf("output_tokens: want 10, got %d", finalUsage.OutputTokens)
	}
}

func TestProvider_Stream_ModelNameStripsPrefix(t *testing.T) {
	var capturedModel string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]interface{}
		json.NewDecoder(r.Body).Decode(&body) //nolint:errcheck
		capturedModel, _ = body["model"].(string)

		chunk, _ := json.Marshal(map[string]interface{}{
			"model":   capturedModel,
			"message": map[string]string{"role": "assistant", "content": "hi"},
			"done":    true,
		})
		_, _ = w.Write(chunk)
		_, _ = fmt.Fprintln(w)
	}))
	defer srv.Close()

	p := ollama.New(srv.URL)
	iter, err := p.Stream(context.Background(), &llm.Request{
		Model:    "ollama/qwen3", // full ID with prefix
		Messages: []llm.Message{{Role: llm.RoleUser, Content: "Hi"}},
	})
	if err != nil {
		t.Fatalf("Stream: %v", err)
	}
	defer func() { _ = iter.Close() }()

	// Drain the stream.
	for {
		ev, err := iter.Next(t.Context())
		if err != nil || ev.Type == llm.EventDone {
			break
		}
	}

	if capturedModel != "qwen3" {
		t.Errorf("model sent to Ollama: want %q, got %q", "qwen3", capturedModel)
	}
}

// ── Models / auto-detection ───────────────────────────────────────────────────

func TestProvider_ListModels_Success(t *testing.T) {
	srv := mockOllamaServer(t, nil)
	defer srv.Close()

	p := ollama.New(srv.URL, ollama.WithHTTPClient(srv.Client()))
	models, err := p.ListModels(t.Context())
	if err != nil {
		t.Fatalf("ListModels: %v", err)
	}

	if len(models) != 2 {
		t.Fatalf("models: want 2, got %d", len(models))
	}
	if models[0].Provider != "ollama" {
		t.Errorf("provider: want %q, got %q", "ollama", models[0].Provider)
	}
	// IDs should be "ollama/name"
	for _, m := range models {
		if !strings.HasPrefix(m.ID, "ollama/") {
			t.Errorf("model ID %q should start with 'ollama/'", m.ID)
		}
	}
}

func TestProvider_ListModels_OllamaDown(t *testing.T) {
	p := ollama.New("http://127.0.0.1:19999")
	_, err := p.ListModels(t.Context())
	if err == nil {
		t.Fatal("ListModels: want error when unreachable")
	}
}

func TestProvider_ListModels_Canceled(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err := ollama.New("http://127.0.0.1:19999").ListModels(ctx)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("ListModels: %v, want context.Canceled", err)
	}
}

func TestProvider_IsCataloger(t *testing.T) {
	t.Parallel()
	var p llm.Provider = ollama.New("")
	if _, ok := p.(llm.Cataloger); !ok {
		t.Fatal("ollama.Provider must implement llm.Cataloger")
	}
}

func TestProvider_IsAvailable(t *testing.T) {
	srv := mockOllamaServer(t, nil)
	defer srv.Close()

	p := ollama.New(srv.URL)
	if !p.IsAvailable(context.Background()) {
		t.Error("IsAvailable: should return true when server is up")
	}
}

func TestProvider_IsAvailable_Down(t *testing.T) {
	p := ollama.New("http://127.0.0.1:19999")
	if p.IsAvailable(context.Background()) {
		t.Error("IsAvailable: should return false when server is down")
	}
}

func TestProvider_ID(t *testing.T) {
	p := ollama.New("")
	if p.ID() != "ollama" {
		t.Errorf("ID: want %q, got %q", "ollama", p.ID())
	}
}

// ── Tool call support ─────────────────────────────────────────────────────────

func TestProvider_Send_ToolCallsInResponse(t *testing.T) {
	resp, _ := json.Marshal(map[string]interface{}{
		"model": "qwen3",
		"message": map[string]interface{}{
			"role":    "assistant",
			"content": "",
			"tool_calls": []map[string]interface{}{
				{"function": map[string]interface{}{
					"name":      "write",
					"arguments": map[string]string{"path": "/tmp/x.txt", "content": "hi"},
				}},
			},
		},
		"done":              true,
		"prompt_eval_count": 10,
		"eval_count":        5,
	})

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write(resp) //nolint:errcheck
	}))
	defer srv.Close()

	p := ollama.New(srv.URL)
	got, err := p.Send(context.Background(), &llm.Request{
		Model:    "qwen3",
		Messages: []llm.Message{{Role: llm.RoleUser, Content: "create a file"}},
		Tools: []llm.ToolDefinition{{
			Name:        "write",
			Description: "Write a file",
			Parameters:  json.RawMessage(`{"type":"object","properties":{}}`),
		}},
	})
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	if len(got.ToolCalls) != 1 {
		t.Fatalf("tool_calls: want 1, got %d", len(got.ToolCalls))
	}
	if got.ToolCalls[0].Name != "write" {
		t.Errorf("tool name: want %q, got %q", "write", got.ToolCalls[0].Name)
	}
}

func TestProvider_buildRequest_ToolDefinitionsAreSent(t *testing.T) {
	var capturedBody map[string]interface{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewDecoder(r.Body).Decode(&capturedBody) //nolint:errcheck
		chunk, _ := json.Marshal(map[string]interface{}{
			"message": map[string]string{"role": "assistant", "content": "ok"},
			"done":    true,
		})
		w.Write(chunk) //nolint:errcheck
		_, _ = fmt.Fprintln(w)
	}))
	defer srv.Close()

	p := ollama.New(srv.URL)
	iter, err := p.Stream(context.Background(), &llm.Request{
		Model:    "qwen3",
		Messages: []llm.Message{{Role: llm.RoleUser, Content: "hi"}},
		Tools: []llm.ToolDefinition{{
			Name:        "read",
			Description: "Read a file",
			Parameters:  json.RawMessage(`{"type":"object","properties":{}}`),
		}},
	})
	if err != nil {
		t.Fatalf("Stream: %v", err)
	}
	defer func() { _ = iter.Close() }()
	for {
		ev, err := iter.Next(t.Context())
		if err != nil || ev.Type == llm.EventDone {
			break
		}
	}

	tools, ok := capturedBody["tools"]
	if !ok {
		t.Fatal("tools field missing from request body")
	}
	toolList, _ := tools.([]interface{})
	if len(toolList) != 1 {
		t.Fatalf("tools in request: want 1, got %d", len(toolList))
	}
}

func TestProvider_buildRequest_SendsNumCtx(t *testing.T) {
	var capturedBody map[string]interface{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewDecoder(r.Body).Decode(&capturedBody) //nolint:errcheck
		chunk, _ := json.Marshal(map[string]interface{}{
			"message": map[string]string{"role": "assistant", "content": "ok"},
			"done":    true,
		})
		w.Write(chunk) //nolint:errcheck
		_, _ = fmt.Fprintln(w)
	}))
	defer srv.Close()

	p := ollama.New(srv.URL)
	_, err := p.Send(context.Background(), &llm.Request{
		Model:         "qwen3",
		Messages:      []llm.Message{{Role: llm.RoleUser, Content: "hi"}},
		MaxTokens:     8192,
		ContextWindow: 40000,
	})
	if err != nil {
		t.Fatalf("Send: %v", err)
	}

	opts, ok := capturedBody["options"].(map[string]interface{})
	if !ok {
		t.Fatalf("options missing: %+v", capturedBody)
	}
	if got := int(opts["num_ctx"].(float64)); got != 40000 {
		t.Errorf("num_ctx = %d, want 40000", got)
	}
	if got := int(opts["num_predict"].(float64)); got != 8192 {
		t.Errorf("num_predict = %d, want 8192", got)
	}
}

func TestProvider_Stream_FallsBackWhenToolsNotSupported(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		var body map[string]interface{}
		json.NewDecoder(r.Body).Decode(&body) //nolint:errcheck

		if _, hasTools := body["tools"]; hasTools {
			// Simulate a model that rejects tool requests.
			http.Error(w, `{"error":"registry.ollama.ai/library/smollm2:135m does not support tools"}`, http.StatusBadRequest)
			return
		}
		// Retry without tools succeeds — send content then done (as real Ollama does).
		flusher, _ := w.(http.Flusher)
		text, _ := json.Marshal(map[string]interface{}{
			"message": map[string]string{"role": "assistant", "content": "hello"},
			"done":    false,
		})
		w.Write(text) //nolint:errcheck
		_, _ = fmt.Fprintln(w)
		if flusher != nil {
			flusher.Flush()
		}
		done, _ := json.Marshal(map[string]interface{}{
			"message": map[string]string{"role": "assistant", "content": ""},
			"done":    true,
		})
		w.Write(done) //nolint:errcheck
		_, _ = fmt.Fprintln(w)
	}))
	defer srv.Close()

	p := ollama.New(srv.URL)
	iter, err := p.Stream(context.Background(), &llm.Request{
		Model:    "smollm2:135m",
		Messages: []llm.Message{{Role: llm.RoleUser, Content: "hi"}},
		Tools: []llm.ToolDefinition{{
			Name:        "read",
			Description: "read a file",
			Parameters:  json.RawMessage(`{"type":"object","properties":{}}`),
		}},
	})
	if err != nil {
		t.Fatalf("Stream: %v", err)
	}
	defer func() { _ = iter.Close() }()

	var content string
	for {
		ev, err := iter.Next(t.Context())
		if err != nil {
			t.Fatalf("Next: %v", err)
		}
		if ev.Type == llm.EventTextDelta {
			content += ev.Content
		}
		if ev.Type == llm.EventDone {
			break
		}
	}
	if calls != 2 {
		t.Errorf("expected 2 HTTP calls (first with tools, retry without), got %d", calls)
	}
	if content != "hello" {
		t.Errorf("content: want %q, got %q", "hello", content)
	}
}

func TestProvider_Send_ToolsNotSupported_IsSentinel(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, `{"error":"smollm2:135m does not support tools"}`, http.StatusBadRequest)
	}))
	defer srv.Close()

	p := ollama.New(srv.URL)
	_, err := p.Send(t.Context(), &llm.Request{
		Model:    "smollm2:135m",
		Messages: []llm.Message{{Role: llm.RoleUser, Content: "hi"}},
	})
	if !errors.Is(err, ollama.ErrToolsNotSupported) {
		t.Fatalf("Send err = %v, want ErrToolsNotSupported", err)
	}
}

// TestProvider_Stream_ToolCallsInNonDoneChunk covers the qwen3-coder pattern
// where tool_calls appear in a non-done chunk followed by an empty done chunk.
func TestProvider_Stream_ToolCallsInNonDoneChunk(t *testing.T) {
	// Chunk 1: tool_calls present, done=false (qwen3-coder style)
	chunk1, _ := json.Marshal(map[string]interface{}{
		"model": "qwen3-coder",
		"message": map[string]interface{}{
			"role":    "assistant",
			"content": "",
			"tool_calls": []map[string]interface{}{
				{"id": "call_abc123", "function": map[string]interface{}{
					"index":     0,
					"name":      "write",
					"arguments": map[string]string{"path": "/tmp/x.txt", "content": "hi"},
				}},
			},
		},
		"done": false,
	})
	// Chunk 2: done=true, no tool_calls
	chunk2, _ := json.Marshal(map[string]interface{}{
		"model":             "qwen3-coder",
		"message":           map[string]string{"role": "assistant", "content": ""},
		"done":              true,
		"prompt_eval_count": 10,
		"eval_count":        5,
	})

	srv := mockOllamaServer(t, []string{string(chunk1), string(chunk2)})
	defer srv.Close()

	p := ollama.New(srv.URL)
	iter, err := p.Stream(context.Background(), &llm.Request{
		Model:    "qwen3-coder",
		Messages: []llm.Message{{Role: llm.RoleUser, Content: "create a file"}},
	})
	if err != nil {
		t.Fatalf("Stream: %v", err)
	}
	defer func() { _ = iter.Close() }()

	var toolCalls []llm.ToolCall
	for {
		ev, err := iter.Next(t.Context())
		if err != nil {
			t.Fatalf("Next: %v", err)
		}
		if ev.Type == llm.EventDone {
			toolCalls = ev.ToolCalls
			break
		}
	}
	if len(toolCalls) != 1 {
		t.Fatalf("tool_calls in EventDone: want 1, got %d", len(toolCalls))
	}
	if toolCalls[0].Name != "write" {
		t.Errorf("tool name: want %q, got %q", "write", toolCalls[0].Name)
	}
	if toolCalls[0].ID != "call_abc123" {
		t.Errorf("tool ID: want %q, got %q", "call_abc123", toolCalls[0].ID)
	}
}

func TestProvider_Stream_ToolCallsInDoneChunk(t *testing.T) {
	chunks := []string{}
	// Text delta
	delta, _ := json.Marshal(map[string]interface{}{
		"message": map[string]string{"role": "assistant", "content": ""},
		"done":    false,
	})
	chunks = append(chunks, string(delta))
	// Done chunk with tool_calls
	done, _ := json.Marshal(map[string]interface{}{
		"model": "qwen3",
		"message": map[string]interface{}{
			"role":    "assistant",
			"content": "",
			"tool_calls": []map[string]interface{}{
				{"function": map[string]interface{}{
					"name":      "read",
					"arguments": map[string]string{"path": "/tmp/x.txt"},
				}},
			},
		},
		"done":              true,
		"prompt_eval_count": 3,
		"eval_count":        7,
	})
	chunks = append(chunks, string(done))

	srv := mockOllamaServer(t, chunks)
	defer srv.Close()

	p := ollama.New(srv.URL)
	iter, err := p.Stream(context.Background(), &llm.Request{
		Model:    "qwen3",
		Messages: []llm.Message{{Role: llm.RoleUser, Content: "read the file"}},
	})
	if err != nil {
		t.Fatalf("Stream: %v", err)
	}
	defer func() { _ = iter.Close() }()

	var toolCalls []llm.ToolCall
	for {
		ev, err := iter.Next(t.Context())
		if err != nil {
			t.Fatalf("Next: %v", err)
		}
		if ev.Type == llm.EventDone {
			toolCalls = ev.ToolCalls
			break
		}
	}
	if len(toolCalls) != 1 {
		t.Fatalf("tool_calls in EventDone: want 1, got %d", len(toolCalls))
	}
	if toolCalls[0].Name != "read" {
		t.Errorf("tool name: want %q, got %q", "read", toolCalls[0].Name)
	}
}

func TestProvider_Stream_XMLToolCallsFallback(t *testing.T) {
	xmlText := "Checking the directory.\n\n<function=ls>\n<parameter=path>\n.\n</parameter>\n</function>\n</tool_call>"
	// Build per-rune chunks — streamingChunks splits by words, not suitable for XML.
	var chunks []string
	for _, ch := range xmlText {
		data, _ := json.Marshal(map[string]interface{}{
			"model":   "qwen3-coder",
			"message": map[string]string{"role": "assistant", "content": string(ch)},
			"done":    false,
		})
		chunks = append(chunks, string(data))
	}
	done, _ := json.Marshal(map[string]interface{}{
		"model":             "qwen3-coder",
		"message":           map[string]string{"role": "assistant", "content": ""},
		"done":              true,
		"prompt_eval_count": 10,
		"eval_count":        20,
	})
	chunks = append(chunks, string(done))

	srv := mockOllamaServer(t, chunks)
	defer srv.Close()

	p := ollama.New(srv.URL)
	iter, err := p.Stream(context.Background(), &llm.Request{
		Model:    "qwen3-coder",
		Messages: []llm.Message{{Role: llm.RoleUser, Content: "list files"}},
	})
	if err != nil {
		t.Fatalf("Stream: %v", err)
	}
	defer func() { _ = iter.Close() }()

	var toolCalls []llm.ToolCall
	var cleanText string
	for {
		ev, err := iter.Next(t.Context())
		if err != nil {
			t.Fatalf("Next: %v", err)
		}
		if ev.Type == llm.EventDone {
			toolCalls = ev.ToolCalls
			cleanText = ev.Content
			break
		}
	}
	if len(toolCalls) != 1 {
		t.Fatalf("tool_calls: want 1, got %d", len(toolCalls))
	}
	if toolCalls[0].Name != "ls" {
		t.Errorf("tool name: want %q, got %q", "ls", toolCalls[0].Name)
	}
	if cleanText != "Checking the directory." {
		t.Errorf("clean text: want %q, got %q", "Checking the directory.", cleanText)
	}
}

// ── Thinking (inline <think> tags) ────────────────────────────────────────────

func TestProvider_Send_ThinkingExtracted(t *testing.T) {
	content := "<think>\nLet me reason…\n</think>\nThe answer is 42."
	singleResp, _ := json.Marshal(map[string]interface{}{
		"model":             "qwen3",
		"message":           map[string]string{"role": "assistant", "content": content},
		"done":              true,
		"prompt_eval_count": 5,
		"eval_count":        15,
	})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write(singleResp) //nolint:errcheck
	}))
	defer srv.Close()

	p := ollama.New(srv.URL)
	resp, err := p.Send(context.Background(), &llm.Request{
		Model:    "qwen3",
		Messages: []llm.Message{{Role: llm.RoleUser, Content: "think"}},
	})
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	if resp.ThinkingContent != "\nLet me reason…\n" {
		t.Errorf("thinking: want %q, got %q", "\nLet me reason…\n", resp.ThinkingContent)
	}
	if resp.Content != "\nThe answer is 42." {
		t.Errorf("content: want %q, got %q", "\nThe answer is 42.", resp.Content)
	}
}

func TestProvider_Stream_ThinkingEmitsEvents(t *testing.T) {
	chunks := []string{}
	// Thinking token
	for _, tok := range []string{"<think>", "reasoning", "</think>", "answer"} {
		data, _ := json.Marshal(map[string]interface{}{
			"model":   "qwen3",
			"message": map[string]string{"role": "assistant", "content": tok},
			"done":    false,
		})
		chunks = append(chunks, string(data))
	}
	done, _ := json.Marshal(map[string]interface{}{
		"model":             "qwen3",
		"message":           map[string]string{"role": "assistant", "content": ""},
		"done":              true,
		"prompt_eval_count": 5,
		"eval_count":        10,
	})
	chunks = append(chunks, string(done))

	srv := mockOllamaServer(t, chunks)
	defer srv.Close()

	p := ollama.New(srv.URL)
	iter, err := p.Stream(context.Background(), &llm.Request{
		Model:    "qwen3",
		Messages: []llm.Message{{Role: llm.RoleUser, Content: "think"}},
	})
	if err != nil {
		t.Fatalf("Stream: %v", err)
	}
	defer func() { _ = iter.Close() }()

	var thinking, text strings.Builder
	for {
		ev, err := iter.Next(t.Context())
		if err != nil {
			t.Fatalf("Next: %v", err)
		}
		switch ev.Type {
		case llm.EventThinkingDelta:
			thinking.WriteString(ev.Content)
		case llm.EventTextDelta:
			text.WriteString(ev.Content)
		case llm.EventDone:
			if got := thinking.String(); got != "reasoning" {
				t.Errorf("thinking: want %q, got %q", "reasoning", got)
			}
			if got := text.String(); got != "answer" {
				t.Errorf("text: want %q, got %q", "answer", got)
			}
			return
		}
	}
}

func TestProvider_Send_XMLToolCallsFallback(t *testing.T) {
	xmlContent := "<function=read>\n<parameter=path>main.go</parameter>\n</function>\n</tool_call>"
	singleResp, _ := json.Marshal(map[string]interface{}{
		"model":             "qwen3-coder",
		"message":           map[string]string{"role": "assistant", "content": xmlContent},
		"done":              true,
		"prompt_eval_count": 5,
		"eval_count":        10,
	})
	srv := mockOllamaServer(t, []string{string(singleResp)})
	defer srv.Close()

	p := ollama.New(srv.URL)
	resp, err := p.Send(context.Background(), &llm.Request{
		Model:    "qwen3-coder",
		Messages: []llm.Message{{Role: llm.RoleUser, Content: "read main.go"}},
	})
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	if len(resp.ToolCalls) != 1 {
		t.Fatalf("tool_calls: want 1, got %d", len(resp.ToolCalls))
	}
	if resp.ToolCalls[0].Name != "read" {
		t.Errorf("tool name: want %q, got %q", "read", resp.ToolCalls[0].Name)
	}
	if resp.Content != "" {
		t.Errorf("content: want empty after strip, got %q", resp.Content)
	}
}

func TestProvider_Send_PreservesToolAndMessageOrder(t *testing.T) {
	var body map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/chat" {
			http.NotFound(w, r)
			return
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{"model":"qwen3","message":{"role":"assistant","content":"ok"},"done":true,"prompt_eval_count":1,"eval_count":1}`)
	}))
	defer srv.Close()

	req := &llm.Request{
		Model: "ollama/qwen3",
		Cache: llm.CacheConfig{Enabled: true},
		Messages: []llm.Message{
			{Role: llm.RoleSystem, Content: "stable"},
			{Role: llm.RoleUser, Content: "hi"},
		},
		Tools: []llm.ToolDefinition{
			{Name: "read", Parameters: json.RawMessage(`{}`)},
			{Name: "bash", Parameters: json.RawMessage(`{}`)},
		},
	}
	if _, err := ollama.New(srv.URL).Send(context.Background(), req); err != nil {
		t.Fatalf("Send: %v", err)
	}
	msgs, _ := body["messages"].([]any)
	if len(msgs) != 2 {
		t.Fatalf("messages: want 2, got %d", len(msgs))
	}
	first, _ := msgs[0].(map[string]any)
	if first["role"] != "system" || first["content"] != "stable" {
		t.Errorf("first message: %#v", first)
	}
	tools, _ := body["tools"].([]any)
	if len(tools) != 2 {
		t.Fatalf("tools: want 2, got %d", len(tools))
	}
	t0, _ := tools[0].(map[string]any)
	fn, _ := t0["function"].(map[string]any)
	if fn["name"] != "read" {
		t.Errorf("tools[0] name: want read, got %#v", fn)
	}
}
