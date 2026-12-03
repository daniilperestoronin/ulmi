// Package openai implements llm.Provider for the OpenAI Chat Completions API
// and any compatible service (OpenRouter, Groq, Together AI, vLLM, llama.cpp, …).
package openai

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/daniilperestoronin/ulmi/internal/llm"
)

const (
	defaultBaseURL = "https://api.openai.com/v1"
	providerID     = "openai"
)

// Provider implements llm.Provider for the OpenAI Chat Completions API.
type Provider struct {
	id         string // overridable for named sub-providers
	baseURL    string
	apiKey     string
	httpClient *http.Client
}

// Option is a functional option for Provider.
type Option func(*Provider)

// WithProviderID overrides the provider ID (e.g. "openrouter", "groq").
func WithProviderID(id string) Option {
	return func(p *Provider) { p.id = id }
}

// WithHTTPClient overrides the HTTP client. Tests inject httptest clients.
// A nil client is ignored so the constructor's 5-minute timeout remains.
func WithHTTPClient(c *http.Client) Option {
	return func(p *Provider) {
		if c != nil {
			p.httpClient = c
		}
	}
}

// New creates a Provider.
// baseURL defaults to https://api.openai.com/v1 when empty.
func New(baseURL, apiKey string, opts ...Option) *Provider {
	if baseURL == "" {
		baseURL = defaultBaseURL
	}
	p := &Provider{
		id:      providerID,
		baseURL: strings.TrimRight(baseURL, "/"),
		apiKey:  apiKey,
		httpClient: &http.Client{
			Timeout: 5 * time.Minute,
		},
	}
	for _, o := range opts {
		o(p)
	}
	return p
}

// ID returns the provider identifier.
func (p *Provider) ID() string { return p.id }

// SupportsTools reports whether this provider can invoke tools.
func (p *Provider) SupportsTools() bool { return true }

// Send sends a non-streaming request and returns the full response.
func (p *Provider) Send(ctx context.Context, req *llm.Request) (*llm.Response, error) {
	body, err := p.buildRequest(req, false)
	if err != nil {
		return nil, err
	}

	httpResp, err := p.post(ctx, "/chat/completions", body)
	if err != nil {
		return nil, err
	}
	defer func() { _ = httpResp.Body.Close() }() // HTTP body; close error is not actionable

	var resp openAIResponse
	if err := json.NewDecoder(httpResp.Body).Decode(&resp); err != nil {
		return nil, fmt.Errorf("decode response: %w", err)
	}
	if len(resp.Choices) == 0 {
		return nil, fmt.Errorf("openai: empty choices in response")
	}

	out := &llm.Response{
		Content:         resp.Choices[0].Message.Content,
		ThinkingContent: resp.Choices[0].Message.ReasoningContent,
		Model:           resp.Model,
		Usage:           convertOpenAIUsage(resp.Usage),
		StopReason:      resp.Choices[0].FinishReason,
	}
	for _, tc := range resp.Choices[0].Message.ToolCalls {
		out.ToolCalls = append(out.ToolCalls, llm.ToolCall{
			ID:        tc.ID,
			Name:      tc.Function.Name,
			Arguments: tc.Function.Arguments,
		})
	}
	return out, nil
}

// Stream sends a streaming request and returns a StreamIterator over SSE events.
func (p *Provider) Stream(ctx context.Context, req *llm.Request) (llm.StreamIterator, error) {
	body, err := p.buildRequest(req, true)
	if err != nil {
		return nil, err
	}

	httpResp, err := p.post(ctx, "/chat/completions", body) //nolint:bodyclose // body owned by iterator
	if err != nil {
		return nil, err
	}

	return &streamIterator{
		body:    httpResp.Body,
		scanner: bufio.NewScanner(httpResp.Body),
	}, nil
}

// ── request building ──────────────────────────────────────────────────────────

func (p *Provider) buildRequest(req *llm.Request, stream bool) ([]byte, error) {
	msgs := make([]openAIMessage, 0, len(req.Messages))
	for _, m := range req.Messages {
		om := openAIMessage{
			Role:       string(m.Role),
			Content:    m.Content,
			ToolCallID: m.ToolCallID,
		}
		for _, tc := range m.ToolCalls {
			om.ToolCalls = append(om.ToolCalls, openAIMessageToolCall{
				ID:   tc.ID,
				Type: "function",
				Function: openAIMessageToolCallFunc{
					Name:      tc.Name,
					Arguments: tc.Arguments,
				},
			})
		}
		msgs = append(msgs, om)
	}

	// Strip provider prefix from model name if present (e.g. "openai/gpt-4.1" → "gpt-4.1").
	modelName := req.Model
	if idx := strings.Index(modelName, "/"); idx != -1 {
		modelName = modelName[idx+1:]
	}

	or := openAIRequest{
		Model:    modelName,
		Messages: msgs,
		Stream:   stream,
	}
	if req.MaxTokens > 0 {
		or.MaxTokens = req.MaxTokens
	}
	if req.Temperature != 0 {
		or.Temperature = req.Temperature
	}
	if stream {
		// Request stream_options so we get usage in the final SSE chunk.
		or.StreamOptions = &streamOptions{IncludeUsage: true}
	}
	if len(req.Tools) > 0 {
		or.Tools = buildTools(req.Tools)
	}
	if req.ThinkingBudget > 0 {
		or.ReasoningEffort = thinkingBudgetToEffort(req.ThinkingBudget)
	}
	if key := req.PromptCacheKey(); key != "" {
		or.PromptCacheKey = key
	}

	return json.Marshal(or)
}

// thinkingBudgetToEffort maps a numeric thinking budget to the OpenAI
// reasoning_effort enum. OpenAI accepts "low", "medium", "high"; we use
// the budget value as a rough proxy for the desired reasoning intensity.
func thinkingBudgetToEffort(budget int) string {
	switch {
	case budget >= 8192:
		return "high"
	case budget >= 4096:
		return "medium"
	default:
		return "low"
	}
}

func buildTools(defs []llm.ToolDefinition) []openAITool {
	tools := make([]openAITool, 0, len(defs))
	for _, d := range defs {
		tools = append(tools, openAITool{
			Type: "function",
			Function: openAIFunction{
				Name:        d.Name,
				Description: d.Description,
				Parameters:  d.Parameters,
			},
		})
	}
	return tools
}

func (p *Provider) post(ctx context.Context, path string, body []byte) (*http.Response, error) {
	headers := map[string]string{}
	if p.apiKey != "" {
		headers["Authorization"] = "Bearer " + p.apiKey
	}
	return llm.PostJSON(ctx, p.httpClient, p.baseURL+path, body, headers, p.id)
}

func convertOpenAIUsage(u openAIUsage) llm.Usage {
	out := llm.Usage{
		InputTokens:  u.PromptTokens,
		OutputTokens: u.CompletionTokens,
		TotalTokens:  u.TotalTokens,
	}
	if u.PromptTokensDetails != nil {
		out.CacheReadTokens = u.PromptTokensDetails.CachedTokens
		// prompt_tokens usually includes cached tokens; bill non-cached as input.
		if out.CacheReadTokens > 0 && out.InputTokens >= out.CacheReadTokens {
			out.InputTokens -= out.CacheReadTokens
		}
	}
	if u.CompletionTokensDetails != nil {
		out.ReasoningTokens = u.CompletionTokensDetails.ReasoningTokens
	}
	return out
}

func convertOpenAIUsagePtr(u *openAIUsage) *llm.Usage {
	if u == nil {
		return nil
	}
	if u.PromptTokens == 0 && u.CompletionTokens == 0 && u.TotalTokens == 0 {
		return nil
	}
	converted := convertOpenAIUsage(*u)
	return &converted
}

// ── JSON wire types ───────────────────────────────────────────────────────────

type openAIMessage struct {
	Role       string                  `json:"role"`
	Content    string                  `json:"content"`
	ToolCallID string                  `json:"tool_call_id,omitempty"`
	ToolCalls  []openAIMessageToolCall `json:"tool_calls,omitempty"`
}

type openAIMessageToolCall struct {
	ID       string                    `json:"id"`
	Type     string                    `json:"type"`
	Function openAIMessageToolCallFunc `json:"function"`
}

type openAIMessageToolCallFunc struct {
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

type openAIRequest struct {
	Model           string          `json:"model"`
	Messages        []openAIMessage `json:"messages"`
	Stream          bool            `json:"stream"`
	MaxTokens       int             `json:"max_tokens,omitempty"`
	Temperature     float64         `json:"temperature,omitempty"`
	Tools           []openAITool    `json:"tools,omitempty"`
	StreamOptions   *streamOptions  `json:"stream_options,omitempty"`
	ReasoningEffort string          `json:"reasoning_effort,omitempty"`
	PromptCacheKey  string          `json:"prompt_cache_key,omitempty"`
}

type streamOptions struct {
	IncludeUsage bool `json:"include_usage"`
}

type openAITool struct {
	Type     string         `json:"type"`
	Function openAIFunction `json:"function"`
}

type openAIFunction struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Parameters  json.RawMessage `json:"parameters"`
}

type openAIUsage struct {
	PromptTokens            int                      `json:"prompt_tokens"`
	CompletionTokens        int                      `json:"completion_tokens"`
	TotalTokens             int                      `json:"total_tokens"`
	PromptTokensDetails     *openAIPromptDetails     `json:"prompt_tokens_details,omitempty"`
	CompletionTokensDetails *openAICompletionDetails `json:"completion_tokens_details,omitempty"`
}

type openAIPromptDetails struct {
	CachedTokens int `json:"cached_tokens"`
}

type openAICompletionDetails struct {
	ReasoningTokens int `json:"reasoning_tokens"`
}

type openAIResponse struct {
	Model   string `json:"model"`
	Choices []struct {
		Message      openAIResponseMessage `json:"message"`
		FinishReason string                `json:"finish_reason"`
	} `json:"choices"`
	Usage openAIUsage `json:"usage"`
}

type openAIResponseMessage struct {
	Role             string                  `json:"role"`
	Content          string                  `json:"content"`
	ReasoningContent string                  `json:"reasoning_content,omitempty"`
	ToolCalls        []openAIMessageToolCall `json:"tool_calls,omitempty"`
}

type openAIStreamChunk struct {
	Model   string `json:"model"`
	Choices []struct {
		Delta struct {
			Content          string                `json:"content"`
			ReasoningContent string                `json:"reasoning_content,omitempty"`
			ToolCalls        []openAIToolCallDelta `json:"tool_calls"`
		} `json:"delta"`
		FinishReason string `json:"finish_reason"`
	} `json:"choices"`
	Usage *openAIUsage `json:"usage,omitempty"`
}

type openAIToolCallDelta struct {
	Index    int    `json:"index"`
	ID       string `json:"id"`
	Function struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	} `json:"function"`
}
