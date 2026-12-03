package mcp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
)

// SSEClient communicates with an MCP server using the SSE transport.
//
// Handshake and request flow:
//   - GET <baseURL> with Accept: text/event-stream → receives an event stream
//   - The server sends an "endpoint" event with the POST URL for requests
//   - POST <endpoint> sends JSON-RPC requests
//   - Responses arrive on the SSE stream matched by JSON-RPC ID
type SSEClient struct {
	baseURL string
	headers map[string]string
	http    *http.Client

	postURL string
	nextID  atomic.Int64

	mu      sync.Mutex
	pending map[int64]chan *Response

	cancel context.CancelFunc
	done   chan struct{}
}

// NewSSEClient connects to an MCP server using SSE transport and performs
// the initialize handshake.
func NewSSEClient(ctx context.Context, url string, headers map[string]string, opts ...ClientOption) (Client, error) {
	cfg := applyClientOptions(opts)
	httpClient := cfg.http
	if httpClient == nil {
		httpClient = streamClient()
	}
	c := &SSEClient{
		baseURL: url,
		headers: headers,
		http:    httpClient,
		pending: make(map[int64]chan *Response),
		done:    make(chan struct{}),
	}

	sseCtx, cancel := context.WithCancel(ctx)
	c.cancel = cancel

	if err := c.connectSSE(sseCtx); err != nil {
		cancel()
		return nil, fmt.Errorf("mcp sse: connect: %w", err)
	}

	if err := c.initialize(ctx); err != nil {
		_ = c.Close(ctx) // best-effort teardown; Close error would hide initialize err
		return nil, fmt.Errorf("mcp sse: initialize: %w", err)
	}

	return c, nil
}

func (c *SSEClient) connectSSE(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "text/event-stream")
	for k, v := range c.headers {
		req.Header.Set(k, v)
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("get %q: %w", c.baseURL, err)
	}
	if resp.StatusCode != http.StatusOK {
		_ = resp.Body.Close() // HTTP body; close error is not actionable
		return httpStatusError("GET "+c.baseURL, resp.StatusCode, nil)
	}

	endpointCh := make(chan string, 1)
	go c.readSSEStream(resp.Body, endpointCh)

	select {
	case endpoint := <-endpointCh:
		c.postURL = resolveEndpoint(c.baseURL, endpoint)
		return nil
	case <-c.done:
		return fmt.Errorf("sse stream closed before endpoint received")
	case <-ctx.Done():
		_ = resp.Body.Close() // HTTP body; close error is not actionable
		return ctx.Err()
	}
}

func (c *SSEClient) readSSEStream(body io.ReadCloser, endpointCh chan<- string) {
	defer func() {
		_ = body.Close() // SSE stream body; close error is not actionable
		close(c.done)
	}()

	scanner := bufio.NewScanner(body)
	var eventType string
	var data strings.Builder
	endpointSent := false

	for scanner.Scan() {
		line := scanner.Text()

		if line == "" {
			if data.Len() > 0 {
				c.handleSSEEvent(eventType, data.String(), endpointCh, &endpointSent)
				eventType = ""
				data.Reset()
			}
			continue
		}

		switch {
		case strings.HasPrefix(line, "event:"):
			eventType = strings.TrimSpace(strings.TrimPrefix(line, "event:"))
		case strings.HasPrefix(line, "data:"):
			if data.Len() > 0 {
				data.WriteByte('\n')
			}
			data.WriteString(strings.TrimSpace(strings.TrimPrefix(line, "data:")))
		}
	}
}

func (c *SSEClient) handleSSEEvent(eventType, data string, endpointCh chan<- string, endpointSent *bool) {
	switch eventType {
	case "endpoint":
		if !*endpointSent {
			endpointCh <- data
			*endpointSent = true
		}
	case "message", "":
		var resp Response
		if err := json.Unmarshal([]byte(data), &resp); err != nil {
			return
		}
		id, ok := numericID(resp.ID)
		if !ok {
			return
		}
		c.mu.Lock()
		ch, exists := c.pending[id]
		if exists {
			delete(c.pending, id)
		}
		c.mu.Unlock()
		if exists {
			ch <- &resp
		}
	}
}

func (c *SSEClient) post(ctx context.Context, req *Request) error {
	body, err := json.Marshal(req)
	if err != nil {
		return err
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.postURL, bytes.NewReader(body))
	if err != nil {
		return err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	for k, v := range c.headers {
		httpReq.Header.Set(k, v)
	}

	httpResp, err := c.http.Do(httpReq)
	if err != nil {
		return fmt.Errorf("post %q: %w", c.postURL, err)
	}
	_ = httpResp.Body.Close() // HTTP body; close error is not actionable

	if httpResp.StatusCode < 200 || httpResp.StatusCode >= 300 {
		return httpStatusError("POST "+c.postURL, httpResp.StatusCode, nil)
	}
	return nil
}

func (c *SSEClient) call(ctx context.Context, req *Request) (*Response, error) {
	id := c.nextID.Add(1)
	req.ID = id

	ch := make(chan *Response, 1)
	c.mu.Lock()
	c.pending[id] = ch
	c.mu.Unlock()

	if err := c.post(ctx, req); err != nil {
		c.mu.Lock()
		delete(c.pending, id)
		c.mu.Unlock()
		return nil, err
	}

	select {
	case resp := <-ch:
		if resp.Error != nil {
			return nil, resp.Error
		}
		return resp, nil
	case <-c.done:
		return nil, fmt.Errorf("sse stream closed")
	case <-ctx.Done():
		c.mu.Lock()
		delete(c.pending, id)
		c.mu.Unlock()
		return nil, ctx.Err()
	}
}

func (c *SSEClient) initialize(ctx context.Context) error {
	params := initializeParams{
		ProtocolVersion: "2025-03-26",
		Capabilities:    map[string]any{},
		ClientInfo:      clientInfo{Name: "ulmi", Version: "0.1"},
	}
	req, err := newRequest(0, "initialize", params)
	if err != nil {
		return err
	}
	if _, err := c.call(ctx, req); err != nil {
		return err
	}

	notif, err := newInitializedNotification(map[string]any{})
	if err != nil {
		return err
	}
	return c.post(ctx, notif)
}

// ListTools implements Client.
func (c *SSEClient) ListTools(ctx context.Context) ([]ToolDef, error) {
	req, err := newRequest(0, "tools/list", map[string]any{})
	if err != nil {
		return nil, err
	}
	resp, err := c.call(ctx, req)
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
func (c *SSEClient) Call(ctx context.Context, name string, args json.RawMessage) (string, error) {
	params := toolCallParams{Name: name, Arguments: args}
	req, err := newRequest(0, "tools/call", params)
	if err != nil {
		return "", err
	}
	resp, err := c.call(ctx, req)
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
func (c *SSEClient) ListResources(ctx context.Context) ([]ResourceDef, error) {
	req, err := newRequest(0, "resources/list", map[string]any{})
	if err != nil {
		return nil, err
	}
	resp, err := c.call(ctx, req)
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
func (c *SSEClient) ReadResource(ctx context.Context, uri string) ([]ResourceContent, error) {
	params := resourceReadParams{URI: uri}
	req, err := newRequest(0, "resources/read", params)
	if err != nil {
		return nil, err
	}
	resp, err := c.call(ctx, req)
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
func (c *SSEClient) ListPrompts(ctx context.Context) ([]PromptDef, error) {
	req, err := newRequest(0, "prompts/list", map[string]any{})
	if err != nil {
		return nil, err
	}
	resp, err := c.call(ctx, req)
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
func (c *SSEClient) GetPrompt(ctx context.Context, name string, args map[string]string) ([]PromptMessage, error) {
	params := promptGetParams{Name: name, Arguments: args}
	req, err := newRequest(0, "prompts/get", params)
	if err != nil {
		return nil, err
	}
	resp, err := c.call(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("prompts/get %q: %w", name, err)
	}
	var result promptGetResult
	if err := json.Unmarshal(resp.Result, &result); err != nil {
		return nil, fmt.Errorf("prompts/get %q decode: %w", name, err)
	}
	return result.Messages, nil
}

// Close terminates the SSE connection and releases resources.
func (c *SSEClient) Close(ctx context.Context) error {
	c.cancel()
	select {
	case <-c.done:
		return nil
	case <-ctx.Done():
		return fmt.Errorf("mcp sse: close: %w", ctx.Err())
	}
}

// resolveEndpoint resolves a potentially relative endpoint URL against the base.
func resolveEndpoint(baseURL, endpoint string) string {
	if strings.HasPrefix(endpoint, "http://") || strings.HasPrefix(endpoint, "https://") {
		return endpoint
	}
	// Relative path: join with base URL origin.
	idx := strings.Index(baseURL, "://")
	if idx < 0 {
		return endpoint
	}
	afterScheme := baseURL[idx+3:]
	slashIdx := strings.Index(afterScheme, "/")
	if slashIdx < 0 {
		return baseURL + endpoint
	}
	return baseURL[:idx+3+slashIdx] + endpoint
}
