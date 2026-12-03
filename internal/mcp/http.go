package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sync/atomic"
)

// HTTPClient communicates with an MCP server using plain HTTP POST requests
// with JSON-RPC 2.0 bodies.
//
// This transport works with servers that accept POST requests at a single
// endpoint and return JSON responses synchronously (no SSE streaming needed
// for tool calls).
type HTTPClient struct {
	url     string
	headers map[string]string
	http    *http.Client
	nextID  atomic.Int64
}

// NewHTTPClient creates an HTTP MCP client and performs the initialize handshake.
//
// url is the base endpoint (e.g. "https://example.com/mcp").
// headers are additional HTTP headers sent with every request (e.g. "Authorization").
func NewHTTPClient(ctx context.Context, url string, headers map[string]string, opts ...ClientOption) (Client, error) {
	cfg := applyClientOptions(opts)
	httpClient := cfg.http
	if httpClient == nil {
		httpClient = requestClient()
	}
	c := &HTTPClient{
		url:     url,
		headers: headers,
		http:    httpClient,
	}
	if err := c.initialize(ctx); err != nil {
		return nil, fmt.Errorf("mcp http: initialize: %w", err)
	}
	return c, nil
}

// post encodes req as JSON, POSTs it to c.url, and decodes the response.
func (c *HTTPClient) post(ctx context.Context, req *Request) (*Response, error) {
	body, err := json.Marshal(req)
	if err != nil {
		return nil, err
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.url, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	for k, v := range c.headers {
		httpReq.Header.Set(k, v)
	}

	httpResp, err := c.http.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("http post: %w", err)
	}
	defer func() { _ = httpResp.Body.Close() }() // HTTP body; close error is not actionable

	if httpResp.StatusCode < 200 || httpResp.StatusCode >= 300 {
		raw, _ := io.ReadAll(io.LimitReader(httpResp.Body, 4096))
		return nil, httpStatusError("http "+c.url, httpResp.StatusCode, raw)
	}

	var resp Response
	if err := json.NewDecoder(httpResp.Body).Decode(&resp); err != nil {
		return nil, fmt.Errorf("decode response: %w", err)
	}
	if resp.Error != nil {
		return nil, resp.Error
	}
	return &resp, nil
}

// sendNotification POSTs a JSON-RPC notification (no response expected).
func (c *HTTPClient) sendNotification(ctx context.Context, req *Request) error {
	body, err := json.Marshal(req)
	if err != nil {
		return err
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.url, bytes.NewReader(body))
	if err != nil {
		return err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	for k, v := range c.headers {
		httpReq.Header.Set(k, v)
	}
	httpResp, err := c.http.Do(httpReq)
	if err != nil {
		return err
	}
	_ = httpResp.Body.Close() // HTTP body; close error is not actionable
	return nil
}

func (c *HTTPClient) initialize(ctx context.Context) error {
	params := initializeParams{
		ProtocolVersion: "2025-03-26",
		Capabilities:    map[string]any{},
		ClientInfo:      clientInfo{Name: "ulmi", Version: "0.1"},
	}
	req, err := newRequest(int(c.nextID.Add(1)), "initialize", params)
	if err != nil {
		return err
	}
	if _, err := c.post(ctx, req); err != nil {
		return err
	}
	notif, err := newInitializedNotification(map[string]any{})
	if err != nil {
		return err
	}
	return c.sendNotification(ctx, notif)
}

// ListTools implements Client.
func (c *HTTPClient) ListTools(ctx context.Context) ([]ToolDef, error) {
	req, err := newRequest(int(c.nextID.Add(1)), "tools/list", map[string]any{})
	if err != nil {
		return nil, err
	}
	resp, err := c.post(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("tools/list: %w", err)
	}
	var result toolsListResult
	if err := json.Unmarshal(resp.Result, &result); err != nil {
		return nil, fmt.Errorf("tools/list decode: %w", err)
	}
	return toolsOrEmpty(result.Tools), nil
}

// Call implements Client.
func (c *HTTPClient) Call(ctx context.Context, name string, args json.RawMessage) (string, error) {
	params := toolCallParams{Name: name, Arguments: args}
	req, err := newRequest(int(c.nextID.Add(1)), "tools/call", params)
	if err != nil {
		return "", err
	}
	resp, err := c.post(ctx, req)
	if err != nil {
		return "", fmt.Errorf("tools/call %q: %w", name, err)
	}
	var result toolCallResult
	if err := json.Unmarshal(resp.Result, &result); err != nil {
		return "", fmt.Errorf("tools/call %q decode: %w", name, err)
	}
	text := extractText(result)
	if result.IsError {
		return "", fmt.Errorf("mcp tool %q returned error: %s", name, text)
	}
	return text, nil
}

// ListResources implements Client.
func (c *HTTPClient) ListResources(ctx context.Context) ([]ResourceDef, error) {
	req, err := newRequest(int(c.nextID.Add(1)), "resources/list", map[string]any{})
	if err != nil {
		return nil, err
	}
	resp, err := c.post(ctx, req)
	if err != nil {
		return optionalList[ResourceDef](err)
	}
	var result resourcesListResult
	if err := json.Unmarshal(resp.Result, &result); err != nil {
		return optionalList[ResourceDef](err)
	}
	return result.Resources, nil
}

// ReadResource implements Client.
func (c *HTTPClient) ReadResource(ctx context.Context, uri string) ([]ResourceContent, error) {
	params := resourceReadParams{URI: uri}
	req, err := newRequest(int(c.nextID.Add(1)), "resources/read", params)
	if err != nil {
		return nil, err
	}
	resp, err := c.post(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("resources/read %q: %w", uri, err)
	}
	var result resourceReadResult
	if err := json.Unmarshal(resp.Result, &result); err != nil {
		return nil, fmt.Errorf("resources/read %q decode: %w", uri, err)
	}
	return result.Contents, nil
}

// ListPrompts implements Client.
func (c *HTTPClient) ListPrompts(ctx context.Context) ([]PromptDef, error) {
	req, err := newRequest(int(c.nextID.Add(1)), "prompts/list", map[string]any{})
	if err != nil {
		return nil, err
	}
	resp, err := c.post(ctx, req)
	if err != nil {
		return optionalList[PromptDef](err)
	}
	var result promptsListResult
	if err := json.Unmarshal(resp.Result, &result); err != nil {
		return optionalList[PromptDef](err)
	}
	return result.Prompts, nil
}

// GetPrompt implements Client.
func (c *HTTPClient) GetPrompt(ctx context.Context, name string, args map[string]string) ([]PromptMessage, error) {
	params := promptGetParams{Name: name, Arguments: args}
	req, err := newRequest(int(c.nextID.Add(1)), "prompts/get", params)
	if err != nil {
		return nil, err
	}
	resp, err := c.post(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("prompts/get %q: %w", name, err)
	}
	var result promptGetResult
	if err := json.Unmarshal(resp.Result, &result); err != nil {
		return nil, fmt.Errorf("prompts/get %q decode: %w", name, err)
	}
	return result.Messages, nil
}

// Close is a no-op for the HTTP transport (stateless connections).
func (c *HTTPClient) Close(_ context.Context) error { return nil }
