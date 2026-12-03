package llm_test

// Integration tests: two/three providers, routing by model prefix, model switching.
// Uses HTTP test servers so no real external services are required.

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
	"github.com/daniilperestoronin/ulmi/internal/llm/providers/anthropic"
	"github.com/daniilperestoronin/ulmi/internal/llm/providers/ollama"
	"github.com/daniilperestoronin/ulmi/internal/llm/providers/openai"
)

// ── helpers ───────────────────────────────────────────────────────────────────

// startOllamaServer starts a minimal Ollama-compatible test server.
func startOllamaServer(t *testing.T, reply string) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/api/tags") {
			// Model list endpoint
			_, _ = fmt.Fprint(w, `{"models":[{"name":"qwen3"}]}`)
			return
		}
		// Chat endpoint — always returns the reply as a single complete chunk.
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprintf(w, `{"model":"qwen3","message":{"role":"assistant","content":%q},"done":true,"prompt_eval_count":10,"eval_count":5}`, reply)
	}))
}

// startOpenAIServer starts a minimal OpenAI-compatible test server.
func startOpenAIServer(t *testing.T, reply string) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprintf(w, `{
			"model":"gpt-4o-mini",
			"choices":[{"message":{"role":"assistant","content":%q},"finish_reason":"stop"}],
			"usage":{"prompt_tokens":8,"completion_tokens":4,"total_tokens":12}
		}`, reply)
	}))
}

func req(model, text string) *llm.Request {
	return &llm.Request{
		Model:    model,
		Messages: []llm.Message{{Role: llm.RoleUser, Content: text}},
	}
}

// ── tests ─────────────────────────────────────────────────────────────────────

func TestMultiProvider_RoutingByPrefix(t *testing.T) {
	ollamaReply := "hello from ollama"
	openAIReply := "hello from openai"

	ollamaSrv := startOllamaServer(t, ollamaReply)
	defer ollamaSrv.Close()

	openaiSrv := startOpenAIServer(t, openAIReply)
	defer openaiSrv.Close()

	reg := llm.NewRegistry()
	reg.Register(ollama.New(ollamaSrv.URL))
	reg.Register(openai.New(openaiSrv.URL, "test-key"))

	tests := []struct {
		modelID string
		want    string
	}{
		{"ollama/qwen3", ollamaReply},
		{"openai/gpt-4o-mini", openAIReply},
	}

	for _, tt := range tests {
		t.Run(tt.modelID, func(t *testing.T) {
			p, err := reg.ProviderFor(tt.modelID)
			if err != nil {
				t.Fatalf("ProviderFor(%q): %v", tt.modelID, err)
			}
			resp, err := p.Send(context.Background(), req(tt.modelID, "hi"))
			if err != nil {
				t.Fatalf("Send: %v", err)
			}
			if resp.Content != tt.want {
				t.Errorf("want %q, got %q", tt.want, resp.Content)
			}
		})
	}
}

func TestMultiProvider_SwitchViaFlag(t *testing.T) {
	// Simulate switching model via --model flag: first use ollama, then switch to openai.
	ollamaSrv := startOllamaServer(t, "from-ollama")
	defer ollamaSrv.Close()

	openAISrv := startOpenAIServer(t, "from-openai")
	defer openAISrv.Close()

	reg := llm.NewRegistry()
	reg.Register(ollama.New(ollamaSrv.URL))
	reg.Register(openai.New(openAISrv.URL, "key"))

	runWith := func(modelID string) string {
		p, err := reg.ProviderFor(modelID)
		if err != nil {
			t.Fatalf("ProviderFor(%q): %v", modelID, err)
		}
		resp, err := p.Send(context.Background(), req(modelID, "hello"))
		if err != nil {
			t.Fatalf("Send(%q): %v", modelID, err)
		}
		return resp.Content
	}

	if got := runWith("ollama/qwen3"); got != "from-ollama" {
		t.Errorf("ollama: want %q, got %q", "from-ollama", got)
	}
	// "Switch" by requesting a different model ID.
	if got := runWith("openai/gpt-4o-mini"); got != "from-openai" {
		t.Errorf("openai: want %q, got %q", "from-openai", got)
	}
}

func TestMultiProvider_UnknownProviderError(t *testing.T) {
	reg := llm.NewRegistry()
	reg.Register(ollama.New("http://localhost:1"))

	_, err := reg.ProviderFor("anthropic/claude-sonnet-4-5")
	if !errors.Is(err, llm.ErrUnknownProvider) {
		t.Fatalf("err = %v, want ErrUnknownProvider", err)
	}
	if !strings.Contains(err.Error(), "anthropic") {
		t.Errorf("error should mention provider name, got: %v", err)
	}
}

func TestMultiProvider_OpenRouter_CompatibleWithOpenAI(t *testing.T) {
	// OpenRouter uses the same OpenAI wire format — verify routing with custom provider ID.
	srv := startOpenAIServer(t, "from-openrouter")
	defer srv.Close()

	reg := llm.NewRegistry()
	reg.Register(openai.New(srv.URL, "key", openai.WithProviderID("openrouter")))

	p, err := reg.ProviderFor("openrouter/meta-llama/llama-3.3-8b")
	if err != nil {
		t.Fatalf("ProviderFor: %v", err)
	}
	resp, err := p.Send(context.Background(), req("openrouter/meta-llama/llama-3.3-8b", "hi"))
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	if resp.Content != "from-openrouter" {
		t.Errorf("want %q, got %q", "from-openrouter", resp.Content)
	}
}

// ── Three-provider integration ─────────────────────────────────────────────────

// startAnthropicServer starts a minimal Anthropic-compatible test server.
func startAnthropicServer(t *testing.T, reply string) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("x-api-key") == "" {
			t.Error("anthropic server: missing x-api-key header")
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprintf(w, `{
			"id":"msg_test","type":"message","role":"assistant","model":"claude-sonnet-4-5",
			"content":[{"type":"text","text":%q}],
			"stop_reason":"end_turn",
			"usage":{"input_tokens":5,"output_tokens":3}
		}`, reply)
	}))
}

func TestThreeProviders_AllServeRequests(t *testing.T) {
	ollamaSrv := startOllamaServer(t, "from-ollama")
	defer ollamaSrv.Close()

	openAISrv := startOpenAIServer(t, "from-openai")
	defer openAISrv.Close()

	anthropicSrv := startAnthropicServer(t, "from-anthropic")
	defer anthropicSrv.Close()

	reg := llm.NewRegistry()
	reg.Register(ollama.New(ollamaSrv.URL))
	reg.Register(openai.New(openAISrv.URL, "openai-key"))
	reg.Register(anthropic.New(anthropicSrv.URL, "anthropic-key"))

	cases := []struct {
		modelID string
		want    string
	}{
		{"ollama/qwen3", "from-ollama"},
		{"openai/gpt-4o-mini", "from-openai"},
		{"anthropic/claude-sonnet-4-5", "from-anthropic"},
	}

	for _, tc := range cases {
		t.Run(tc.modelID, func(t *testing.T) {
			p, err := reg.ProviderFor(tc.modelID)
			if err != nil {
				t.Fatalf("ProviderFor(%q): %v", tc.modelID, err)
			}
			resp, err := p.Send(context.Background(), req(tc.modelID, "hello"))
			if err != nil {
				t.Fatalf("Send: %v", err)
			}
			if resp.Content != tc.want {
				t.Errorf("want %q, got %q", tc.want, resp.Content)
			}
		})
	}
}

func TestThreeProviders_IndependentRegistration(t *testing.T) {
	// Verify that registering three providers doesn't cross-wire routing.
	ollamaSrv := startOllamaServer(t, "ollama-reply")
	defer ollamaSrv.Close()
	openAISrv := startOpenAIServer(t, "openai-reply")
	defer openAISrv.Close()
	anthropicSrv := startAnthropicServer(t, "anthropic-reply")
	defer anthropicSrv.Close()

	reg := llm.NewRegistry()
	reg.Register(ollama.New(ollamaSrv.URL))
	reg.Register(openai.New(openAISrv.URL, "key"))
	reg.Register(anthropic.New(anthropicSrv.URL, "key"))

	// All three providers must be resolvable.
	for _, id := range []string{"ollama", "openai", "anthropic"} {
		if _, err := reg.ProviderFor(id + "/any-model"); err != nil {
			t.Errorf("ProviderFor(%s/any-model): %v", id, err)
		}
	}
}

func TestThreeProviders_ExtendedThinking_ViaRegistry(t *testing.T) {
	// Verify that ThinkingBudget flows correctly when routed through the registry.
	var gotThinking map[string]any
	anthropicSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		json.NewDecoder(r.Body).Decode(&body) //nolint:errcheck
		if t2, ok := body["thinking"].(map[string]any); ok {
			gotThinking = t2
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{
			"id":"msg_t","type":"message","role":"assistant","model":"claude-sonnet-4-5",
			"content":[{"type":"thinking","thinking":"pondering"},{"type":"text","text":"42"}],
			"stop_reason":"end_turn","usage":{"input_tokens":10,"output_tokens":15}
		}`)
	}))
	defer anthropicSrv.Close()

	reg := llm.NewRegistry()
	reg.Register(anthropic.New(anthropicSrv.URL, "key"))

	p, err := reg.ProviderFor("anthropic/claude-sonnet-4-5")
	if err != nil {
		t.Fatalf("ProviderFor: %v", err)
	}

	r := req("anthropic/claude-sonnet-4-5", "What is 6×7?")
	r.ThinkingBudget = 4096

	resp, err := p.Send(context.Background(), r)
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	if resp.Content != "42" {
		t.Errorf("content: want '42', got %q", resp.Content)
	}
	if resp.ThinkingContent != "pondering" {
		t.Errorf("thinking: want 'pondering', got %q", resp.ThinkingContent)
	}
	if gotThinking == nil || gotThinking["type"] != "enabled" {
		t.Errorf("expected thinking to be enabled in request, got: %v", gotThinking)
	}
}
