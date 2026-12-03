package gemini_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/llm"
	"github.com/daniilperestoronin/ulmi/internal/llm/providers/gemini"
)

func newProvider(srv *httptest.Server) *gemini.Provider {
	return gemini.New(srv.URL, "test-key", gemini.WithHTTPClient(srv.Client()))
}

func userReq(model string) *llm.Request {
	return &llm.Request{
		Model:    model,
		Messages: []llm.Message{{Role: llm.RoleUser, Content: "Hi"}},
	}
}

func generateResponseJSON(text string) string {
	return fmt.Sprintf(`{
		"candidates":[{
			"content":{"role":"model","parts":[{"text":%q}]},
			"finishReason":"STOP"
		}],
		"usageMetadata":{"promptTokenCount":10,"candidatesTokenCount":6,"totalTokenCount":16}
	}`, text)
}

func streamChunks(tokens ...string) string {
	var sb strings.Builder
	for _, tok := range tokens {
		chunk := fmt.Sprintf(`{"candidates":[{"content":{"role":"model","parts":[{"text":%q}]}}]}`, tok)
		sb.WriteString("data: " + chunk + "\n\n")
	}
	sb.WriteString(`data: {"usageMetadata":{"promptTokenCount":10,"candidatesTokenCount":6,"totalTokenCount":16}}` + "\n\n")
	return sb.String()
}

func TestProvider_ID(t *testing.T) {
	p := gemini.New("", "key")
	if p.ID() != "gemini" {
		t.Errorf("expected ID 'gemini', got %q", p.ID())
	}
}

func TestProvider_SupportsTools(t *testing.T) {
	if !gemini.New("", "").SupportsTools() {
		t.Error("expected SupportsTools=true")
	}
}

func TestProvider_IsNotCataloger(t *testing.T) {
	t.Parallel()
	var p llm.Provider = gemini.New("", "")
	if _, ok := p.(llm.Cataloger); ok {
		t.Fatal("gemini.Provider must not implement llm.Cataloger")
	}
}

func TestProvider_Send_Success(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/models/gemini-2.5-flash:generateContent" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		if got := r.Header.Get("x-goog-api-key"); got != "test-key" {
			t.Errorf("api key: got %q", got)
		}
		body, _ := io.ReadAll(r.Body)
		var req map[string]any
		if err := json.Unmarshal(body, &req); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		_, _ = fmt.Fprint(w, generateResponseJSON("Hello"))
	}))
	defer srv.Close()

	p := newProvider(srv)
	resp, err := p.Send(context.Background(), userReq("gemini/gemini-2.5-flash"))
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	if resp.Content != "Hello" {
		t.Errorf("content: want %q, got %q", "Hello", resp.Content)
	}
	if resp.Usage.InputTokens != 10 {
		t.Errorf("input tokens: want 10, got %d", resp.Usage.InputTokens)
	}
}

func TestProvider_Send_StripsProviderPrefix(t *testing.T) {
	var gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		_, _ = fmt.Fprint(w, generateResponseJSON("ok"))
	}))
	defer srv.Close()

	p := newProvider(srv)
	_, err := p.Send(context.Background(), userReq("gemini/gemini-2.5-pro"))
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	if gotPath != "/models/gemini-2.5-pro:generateContent" {
		t.Errorf("path: got %q", gotPath)
	}
}

func TestProvider_Stream_TextDeltas(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.URL.Path, ":streamGenerateContent") {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		_, _ = fmt.Fprint(w, streamChunks("Hel", "lo"))
	}))
	defer srv.Close()

	p := newProvider(srv)
	iter, err := p.Stream(context.Background(), userReq("gemini-2.5-flash"))
	if err != nil {
		t.Fatalf("Stream: %v", err)
	}
	defer iter.Close() //nolint:errcheck

	var text strings.Builder
	for {
		ev, err := iter.Next(t.Context())
		if err != nil {
			t.Fatalf("Next: %v", err)
		}
		switch ev.Type {
		case llm.EventTextDelta:
			text.WriteString(ev.Content)
		case llm.EventDone:
			if text.String() != "Hello" {
				t.Errorf("text: want Hello, got %q", text.String())
			}
			return
		}
	}
}

func TestProvider_Send_Thinking(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var req map[string]any
		_ = json.Unmarshal(body, &req)
		genCfg, _ := req["generationConfig"].(map[string]any)
		if genCfg["thinkingConfig"] == nil {
			t.Error("expected thinkingConfig in request")
		}
		_, _ = fmt.Fprint(w, `{
			"candidates":[{
				"content":{"role":"model","parts":[
					{"text":"reasoning","thought":true},
					{"text":"answer"}
				]},
				"finishReason":"STOP"
			}]
		}`)
	}))
	defer srv.Close()

	p := newProvider(srv)
	resp, err := p.Send(context.Background(), &llm.Request{
		Model:          "gemini-2.5-flash",
		ThinkingBudget: 2048,
		Messages:       []llm.Message{{Role: llm.RoleUser, Content: "think"}},
	})
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	if resp.ThinkingContent != "reasoning" {
		t.Errorf("thinking: want reasoning, got %q", resp.ThinkingContent)
	}
	if resp.Content != "answer" {
		t.Errorf("content: want answer, got %q", resp.Content)
	}
}

func TestProvider_Stream_Thinking(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		var sb strings.Builder
		sb.WriteString(`data: {"candidates":[{"content":{"role":"model","parts":[{"text":"reasoning…","thought":true}]}}]}` + "\n\n")
		sb.WriteString(`data: {"candidates":[{"content":{"role":"model","parts":[{"text":"visible answer"}]}}]}` + "\n\n")
		sb.WriteString(`data: {"usageMetadata":{"promptTokenCount":10,"candidatesTokenCount":8,"totalTokenCount":18}}` + "\n\n")
		_, _ = fmt.Fprint(w, sb.String())
	}))
	defer srv.Close()

	p := newProvider(srv)
	iter, err := p.Stream(context.Background(), &llm.Request{
		Model:          "gemini-2.5-flash",
		ThinkingBudget: 4096,
		Messages:       []llm.Message{{Role: llm.RoleUser, Content: "think"}},
	})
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
			if got := thinking.String(); got != "reasoning…" {
				t.Errorf("thinking: want %q, got %q", "reasoning…", got)
			}
			if got := text.String(); got != "visible answer" {
				t.Errorf("text: want %q, got %q", "visible answer", got)
			}
			return
		}
	}
}

func TestProvider_Send_HTTPError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "bad request", http.StatusBadRequest)
	}))
	defer srv.Close()

	p := newProvider(srv)
	_, err := p.Send(context.Background(), userReq("gemini-2.5-flash"))
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "HTTP 400") {
		t.Errorf("error: %v", err)
	}
}

func TestProvider_Stream_IncludesUsage(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		var sb strings.Builder
		sb.WriteString(`data: {"candidates":[{"content":{"role":"model","parts":[{"text":"Hi"}]}}]}` + "\n\n")
		sb.WriteString(`data: {"usageMetadata":{"promptTokenCount":11,"candidatesTokenCount":4,"totalTokenCount":15}}` + "\n\n")
		_, _ = fmt.Fprint(w, sb.String())
	}))
	defer srv.Close()

	iter, err := newProvider(srv).Stream(context.Background(), userReq("gemini-2.5-flash"))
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
		if ev.Usage == nil || ev.Usage.InputTokens != 11 || ev.Usage.OutputTokens != 4 {
			t.Errorf("usage: %+v", ev.Usage)
		}
		return
	}
}

func TestProvider_Stream_ToolCall_KeepsUsage(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		var sb strings.Builder
		sb.WriteString(`data: {"candidates":[{"content":{"role":"model","parts":[{"functionCall":{"name":"ls","args":{"path":"/"}}}]}}]}` + "\n\n")
		sb.WriteString(`data: {"usageMetadata":{"promptTokenCount":9,"candidatesTokenCount":3,"totalTokenCount":12}}` + "\n\n")
		_, _ = fmt.Fprint(w, sb.String())
	}))
	defer srv.Close()

	iter, err := newProvider(srv).Stream(context.Background(), userReq("gemini-2.5-flash"))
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
		if len(ev.ToolCalls) != 1 || ev.ToolCalls[0].Name != "ls" {
			t.Fatalf("tool_calls: %+v", ev.ToolCalls)
		}
		if ev.Usage == nil || ev.Usage.InputTokens != 9 {
			t.Errorf("usage with tool call: %+v", ev.Usage)
		}
		return
	}
}

func TestProvider_Send_ParsesCachedTokens(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{
			"candidates":[{"content":{"role":"model","parts":[{"text":"ok"}]},"finishReason":"STOP"}],
			"usageMetadata":{"promptTokenCount":100,"cachedContentTokenCount":80,"candidatesTokenCount":6,"totalTokenCount":106}
		}`)
	}))
	defer srv.Close()

	resp, err := newProvider(srv).Send(context.Background(), userReq("gemini/gemini-2.5-flash"))
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	if resp.Usage.CacheReadTokens != 80 {
		t.Errorf("cache read tokens: want 80, got %d", resp.Usage.CacheReadTokens)
	}
	// promptTokenCount includes cached tokens, so fresh input is the remainder.
	if resp.Usage.InputTokens != 20 {
		t.Errorf("fresh input tokens: want 20, got %d", resp.Usage.InputTokens)
	}
	if rate := resp.Usage.CacheHitRate(); rate < 0.79 || rate > 0.81 {
		t.Errorf("cache hit rate: want ~0.80, got %v", rate)
	}
}

func TestProvider_Stream_ParsesCachedTokens(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		var sb strings.Builder
		sb.WriteString(`data: {"candidates":[{"content":{"role":"model","parts":[{"text":"hi"}]}}]}` + "\n\n")
		sb.WriteString(`data: {"usageMetadata":{"promptTokenCount":50,"cachedContentTokenCount":40,"candidatesTokenCount":4,"totalTokenCount":54}}` + "\n\n")
		_, _ = fmt.Fprint(w, sb.String())
	}))
	defer srv.Close()

	iter, err := newProvider(srv).Stream(context.Background(), userReq("gemini/gemini-2.5-flash"))
	if err != nil {
		t.Fatalf("Stream: %v", err)
	}
	defer func() { _ = iter.Close() }()

	var usage *llm.Usage
	for {
		ev, err := iter.Next(t.Context())
		if err != nil {
			t.Fatalf("Next: %v", err)
		}
		if ev.Usage != nil {
			usage = ev.Usage
		}
		if ev.Type == llm.EventDone {
			break
		}
	}
	if usage == nil || usage.CacheReadTokens != 40 || usage.InputTokens != 10 {
		t.Errorf("stream cache usage: %+v", usage)
	}
}

func TestProvider_Send_CachedContentWhenSet(t *testing.T) {
	var body map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, generateResponseJSON("ok"))
	}))
	defer srv.Close()

	req := &llm.Request{
		Model: "gemini/gemini-2.5-flash",
		Cache: llm.CacheConfig{Enabled: true, Resource: "cachedContents/abc"},
		Messages: []llm.Message{
			{Role: llm.RoleSystem, Content: "stable"},
			{Role: llm.RoleUser, Content: "hi"},
		},
	}
	if _, err := newProvider(srv).Send(context.Background(), req); err != nil {
		t.Fatalf("Send: %v", err)
	}
	if got, _ := body["cachedContent"].(string); got != "cachedContents/abc" {
		t.Errorf("cachedContent: want cachedContents/abc, got %v", body["cachedContent"])
	}
}

func TestProvider_Send_PreservesSystemPartOrder(t *testing.T) {
	var body map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewDecoder(r.Body).Decode(&body) //nolint:errcheck
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, generateResponseJSON("ok"))
	}))
	defer srv.Close()

	req := &llm.Request{
		Model: "gemini/gemini-2.5-flash",
		Messages: []llm.Message{
			{Role: llm.RoleSystem, Content: "stable"},
			{Role: llm.RoleSystem, Content: "volatile"},
			{Role: llm.RoleUser, Content: "hi"},
		},
	}
	if _, err := newProvider(srv).Send(context.Background(), req); err != nil {
		t.Fatalf("Send: %v", err)
	}
	sys, _ := body["systemInstruction"].(map[string]any)
	parts, _ := sys["parts"].([]any)
	if len(parts) != 2 {
		t.Fatalf("system parts: want 2, got %#v", sys["parts"])
	}
	first, _ := parts[0].(map[string]any)
	second, _ := parts[1].(map[string]any)
	if first["text"] != "stable" || second["text"] != "volatile" {
		t.Errorf("system part order: %#v", parts)
	}
}
