// Package anthropic implements llm.Provider for the Anthropic Messages API.
// Supports standard chat, tool use, and extended thinking (Claude 3.7+).
package anthropic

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
	defaultBaseURL    = "https://api.anthropic.com/v1"
	anthropicVersion  = "2023-06-01"
	providerID        = "anthropic"
	defaultMaxTokens  = 8192
	minThinkingBudget = 1024
)

// Provider implements llm.Provider for the Anthropic Messages API.
type Provider struct {
	baseURL    string
	apiKey     string
	httpClient *http.Client
}

// Option configures a Provider.
type Option func(*Provider)

// WithHTTPClient overrides the HTTP client. Tests inject httptest clients.
// A nil client is ignored so the constructor's 5-minute timeout remains.
func WithHTTPClient(c *http.Client) Option {
	return func(p *Provider) {
		if c != nil {
			p.httpClient = c
		}
	}
}

// New creates an Anthropic provider.
// baseURL defaults to https://api.anthropic.com/v1 when empty.
func New(baseURL, apiKey string, opts ...Option) *Provider {
	if baseURL == "" {
		baseURL = defaultBaseURL
	}
	p := &Provider{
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
func (p *Provider) ID() string { return providerID }

// SupportsTools reports whether this provider can invoke tools.
func (p *Provider) SupportsTools() bool { return true }

// Send sends a non-streaming request and returns the full response.
func (p *Provider) Send(ctx context.Context, req *llm.Request) (*llm.Response, error) {
	body, err := p.buildRequest(req, false)
	if err != nil {
		return nil, err
	}

	httpResp, err := p.post(ctx, "/messages", body, cacheBetaHeader(req))
	if err != nil {
		return nil, err
	}
	defer func() { _ = httpResp.Body.Close() }() // HTTP body; close error is not actionable

	var resp anthropicResponse
	if err := json.NewDecoder(httpResp.Body).Decode(&resp); err != nil {
		return nil, fmt.Errorf("decode response: %w", err)
	}

	return p.toResponse(&resp), nil
}

// Stream sends a streaming request and returns a StreamIterator over SSE events.
func (p *Provider) Stream(ctx context.Context, req *llm.Request) (llm.StreamIterator, error) {
	body, err := p.buildRequest(req, true)
	if err != nil {
		return nil, err
	}

	httpResp, err := p.post(ctx, "/messages", body, cacheBetaHeader(req)) //nolint:bodyclose // body owned by iterator
	if err != nil {
		return nil, err
	}

	return &streamIterator{
		body:    httpResp.Body,
		scanner: bufio.NewScanner(httpResp.Body),
	}, nil
}

func (p *Provider) buildRequest(req *llm.Request, stream bool) ([]byte, error) {
	ar := newAnthropicRequest(req, stream)
	applyRequestCache(req, &ar)
	return json.Marshal(ar)
}

func newAnthropicRequest(req *llm.Request, stream bool) anthropicRequest {
	modelName := req.Model
	if idx := strings.Index(modelName, "/"); idx != -1 {
		modelName = modelName[idx+1:]
	}
	maxTokens := req.MaxTokens
	if maxTokens <= 0 {
		maxTokens = defaultMaxTokens
	}
	ar := anthropicRequest{
		Model:     modelName,
		Messages:  convertMessages(req.Messages),
		MaxTokens: maxTokens,
		Stream:    stream,
	}
	if sys := buildSystemField(collectSystem(req.Messages), newCacheControl(req)); sys != nil {
		ar.System = sys
	}
	if req.Temperature != 0 {
		ar.Temperature = req.Temperature
	}
	if len(req.Tools) > 0 {
		ar.Tools = buildTools(req.Tools)
	}
	applyThinking(req, &ar)
	return ar
}

func applyThinking(req *llm.Request, ar *anthropicRequest) {
	if req.ThinkingBudget <= 0 {
		return
	}
	budget := req.ThinkingBudget
	if budget < minThinkingBudget {
		budget = minThinkingBudget
	}
	ar.Thinking = &thinkingConfig{Type: "enabled", BudgetTokens: budget}
	// Extended thinking requires temperature=1; if not set, the API returns an error.
	ar.Temperature = 1
	if ar.MaxTokens <= budget {
		ar.MaxTokens = budget + defaultMaxTokens
	}
}

// convertMessages maps the provider-agnostic llm.Message slice to Anthropic wire
// format. Tool results become user messages with tool_result content blocks;
// assistant tool calls become content arrays with text and tool_use blocks.
func convertMessages(messages []llm.Message) []anthropicMessage {
	out := make([]anthropicMessage, 0, len(messages))
	for i := 0; i < len(messages); i++ {
		m := messages[i]
		switch m.Role {
		case llm.RoleSystem:
			continue
		case llm.RoleUser:
			out = append(out, anthropicMessage{Role: "user", Content: m.Content})
		case llm.RoleAssistant:
			out = append(out, assistantMessage(m))
		case llm.RoleTool:
			results := make([]toolResultBlock, 0, 1)
			for i < len(messages) && messages[i].Role == llm.RoleTool {
				tm := messages[i]
				results = append(results, toolResultBlock{
					Type:      "tool_result",
					ToolUseID: tm.ToolCallID,
					Content:   tm.Content,
				})
				i++
			}
			i-- // outer loop also increments
			out = append(out, anthropicMessage{Role: "user", Content: results})
		}
	}
	return out
}

func assistantMessage(m llm.Message) anthropicMessage {
	if len(m.ToolCalls) == 0 {
		return anthropicMessage{Role: "assistant", Content: m.Content}
	}

	blocks := make([]anthropicContentBlock, 0, 1+len(m.ToolCalls))
	if m.Content != "" {
		blocks = append(blocks, anthropicContentBlock{Type: "text", Text: m.Content})
	}
	for _, tc := range m.ToolCalls {
		input := json.RawMessage("{}")
		if tc.Arguments != "" {
			input = json.RawMessage(tc.Arguments)
		}
		blocks = append(blocks, anthropicContentBlock{
			Type:  "tool_use",
			ID:    tc.ID,
			Name:  tc.Name,
			Input: input,
		})
	}
	return anthropicMessage{Role: "assistant", Content: blocks}
}

func buildTools(defs []llm.ToolDefinition) []anthropicTool {
	tools := make([]anthropicTool, 0, len(defs))
	for _, d := range defs {
		tools = append(tools, anthropicTool{
			Name:        d.Name,
			Description: d.Description,
			InputSchema: sanitizeInputSchema(d.Parameters),
		})
	}
	return tools
}

// sanitizeInputSchema drops top-level oneOf/allOf/anyOf. Anthropic's Messages
// API rejects those combinators at the tool input_schema root (HTTP 400),
// including schemas forwarded from MCP servers.
func sanitizeInputSchema(raw json.RawMessage) json.RawMessage {
	if len(raw) == 0 {
		return raw
	}
	var schema map[string]any
	if err := json.Unmarshal(raw, &schema); err != nil {
		return raw
	}
	changed := false
	for _, key := range []string{"oneOf", "allOf", "anyOf"} {
		if _, ok := schema[key]; ok {
			delete(schema, key)
			changed = true
		}
	}
	if !changed {
		return raw
	}
	out, err := json.Marshal(schema)
	if err != nil {
		return raw
	}
	return out
}

func (p *Provider) post(ctx context.Context, path string, body []byte, beta string) (*http.Response, error) {
	return llm.PostJSON(ctx, p.httpClient, p.baseURL+path, body, map[string]string{
		"x-api-key":         p.apiKey,
		"anthropic-version": anthropicVersion,
		"anthropic-beta":    beta,
	}, providerID)
}

// toResponse converts an anthropicResponse into the common llm.Response.
func (p *Provider) toResponse(r *anthropicResponse) *llm.Response {
	var text, thinking string
	var toolCalls []llm.ToolCall
	for _, block := range r.Content {
		switch block.Type {
		case "text":
			text += block.Text
		case "thinking":
			thinking += block.Thinking
		case "tool_use":
			args := string(block.Input)
			if args == "" || args == "null" {
				args = "{}"
			}
			toolCalls = append(toolCalls, llm.ToolCall{
				ID:        block.ID,
				Name:      block.Name,
				Arguments: args,
			})
		}
	}
	return &llm.Response{
		Content:         text,
		ThinkingContent: thinking,
		ToolCalls:       toolCalls,
		Model:           r.Model,
		StopReason:      r.StopReason,
		Usage:           convertAnthropicUsage(r.Usage),
	}
}

func convertAnthropicUsage(u anthropicUsage) llm.Usage {
	return llm.Usage{
		InputTokens:      u.InputTokens,
		OutputTokens:     u.OutputTokens,
		CacheReadTokens:  u.CacheReadInputTokens,
		CacheWriteTokens: u.CacheCreationInputTokens,
		TotalTokens: u.InputTokens + u.OutputTokens +
			u.CacheReadInputTokens + u.CacheCreationInputTokens,
	}
}
