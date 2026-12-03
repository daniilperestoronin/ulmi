package openai_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/daniilperestoronin/ulmi/internal/llm"
	"github.com/daniilperestoronin/ulmi/internal/llm/providers/openai"
)

// ── test helpers ──────────────────────────────────────────────────────────────

func newTestProvider(srv *httptest.Server) *openai.Provider {
	return openai.New(srv.URL, "test-key", openai.WithHTTPClient(srv.Client()))
}

func userReq(model, content string) *llm.Request {
	return &llm.Request{
		Model:    model,
		Messages: []llm.Message{{Role: llm.RoleUser, Content: content}},
	}
}

// openAIResponseJSON builds a minimal non-streaming OpenAI response body.
func openAIResponseJSON(model, content string) string {
	return fmt.Sprintf(`{
		"id":"chatcmpl-test",
		"model":%q,
		"choices":[{"message":{"role":"assistant","content":%q},"finish_reason":"stop","index":0}],
		"usage":{"prompt_tokens":10,"completion_tokens":5,"total_tokens":15}
	}`, model, content)
}

// openAIStreamChunks returns SSE lines for the given tokens, a finish chunk,
// a usage-only chunk (as with stream_options.include_usage), then [DONE].
func openAIStreamChunks(tokens ...string) string {
	var sb strings.Builder
	for i, tok := range tokens {
		finish := ""
		if i == len(tokens)-1 {
			finish = "stop"
		}
		chunk := fmt.Sprintf(`{"choices":[{"delta":{"content":%q},"finish_reason":%q,"index":0}]}`, tok, finish)
		sb.WriteString("data: " + chunk + "\n\n")
	}
	if len(tokens) == 0 {
		sb.WriteString(`data: {"choices":[{"delta":{},"finish_reason":"stop","index":0}]}` + "\n\n")
	}
	sb.WriteString(`data: {"choices":[],"usage":{"prompt_tokens":10,"completion_tokens":5,"total_tokens":15}}` + "\n\n")
	sb.WriteString("data: [DONE]\n\n")
	return sb.String()
}

// ── provider identity ─────────────────────────────────────────────────────────

func TestProvider_ID(t *testing.T) {
	p := openai.New("", "key")
	if p.ID() != "openai" {
		t.Errorf("expected ID 'openai', got %q", p.ID())
	}
}

func TestProvider_WithProviderID(t *testing.T) {
	p := openai.New("", "key", openai.WithProviderID("openrouter"))
	if p.ID() != "openrouter" {
		t.Errorf("expected ID 'openrouter', got %q", p.ID())
	}
}

func TestProvider_SupportsTools(t *testing.T) {
	if !openai.New("", "").SupportsTools() {
		t.Error("expected SupportsTools=true")
	}
}

// ── Send ──────────────────────────────────────────────────────────────────────

func TestProvider_Send_Success(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("expected POST, got %s", r.Method)
		}
		if !strings.HasSuffix(r.URL.Path, "/chat/completions") {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer test-key" {
			t.Errorf("missing or wrong Authorization header")
		}

		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, openAIResponseJSON("gpt-4o", "Hello from GPT"))
	}))
	defer srv.Close()

	p := newTestProvider(srv)
	resp, err := p.Send(context.Background(), userReq("openai/gpt-4o", "Hi"))
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	if resp.Content != "Hello from GPT" {
		t.Errorf("content: want %q, got %q", "Hello from GPT", resp.Content)
	}
	if resp.Usage.InputTokens != 10 || resp.Usage.OutputTokens != 5 {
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
		_, _ = fmt.Fprint(w, openAIResponseJSON("gpt-4o-mini", "ok"))
	}))
	defer srv.Close()

	p := newTestProvider(srv)
	_, _ = p.Send(context.Background(), userReq("openai/gpt-4o-mini", "hi"))

	if gotModel != "gpt-4o-mini" {
		t.Errorf("expected model sent to API to be 'gpt-4o-mini', got %q", gotModel)
	}
}

func TestProvider_Send_HTTPError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, `{"error":{"message":"invalid api key"}}`, http.StatusUnauthorized)
	}))
	defer srv.Close()

	p := newTestProvider(srv)
	_, err := p.Send(context.Background(), userReq("openai/gpt-4o", "hi"))
	if err == nil {
		t.Fatal("expected error for 401, got nil")
	}
	if !strings.Contains(err.Error(), "401") {
		t.Errorf("error should mention HTTP 401, got: %v", err)
	}
}

func TestProvider_Send_EmptyChoices(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{"choices":[],"model":"gpt-4o","usage":{}}`)
	}))
	defer srv.Close()

	p := newTestProvider(srv)
	_, err := p.Send(context.Background(), userReq("openai/gpt-4o", "hi"))
	if err == nil {
		t.Fatal("expected error for empty choices")
	}
}

// ── Stream ────────────────────────────────────────────────────────────────────

func TestProvider_Stream_Success(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		json.NewDecoder(r.Body).Decode(&body) //nolint:errcheck
		if stream, _ := body["stream"].(bool); !stream {
			t.Error("expected stream=true in request body")
		}

		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = fmt.Fprint(w, openAIStreamChunks("Hello", " ", "World"))
	}))
	defer srv.Close()

	p := newTestProvider(srv)
	req := userReq("openai/gpt-4o", "hi")
	req.Stream = true

	iter, err := p.Stream(context.Background(), req)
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

	if got := collected.String(); got != "Hello World" {
		t.Errorf("want %q, got %q", "Hello World", got)
	}
}

func TestProvider_Stream_IncludesUsage(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = fmt.Fprint(w, openAIStreamChunks("Hi"))
	}))
	defer srv.Close()

	iter, err := newTestProvider(srv).Stream(context.Background(), userReq("openai/gpt-4o", "hi"))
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
		if ev.Usage.InputTokens != 10 || ev.Usage.OutputTokens != 5 {
			t.Errorf("usage: want 10/5, got %+v", ev.Usage)
		}
		return
	}
}

func TestProvider_Stream_CacheAndReasoningDetails(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		var sb strings.Builder
		sb.WriteString(`data: {"choices":[{"delta":{"content":"ok"},"finish_reason":"stop","index":0}]}` + "\n\n")
		sb.WriteString(`data: {"choices":[],"usage":{"prompt_tokens":100,"completion_tokens":20,"total_tokens":120,"prompt_tokens_details":{"cached_tokens":40},"completion_tokens_details":{"reasoning_tokens":8}}}` + "\n\n")
		sb.WriteString("data: [DONE]\n\n")
		_, _ = fmt.Fprint(w, sb.String())
	}))
	defer srv.Close()

	iter, err := newTestProvider(srv).Stream(context.Background(), userReq("openai/o3", "hi"))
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
		// prompt_tokens includes cached; converter subtracts cached from input.
		if ev.Usage.InputTokens != 60 || ev.Usage.CacheReadTokens != 40 {
			t.Errorf("input/cache: got in=%d cache=%d, want 60/40",
				ev.Usage.InputTokens, ev.Usage.CacheReadTokens)
		}
		if ev.Usage.OutputTokens != 20 || ev.Usage.ReasoningTokens != 8 {
			t.Errorf("output/reasoning: got %+v", ev.Usage)
		}
		return
	}
}

func TestProvider_Send_CacheAndReasoningDetails(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{
			"model":"o3",
			"choices":[{"message":{"role":"assistant","content":"ok"},"finish_reason":"stop","index":0}],
			"usage":{"prompt_tokens":100,"completion_tokens":20,"total_tokens":120,
				"prompt_tokens_details":{"cached_tokens":40},
				"completion_tokens_details":{"reasoning_tokens":8}}
		}`)
	}))
	defer srv.Close()

	resp, err := newTestProvider(srv).Send(context.Background(), userReq("openai/o3", "hi"))
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	if resp.Usage.InputTokens != 60 || resp.Usage.CacheReadTokens != 40 {
		t.Errorf("usage: %+v", resp.Usage)
	}
	if resp.Usage.ReasoningTokens != 8 {
		t.Errorf("reasoning: want 8, got %d", resp.Usage.ReasoningTokens)
	}
}

func TestProvider_Stream_DoneSignal(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer srv.Close()

	iter, err := newTestProvider(srv).Stream(context.Background(), userReq("openai/gpt-4o", "hi"))
	if err != nil {
		t.Fatal(err)
	}
	defer iter.Close() //nolint:errcheck

	ev, err := iter.Next(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if ev.Type != llm.EventDone {
		t.Errorf("expected EventDone, got %v", ev.Type)
	}
}

func TestProvider_Stream_ContextCancelled(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Block until context is cancelled.
		<-r.Context().Done()
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer srv.Close()

	ctx, cancel := context.WithCancel(context.Background())
	cancel() // cancel immediately

	_, err := newTestProvider(srv).Stream(ctx, userReq("openai/gpt-4o", "hi"))
	if err == nil {
		t.Error("expected error for cancelled context")
	}
}

// ── Reasoning (o3/o4-mini) ────────────────────────────────────────────────────

func TestProvider_Send_ReasoningContent(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{
			"id":"chatcmpl-test",
			"model":"o3",
			"choices":[{"message":{"role":"assistant","content":"42","reasoning_content":"Let me think step by step…"},"finish_reason":"stop","index":0}],
			"usage":{"prompt_tokens":15,"completion_tokens":20,"total_tokens":35}
		}`)
	}))
	defer srv.Close()

	resp, err := newTestProvider(srv).Send(context.Background(), userReq("openai/o3", "What is the answer?"))
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	if resp.Content != "42" {
		t.Errorf("content: want %q, got %q", "42", resp.Content)
	}
	if resp.ThinkingContent != "Let me think step by step…" {
		t.Errorf("thinking: want %q, got %q", "Let me think step by step…", resp.ThinkingContent)
	}
}

func TestProvider_Send_ReasoningEffort(t *testing.T) {
	tests := []struct {
		name   string
		budget int
		want   string
	}{
		{"low", 2048, "low"},
		{"medium", 4096, "medium"},
		{"high", 10000, "high"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var gotBody map[string]any
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				json.NewDecoder(r.Body).Decode(&gotBody) //nolint:errcheck
				w.Header().Set("Content-Type", "application/json")
				_, _ = fmt.Fprint(w, openAIResponseJSON("o3", "ok"))
			}))
			defer srv.Close()

			req := userReq("openai/o3", "think")
			req.ThinkingBudget = tt.budget
			_, _ = newTestProvider(srv).Send(context.Background(), req)

			got, _ := gotBody["reasoning_effort"].(string)
			if got != tt.want {
				t.Errorf("reasoning_effort: want %q, got %q", tt.want, got)
			}
		})
	}
}

func TestProvider_Stream_ReasoningContent(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		var sb strings.Builder
		sb.WriteString(`data: {"choices":[{"delta":{"reasoning_content":"thinking…"},"finish_reason":"","index":0}]}` + "\n\n")
		sb.WriteString(`data: {"choices":[{"delta":{"content":"answer"},"finish_reason":"","index":0}]}` + "\n\n")
		sb.WriteString("data: [DONE]\n\n")
		_, _ = fmt.Fprint(w, sb.String())
	}))
	defer srv.Close()

	iter, err := newTestProvider(srv).Stream(context.Background(), userReq("openai/o3", "hi"))
	if err != nil {
		t.Fatalf("Stream: %v", err)
	}
	defer iter.Close() //nolint:errcheck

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
			if got := thinking.String(); got != "thinking…" {
				t.Errorf("thinking: want %q, got %q", "thinking…", got)
			}
			if got := text.String(); got != "answer" {
				t.Errorf("text: want %q, got %q", "answer", got)
			}
			return
		}
	}
}

// ── Models ────────────────────────────────────────────────────────────────────

func TestProvider_IsNotCataloger(t *testing.T) {
	t.Parallel()
	var p llm.Provider = openai.New("", "key")
	if _, ok := p.(llm.Cataloger); ok {
		t.Fatal("openai.Provider must not implement llm.Cataloger")
	}
}

func TestWithHTTPClient_InjectsClient(t *testing.T) {
	t.Parallel()
	var hits int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, openAIResponseJSON("gpt-4.1", "ok"))
	}))
	t.Cleanup(srv.Close)

	c := srv.Client()
	base := c.Transport
	c.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		hits++
		return base.RoundTrip(r)
	})
	p := openai.New(srv.URL, "test-key", openai.WithHTTPClient(c))
	if _, err := p.Send(t.Context(), userReq("gpt-4.1", "hi")); err != nil {
		t.Fatalf("Send: %v", err)
	}
	if hits == 0 {
		t.Fatal("WithHTTPClient did not use the injected client")
	}
}

func TestWithHTTPClient_NilKeepsDefault(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, openAIResponseJSON("gpt-4.1", "ok"))
	}))
	t.Cleanup(srv.Close)

	p := openai.New(srv.URL, "test-key", openai.WithHTTPClient(nil))
	if _, err := p.Send(t.Context(), userReq("gpt-4.1", "hi")); err != nil {
		t.Fatalf("nil WithHTTPClient broke the default client: %v", err)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestProvider_Send_PromptCacheKeyWhenEnabled(t *testing.T) {
	var body map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, openAIResponseJSON("gpt-4.1", "ok"))
	}))
	defer srv.Close()

	req := &llm.Request{
		Model: "openai/gpt-4.1",
		Cache: llm.CacheConfig{Enabled: true, Key: "sess-1"},
		Messages: []llm.Message{
			{Role: llm.RoleSystem, Content: "stable"},
			{Role: llm.RoleUser, Content: "hi"},
		},
	}
	if _, err := newTestProvider(srv).Send(context.Background(), req); err != nil {
		t.Fatalf("Send: %v", err)
	}
	if got, _ := body["prompt_cache_key"].(string); got != "sess-1" {
		t.Errorf("prompt_cache_key: want sess-1, got %v", body["prompt_cache_key"])
	}
}

func TestProvider_Send_PromptCacheKeyOmittedWhenDisabled(t *testing.T) {
	var body map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewDecoder(r.Body).Decode(&body) //nolint:errcheck
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, openAIResponseJSON("gpt-4.1", "ok"))
	}))
	defer srv.Close()

	if _, err := newTestProvider(srv).Send(context.Background(), userReq("openai/gpt-4.1", "hi")); err != nil {
		t.Fatalf("Send: %v", err)
	}
	if _, ok := body["prompt_cache_key"]; ok {
		t.Errorf("disabled cache must omit prompt_cache_key, got %v", body["prompt_cache_key"])
	}
}

func TestProvider_Stream_ParseError(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprint(w, "data: {not-json}\n\n")
	}))
	t.Cleanup(srv.Close)

	iter, err := newTestProvider(srv).Stream(t.Context(), userReq("gpt-4.1", "hi"))
	if err != nil {
		t.Fatalf("Stream: %v", err)
	}
	t.Cleanup(func() { _ = iter.Close() })

	_, err = iter.Next(t.Context())
	if err == nil {
		t.Fatal("Next: want parse error")
	}
	if !strings.Contains(err.Error(), "parse chunk") {
		t.Fatalf("Next: %v, want parse chunk", err)
	}
}

func TestProvider_Stream_NextCanceled(t *testing.T) {
	t.Parallel()

	hang := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
		<-r.Context().Done()
	}))
	t.Cleanup(hang.Close)

	t.Run("already_canceled", func(t *testing.T) {
		t.Parallel()
		iter, err := newTestProvider(hang).Stream(t.Context(), userReq("gpt-4.1", "hi"))
		if err != nil {
			t.Fatalf("Stream: %v", err)
		}
		t.Cleanup(func() { _ = iter.Close() })

		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		_, err = iter.Next(ctx)
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("Next: %v, want context.Canceled", err)
		}
	})

	t.Run("canceled_during_read", func(t *testing.T) {
		t.Parallel()
		ctx, cancel := context.WithCancel(t.Context())
		t.Cleanup(cancel)

		iter, err := newTestProvider(hang).Stream(ctx, userReq("gpt-4.1", "hi"))
		if err != nil {
			t.Fatalf("Stream: %v", err)
		}
		t.Cleanup(func() { _ = iter.Close() })

		done := make(chan error, 1)
		go func() {
			_, nextErr := iter.Next(ctx)
			done <- nextErr
		}()
		cancel()
		select {
		case nextErr := <-done:
			if !errors.Is(nextErr, context.Canceled) {
				t.Fatalf("Next: %v, want context.Canceled", nextErr)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("Next did not return after cancel")
		}
	})
}
