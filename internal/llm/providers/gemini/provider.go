// Package gemini implements llm.Provider for the Google Gemini GenerateContent API.
package gemini

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/daniilperestoronin/ulmi/internal/llm"
)

const (
	defaultBaseURL   = "https://generativelanguage.googleapis.com/v1beta"
	providerID       = "gemini"
	defaultMaxTokens = 8192
)

// Provider implements llm.Provider for the Gemini GenerateContent API.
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

// New creates a Gemini provider. baseURL defaults to the public Gemini API when empty.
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
	body, modelName, err := p.buildRequest(req)
	if err != nil {
		return nil, err
	}

	path := fmt.Sprintf("/models/%s:generateContent", modelName)
	httpResp, err := p.post(ctx, path, body)
	if err != nil {
		return nil, err
	}
	defer func() { _ = httpResp.Body.Close() }() // HTTP body; close error is not actionable

	var resp generateResponse
	if err := json.NewDecoder(httpResp.Body).Decode(&resp); err != nil {
		return nil, fmt.Errorf("gemini: decode response: %w", err)
	}

	return p.toResponse(&resp, modelName), nil
}

// Stream sends a streaming request and returns a StreamIterator over SSE events.
func (p *Provider) Stream(ctx context.Context, req *llm.Request) (llm.StreamIterator, error) {
	body, modelName, err := p.buildRequest(req)
	if err != nil {
		return nil, err
	}

	path := fmt.Sprintf("/models/%s:streamGenerateContent?alt=sse", modelName)
	httpResp, err := p.post(ctx, path, body) //nolint:bodyclose // body owned by iterator
	if err != nil {
		return nil, err
	}

	return &streamIterator{
		body:    httpResp.Body,
		scanner: bufio.NewScanner(httpResp.Body),
	}, nil
}

func (p *Provider) buildRequest(req *llm.Request) ([]byte, string, error) {
	modelName := stripProviderPrefix(req.Model)
	toolNames := toolNameIndex(req.Messages)

	var systemInstruction *content
	contents := make([]content, 0, len(req.Messages))

	for _, m := range req.Messages {
		switch m.Role {
		case llm.RoleSystem:
			if systemInstruction == nil {
				systemInstruction = &content{}
			}
			systemInstruction.Parts = append(systemInstruction.Parts, part{Text: m.Content})
		case llm.RoleUser:
			contents = append(contents, content{Role: "user", Parts: []part{{Text: m.Content}}})
		case llm.RoleAssistant:
			contents = append(contents, assistantContent(m))
		case llm.RoleTool:
			name := toolNames[m.ToolCallID]
			if name == "" {
				name = m.ToolCallID
			}
			resp := map[string]any{"result": m.Content}
			var parsed map[string]any
			if json.Unmarshal([]byte(m.Content), &parsed) == nil {
				resp = parsed
			}
			contents = append(contents, content{
				Role: "user",
				Parts: []part{{
					FunctionResponse: &functionResponse{
						Name:     name,
						Response: resp,
					},
				}},
			})
		}
	}

	gr := generateRequest{Contents: contents}
	if systemInstruction != nil {
		gr.SystemInstruction = systemInstruction
	}

	maxTokens := req.MaxTokens
	if maxTokens <= 0 {
		maxTokens = defaultMaxTokens
	}
	gr.GenerationConfig = &generationConfig{MaxOutputTokens: maxTokens}
	if req.Temperature != 0 {
		gr.GenerationConfig.Temperature = req.Temperature
	}
	if req.ThinkingBudget > 0 {
		gr.GenerationConfig.ThinkingConfig = &thinkingConfig{ThinkingBudget: req.ThinkingBudget}
	}
	if len(req.Tools) > 0 {
		gr.Tools = buildTools(req.Tools)
	}
	if req.CacheEnabled() && req.Cache.Resource != "" {
		gr.CachedContent = req.Cache.Resource
	}

	body, err := json.Marshal(gr)
	return body, modelName, err
}

func assistantContent(m llm.Message) content {
	parts := make([]part, 0, 1+len(m.ToolCalls))
	if m.Content != "" {
		parts = append(parts, part{Text: m.Content})
	}
	for _, tc := range m.ToolCalls {
		var args map[string]any
		if tc.Arguments != "" {
			_ = json.Unmarshal([]byte(tc.Arguments), &args)
		}
		if args == nil {
			args = map[string]any{}
		}
		parts = append(parts, part{
			FunctionCall: &functionCall{Name: tc.Name, Args: args},
		})
	}
	return content{Role: "model", Parts: parts}
}

func toolNameIndex(msgs []llm.Message) map[string]string {
	names := make(map[string]string)
	for _, m := range msgs {
		if m.Role != llm.RoleAssistant {
			continue
		}
		for _, tc := range m.ToolCalls {
			names[tc.ID] = tc.Name
		}
	}
	return names
}

func buildTools(defs []llm.ToolDefinition) []tool {
	decls := make([]functionDeclaration, 0, len(defs))
	for _, d := range defs {
		decls = append(decls, functionDeclaration{
			Name:        d.Name,
			Description: d.Description,
			Parameters:  d.Parameters,
		})
	}
	return []tool{{FunctionDeclarations: decls}}
}

func stripProviderPrefix(modelID string) string {
	if idx := strings.Index(modelID, "/"); idx != -1 {
		return modelID[idx+1:]
	}
	return modelID
}

func (p *Provider) post(ctx context.Context, path string, body []byte) (*http.Response, error) {
	return llm.PostJSON(ctx, p.httpClient, p.baseURL+path, body, map[string]string{
		"x-goog-api-key": p.apiKey,
	}, providerID)
}

func (p *Provider) toResponse(r *generateResponse, modelName string) *llm.Response {
	out := &llm.Response{Model: modelName}
	if len(r.Candidates) == 0 {
		return out
	}
	cand := r.Candidates[0]
	out.StopReason = cand.FinishReason
	for _, pt := range cand.Content.Parts {
		if pt.FunctionCall != nil {
			args, _ := json.Marshal(pt.FunctionCall.Args)
			out.ToolCalls = append(out.ToolCalls, llm.ToolCall{
				ID:        pt.FunctionCall.Name,
				Name:      pt.FunctionCall.Name,
				Arguments: string(args),
			})
			continue
		}
		if pt.Thought {
			out.ThinkingContent += pt.Text
			continue
		}
		out.Content += pt.Text
	}
	if r.UsageMetadata != nil {
		out.Usage = convertUsage(r.UsageMetadata)
	}
	return out
}

// convertUsage maps Gemini usageMetadata to the provider-agnostic llm.Usage.
// Gemini reports promptTokenCount as the full prompt including any cached
// tokens, so the cached count is split out into CacheReadTokens to keep the
// InputTokens/CacheReadTokens convention shared with the other providers.
func convertUsage(m *usageMetadata) llm.Usage {
	cached := m.CachedContentTokenCount
	if cached > m.PromptTokenCount {
		cached = m.PromptTokenCount
	}
	return llm.Usage{
		InputTokens:     m.PromptTokenCount - cached,
		OutputTokens:    m.CandidatesTokenCount,
		CacheReadTokens: cached,
		TotalTokens:     m.TotalTokenCount,
	}
}

type streamIterator struct {
	body       io.ReadCloser
	scanner    *bufio.Scanner
	done       bool
	usage      *llm.Usage
	toolCalls  []llm.ToolCall
	awaitUsage bool // saw tool call / finish; wait for usage-only chunk when possible
}

// Close implements llm.StreamIterator.
func (s *streamIterator) Close() error { return s.body.Close() }

func (s *streamIterator) eventDone() llm.StreamEvent {
	return llm.StreamEvent{Type: llm.EventDone, Usage: s.usage, ToolCalls: s.toolCalls}
}

// Next implements llm.StreamIterator.
func (s *streamIterator) Next(ctx context.Context) (llm.StreamEvent, error) {
	if err := ctx.Err(); err != nil {
		return llm.StreamEvent{}, err
	}
	if s.done {
		return s.eventDone(), nil
	}

	for s.scanner.Scan() {
		line := s.scanner.Text()
		payload, ok := llm.SSEDataPayload(line)
		if !ok {
			continue
		}
		if payload == llm.SSEDone {
			s.done = true
			return s.eventDone(), nil
		}

		var chunk generateResponse
		if err := json.Unmarshal([]byte(payload), &chunk); err != nil {
			return llm.StreamEvent{}, fmt.Errorf("parse chunk: %w", err)
		}
		if chunk.UsageMetadata != nil {
			usage := convertUsage(chunk.UsageMetadata)
			s.usage = &usage
			if len(chunk.Candidates) == 0 {
				s.done = true
				return s.eventDone(), nil
			}
		}
		if len(chunk.Candidates) == 0 {
			continue
		}
		for _, pt := range chunk.Candidates[0].Content.Parts {
			if pt.FunctionCall != nil {
				args, _ := json.Marshal(pt.FunctionCall.Args)
				s.toolCalls = append(s.toolCalls, llm.ToolCall{
					ID:        pt.FunctionCall.Name,
					Name:      pt.FunctionCall.Name,
					Arguments: string(args),
				})
				s.awaitUsage = true
				// Keep reading for a trailing usage-only chunk; if the stream
				// ends without one, eventDone still returns the tool calls.
				continue
			}
			if pt.Text == "" {
				continue
			}
			if pt.Thought {
				return llm.StreamEvent{Type: llm.EventThinkingDelta, Content: pt.Text}, nil
			}
			return llm.StreamEvent{Type: llm.EventTextDelta, Content: pt.Text}, nil
		}
		if s.awaitUsage && s.usage != nil {
			s.done = true
			return s.eventDone(), nil
		}
	}

	if err := s.scanner.Err(); err != nil {
		return llm.StreamEvent{}, err
	}
	s.done = true
	return s.eventDone(), nil
}

// JSON wire types

type generateRequest struct {
	Contents          []content         `json:"contents"`
	SystemInstruction *content          `json:"systemInstruction,omitempty"`
	GenerationConfig  *generationConfig `json:"generationConfig,omitempty"`
	Tools             []tool            `json:"tools,omitempty"`
	CachedContent     string            `json:"cachedContent,omitempty"`
}

type generationConfig struct {
	MaxOutputTokens int             `json:"maxOutputTokens,omitempty"`
	Temperature     float64         `json:"temperature,omitempty"`
	ThinkingConfig  *thinkingConfig `json:"thinkingConfig,omitempty"`
}

type thinkingConfig struct {
	ThinkingBudget int `json:"thinkingBudget,omitempty"`
}

type content struct {
	Role  string `json:"role,omitempty"`
	Parts []part `json:"parts"`
}

type part struct {
	Text             string            `json:"text,omitempty"`
	Thought          bool              `json:"thought,omitempty"`
	FunctionCall     *functionCall     `json:"functionCall,omitempty"`
	FunctionResponse *functionResponse `json:"functionResponse,omitempty"`
}

type functionCall struct {
	Name string         `json:"name"`
	Args map[string]any `json:"args"`
}

type functionResponse struct {
	Name     string         `json:"name"`
	Response map[string]any `json:"response"`
}

type tool struct {
	FunctionDeclarations []functionDeclaration `json:"functionDeclarations"`
}

type functionDeclaration struct {
	Name        string          `json:"name"`
	Description string          `json:"description,omitempty"`
	Parameters  json.RawMessage `json:"parameters,omitempty"`
}

type generateResponse struct {
	Candidates    []candidate    `json:"candidates"`
	UsageMetadata *usageMetadata `json:"usageMetadata,omitempty"`
}

type candidate struct {
	Content      content `json:"content"`
	FinishReason string  `json:"finishReason,omitempty"`
}

type usageMetadata struct {
	PromptTokenCount        int `json:"promptTokenCount"`
	CandidatesTokenCount    int `json:"candidatesTokenCount"`
	TotalTokenCount         int `json:"totalTokenCount"`
	CachedContentTokenCount int `json:"cachedContentTokenCount"`
}
