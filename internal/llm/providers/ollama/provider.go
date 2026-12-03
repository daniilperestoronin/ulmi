// Package ollama implements the llm.Provider interface for Ollama.
package ollama

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/daniilperestoronin/ulmi/internal/llm"
	"github.com/daniilperestoronin/ulmi/internal/llm/thinkparse"
)

const (
	defaultBaseURL = "http://localhost:11434"
	providerID     = "ollama"
)

// ErrToolsNotSupported is returned when Ollama rejects a request because the
// selected model was not trained with tool calling. Send and Stream retry
// once without tools when this error is detected via errors.Is.
var ErrToolsNotSupported = errors.New("ollama: model does not support tools")

// Provider implements llm.Provider for the Ollama REST API.
type Provider struct {
	baseURL    string
	httpClient *http.Client
}

var (
	_ llm.Provider  = (*Provider)(nil)
	_ llm.Cataloger = (*Provider)(nil)
)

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

// New creates a new Ollama provider.
// baseURL defaults to http://localhost:11434 if empty.
func New(baseURL string, opts ...Option) *Provider {
	if baseURL == "" {
		baseURL = defaultBaseURL
	}
	p := &Provider{
		baseURL: strings.TrimRight(baseURL, "/"),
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

// ListModels returns locally installed Ollama models.
// The TUI picker does not use this list; selectable models come from config.
func (p *Provider) ListModels(ctx context.Context) ([]llm.ModelInfo, error) {
	resp, err := p.listModels(ctx)
	if err != nil {
		return nil, err
	}

	models := make([]llm.ModelInfo, 0, len(resp.Models))
	for _, m := range resp.Models {
		name := m.Name
		models = append(models, llm.ModelInfo{
			ID:       llm.FullModelID(providerID, name),
			Provider: providerID,
			Name:     name,
		})
	}
	return models, nil
}

// Send sends a non-streaming request and waits for the complete response.
func (p *Provider) Send(ctx context.Context, req *llm.Request) (*llm.Response, error) {
	body, err := p.buildRequest(req, false)
	if err != nil {
		return nil, err
	}

	httpResp, err := p.post(ctx, "/api/chat", body)
	if err != nil {
		err = classifyChatError(err)
		if errors.Is(err, ErrToolsNotSupported) && len(req.Tools) > 0 {
			return p.Send(ctx, reqWithoutTools(req))
		}
		return nil, err
	}
	defer func() { _ = httpResp.Body.Close() }() // HTTP body; close error is not actionable

	var chunk ollamaChunk
	if err := json.NewDecoder(httpResp.Body).Decode(&chunk); err != nil {
		return nil, fmt.Errorf("decode response: %w", err)
	}

	content := chunk.Message.Content
	calls, clean := mergeToolCalls(chunk.Message.ToolCalls, content)
	if len(calls) > 0 {
		content = clean
	}

	thinking := thinkparse.Strip(content)
	var thinkingContent string
	if thinking != content {
		thinkingContent = extractThinking(content)
		content = thinking
	}

	resp := &llm.Response{
		Content:         content,
		ThinkingContent: thinkingContent,
		Model:           chunk.Model,
		Usage: llm.Usage{
			InputTokens:  chunk.PromptEvalCount,
			OutputTokens: chunk.EvalCount,
			TotalTokens:  chunk.PromptEvalCount + chunk.EvalCount,
		},
	}
	if len(calls) > 0 {
		resp.ToolCalls = calls
	}
	return resp, nil
}

// Stream sends a streaming request and returns an iterator over events.
func (p *Provider) Stream(ctx context.Context, req *llm.Request) (llm.StreamIterator, error) {
	body, err := p.buildRequest(req, true)
	if err != nil {
		return nil, err
	}

	httpResp, err := p.post(ctx, "/api/chat", body) //nolint:bodyclose // body is owned and closed by streamIterator
	if err != nil {
		err = classifyChatError(err)
		if errors.Is(err, ErrToolsNotSupported) && len(req.Tools) > 0 {
			return p.Stream(ctx, reqWithoutTools(req))
		}
		return nil, err
	}

	return &streamIterator{
		body:    httpResp.Body,
		scanner: bufio.NewScanner(httpResp.Body),
	}, nil
}

// IsAvailable reports whether Ollama is reachable.
func (p *Provider) IsAvailable(ctx context.Context) bool {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.baseURL+"/api/tags", nil)
	if err != nil {
		return false
	}
	resp, err := p.httpClient.Do(req)
	if err != nil {
		return false
	}
	_ = resp.Body.Close() // HTTP body; close error is not actionable
	return resp.StatusCode == http.StatusOK
}

// ── internal helpers ──────────────────────────────────────────────────────────

func (p *Provider) buildRequest(req *llm.Request, stream bool) ([]byte, error) {
	msgs := make([]ollamaMessage, 0, len(req.Messages))
	for _, m := range req.Messages {
		msg := ollamaMessage{
			Role:    string(m.Role),
			Content: m.Content,
		}
		// Carry tool calls back when replaying assistant turns from history.
		if len(m.ToolCalls) > 0 {
			msg.ToolCalls = make([]ollamaToolCall, len(m.ToolCalls))
			for i, tc := range m.ToolCalls {
				args := json.RawMessage(tc.Arguments)
				if len(args) == 0 {
					args = json.RawMessage("{}")
				}
				msg.ToolCalls[i] = ollamaToolCall{
					Function: ollamaToolCallFn{
						Name:      tc.Name,
						Arguments: args,
					},
				}
			}
		}
		msgs = append(msgs, msg)
	}

	// Extract model name (strip "ollama/" prefix if present).
	modelName := req.Model
	if after, ok := strings.CutPrefix(modelName, "ollama/"); ok {
		modelName = after
	}

	or := ollamaRequest{
		Model:    modelName,
		Messages: msgs,
		Stream:   stream,
	}

	or.Options = ollamaChatOptions(req)

	// Preserve tool order so the local KV cache can reuse a stable prefix.
	if len(req.Tools) > 0 {
		or.Tools = make([]ollamaTool, len(req.Tools))
		for i, def := range req.Tools {
			or.Tools[i] = ollamaTool{
				Type: "function",
				Function: ollamaToolFn{
					Name:        def.Name,
					Description: def.Description,
					Parameters:  def.Parameters,
				},
			}
		}
	}

	return json.Marshal(or)
}

func (p *Provider) post(ctx context.Context, path string, body []byte) (*http.Response, error) {
	return llm.PostJSON(ctx, p.httpClient, p.baseURL+path, body, nil, providerID)
}

func (p *Provider) listModels(ctx context.Context) (*ollamaModelList, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.baseURL+"/api/tags", nil)
	if err != nil {
		return nil, fmt.Errorf("build request: %w", err)
	}
	resp, err := llm.DoOK(p.httpClient, req, providerID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }() // HTTP body; close error is not actionable

	var list ollamaModelList
	if err := json.NewDecoder(resp.Body).Decode(&list); err != nil {
		return nil, fmt.Errorf("decode model list: %w", err)
	}
	return &list, nil
}

// convertToolCalls maps Ollama tool_calls to the common llm.ToolCall type.
func convertToolCalls(calls []ollamaToolCall) []llm.ToolCall {
	out := make([]llm.ToolCall, 0, len(calls))
	for i, c := range calls {
		id := c.ID
		if id == "" {
			id = fmt.Sprintf("call_%d", i)
		}
		args := string(c.Function.Arguments)
		if args == "" {
			args = "{}"
		}
		out = append(out, llm.ToolCall{
			ID:        id,
			Name:      normalizeToolName(c.Function.Name),
			Arguments: args,
		})
	}
	return out
}

// ── Ollama wire types ─────────────────────────────────────────────────────────

type ollamaRequest struct {
	Model    string          `json:"model"`
	Messages []ollamaMessage `json:"messages"`
	Stream   bool            `json:"stream"`
	Options  *ollamaOptions  `json:"options,omitempty"`
	Tools    []ollamaTool    `json:"tools,omitempty"`
}

type ollamaMessage struct {
	Role      string           `json:"role"`
	Content   string           `json:"content"`
	ToolCalls []ollamaToolCall `json:"tool_calls,omitempty"`
}

type ollamaToolCall struct {
	ID       string           `json:"id"`
	Function ollamaToolCallFn `json:"function"`
}

type ollamaToolCallFn struct {
	Name      string          `json:"name"`
	Arguments json.RawMessage `json:"arguments"`
}

type ollamaOptions struct {
	Temperature float64 `json:"temperature,omitempty"`
	NumPredict  int     `json:"num_predict,omitempty"`
	NumCtx      int     `json:"num_ctx,omitempty"`
}

func ollamaChatOptions(req *llm.Request) *ollamaOptions {
	if req.MaxTokens == 0 && req.Temperature == 0 && req.ContextWindow == 0 {
		return nil
	}
	return &ollamaOptions{
		Temperature: req.Temperature,
		NumPredict:  req.MaxTokens,
		NumCtx:      req.ContextWindow,
	}
}

type ollamaTool struct {
	Type     string       `json:"type"`
	Function ollamaToolFn `json:"function"`
}

type ollamaToolFn struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Parameters  json.RawMessage `json:"parameters"`
}

type ollamaChunk struct {
	Model           string        `json:"model"`
	CreatedAt       string        `json:"created_at"`
	Message         ollamaMessage `json:"message"`
	Done            bool          `json:"done"`
	PromptEvalCount int           `json:"prompt_eval_count"`
	EvalCount       int           `json:"eval_count"`
}

type ollamaModelList struct {
	Models []ollamaModelEntry `json:"models"`
}

type ollamaModelEntry struct {
	Name       string `json:"name"`
	ModifiedAt string `json:"modified_at"`
	Size       int64  `json:"size"`
}

// extractThinking pulls the text inside <think>...</think> blocks.
func extractThinking(s string) string {
	const openTag = "<think>"
	const closeTag = "</think>"
	var out strings.Builder
	for {
		start := strings.Index(s, openTag)
		if start == -1 {
			break
		}
		s = s[start+len(openTag):]
		end := strings.Index(s, closeTag)
		if end == -1 {
			out.WriteString(s)
			break
		}
		out.WriteString(s[:end])
		s = s[end+len(closeTag):]
	}
	return out.String()
}

// classifyChatError maps an Ollama HTTP "does not support tools" body onto
// ErrToolsNotSupported so retry logic can use errors.Is instead of substrings.
func classifyChatError(err error) error {
	var httpErr *llm.HTTPStatusError
	if errors.As(err, &httpErr) && strings.Contains(httpErr.Body, "does not support tools") {
		return fmt.Errorf("%w: %w", ErrToolsNotSupported, err)
	}
	return err
}

// reqWithoutTools returns a shallow copy of req with Tools cleared.
func reqWithoutTools(req *llm.Request) *llm.Request {
	cp := *req
	cp.Tools = nil
	return &cp
}
