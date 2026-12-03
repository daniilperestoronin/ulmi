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
	"time"
)

// StreamableClient implements the MCP Streamable HTTP transport (2025-03-26+).
//
// All messages are sent via POST to a single endpoint. The server may respond
// with either Content-Type: application/json (single JSON-RPC response) or
// Content-Type: text/event-stream (SSE stream with one or more responses).
//
// Session management is handled via Mcp-Session-Id header.
type StreamableClient struct {
	url     string
	headers map[string]string
	http    *http.Client
	nextID  atomic.Int64

	mu              sync.RWMutex
	sessionID       string
	protocolVersion string
}

// sessionDeleteTimeout bounds the DELETE that terminates a streamable HTTP session.
const sessionDeleteTimeout = 5 * time.Second

// NewStreamableClient creates a Streamable HTTP MCP client and performs
// the initialize handshake.
func NewStreamableClient(ctx context.Context, url string, headers map[string]string, opts ...ClientOption) (Client, error) {
	cfg := applyClientOptions(opts)
	httpClient := cfg.http
	if httpClient == nil {
		httpClient = streamClient()
	}
	c := &StreamableClient{
		url:     url,
		headers: headers,
		http:    httpClient,
	}
	if err := c.initialize(ctx); err != nil {
		return nil, fmt.Errorf("mcp streamable: initialize: %w", err)
	}
	return c, nil
}

func (c *StreamableClient) initialize(ctx context.Context) error {
	params := initializeParams{
		ProtocolVersion: "2025-03-26",
		Capabilities:    map[string]any{},
		ClientInfo:      clientInfo{Name: "ulmi", Version: "0.1"},
	}
	req, err := newRequest(int(c.nextID.Add(1)), "initialize", params)
	if err != nil {
		return err
	}

	resp, err := c.doRequest(ctx, req)
	if err != nil {
		return err
	}

	// Extract negotiated protocol version from the response.
	var initResult struct {
		ProtocolVersion string `json:"protocolVersion"`
	}
	if resp.Result != nil {
		_ = json.Unmarshal(resp.Result, &initResult)
	}
	if initResult.ProtocolVersion != "" {
		c.setProtoVersion(initResult.ProtocolVersion)
	} else {
		c.setProtoVersion("2025-03-26")
	}

	// Send initialized notification.
	notif, err := newInitializedNotification(map[string]any{})
	if err != nil {
		return err
	}
	return c.sendNotification(ctx, notif)
}

// doRequest sends a JSON-RPC request and waits for the response.
// Handles both application/json and text/event-stream responses.
func (c *StreamableClient) doRequest(ctx context.Context, req *Request) (*Response, error) {
	body, err := json.Marshal(req)
	if err != nil {
		return nil, err
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.url, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "application/json, text/event-stream")
	c.applySessionHeaders(httpReq)
	for k, v := range c.headers {
		httpReq.Header.Set(k, v)
	}

	httpResp, err := c.http.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("post %q: %w", c.url, err)
	}
	defer func() { _ = httpResp.Body.Close() }() // HTTP body; close error is not actionable

	c.setSession(httpResp.Header.Get("Mcp-Session-Id"))

	if httpResp.StatusCode < 200 || httpResp.StatusCode >= 300 {
		raw, _ := io.ReadAll(io.LimitReader(httpResp.Body, 4096))
		return nil, httpStatusError("POST "+c.url, httpResp.StatusCode, raw)
	}

	ct := httpResp.Header.Get("Content-Type")
	switch {
	case strings.HasPrefix(ct, "text/event-stream"):
		return c.readSSEResponse(httpResp.Body, req.ID)
	default:
		var resp Response
		if err := json.NewDecoder(httpResp.Body).Decode(&resp); err != nil {
			return nil, fmt.Errorf("decode response: %w", err)
		}
		if resp.Error != nil {
			return nil, resp.Error
		}
		return &resp, nil
	}
}

// readSSEResponse reads an SSE stream from the response body and finds the
// response matching the given request ID.
func (c *StreamableClient) readSSEResponse(body io.Reader, requestID any) (*Response, error) {
	reqID, _ := numericID(requestID)

	scanner := bufio.NewScanner(body)
	var data strings.Builder

	for scanner.Scan() {
		line := scanner.Text()

		if line == "" {
			if data.Len() > 0 {
				var resp Response
				if err := json.Unmarshal([]byte(data.String()), &resp); err == nil {
					respID, _ := numericID(resp.ID)
					if respID == reqID {
						if resp.Error != nil {
							return nil, resp.Error
						}
						return &resp, nil
					}
				}
				data.Reset()
			}
			continue
		}

		if strings.HasPrefix(line, "data:") {
			if data.Len() > 0 {
				data.WriteByte('\n')
			}
			data.WriteString(strings.TrimSpace(strings.TrimPrefix(line, "data:")))
		}
	}

	// Try the last event if the stream ends without a trailing blank line.
	if data.Len() > 0 {
		var resp Response
		if err := json.Unmarshal([]byte(data.String()), &resp); err == nil {
			if resp.Error != nil {
				return nil, resp.Error
			}
			return &resp, nil
		}
	}

	return nil, fmt.Errorf("no matching response in SSE stream")
}

// sendNotification POSTs a notification (no response expected).
func (c *StreamableClient) sendNotification(ctx context.Context, req *Request) error {
	body, err := json.Marshal(req)
	if err != nil {
		return err
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.url, bytes.NewReader(body))
	if err != nil {
		return err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "application/json, text/event-stream")
	c.applySessionHeaders(httpReq)
	for k, v := range c.headers {
		httpReq.Header.Set(k, v)
	}
	httpResp, err := c.http.Do(httpReq)
	if err != nil {
		return err
	}
	_ = httpResp.Body.Close() // HTTP body; close error is not actionable
	c.setSession(httpResp.Header.Get("Mcp-Session-Id"))
	return nil
}

func (c *StreamableClient) session() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.sessionID
}

func (c *StreamableClient) setSession(sid string) {
	if sid == "" {
		return
	}
	c.mu.Lock()
	c.sessionID = sid
	c.mu.Unlock()
}

func (c *StreamableClient) protoVersion() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.protocolVersion
}

func (c *StreamableClient) setProtoVersion(v string) {
	c.mu.Lock()
	c.protocolVersion = v
	c.mu.Unlock()
}

func (c *StreamableClient) applySessionHeaders(req *http.Request) {
	sid := c.session()
	ver := c.protoVersion()
	if sid != "" {
		req.Header.Set("Mcp-Session-Id", sid)
	}
	if ver != "" {
		req.Header.Set("MCP-Protocol-Version", ver)
	}
}

// ListTools implements Client.
func (c *StreamableClient) ListTools(ctx context.Context) ([]ToolDef, error) {
	req, err := newRequest(int(c.nextID.Add(1)), "tools/list", map[string]any{})
	if err != nil {
		return nil, err
	}
	resp, err := c.doRequest(ctx, req)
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
func (c *StreamableClient) Call(ctx context.Context, name string, args json.RawMessage) (string, error) {
	params := toolCallParams{Name: name, Arguments: args}
	req, err := newRequest(int(c.nextID.Add(1)), "tools/call", params)
	if err != nil {
		return "", err
	}
	resp, err := c.doRequest(ctx, req)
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
func (c *StreamableClient) ListResources(ctx context.Context) ([]ResourceDef, error) {
	req, err := newRequest(int(c.nextID.Add(1)), "resources/list", map[string]any{})
	if err != nil {
		return nil, err
	}
	resp, err := c.doRequest(ctx, req)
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
func (c *StreamableClient) ReadResource(ctx context.Context, uri string) ([]ResourceContent, error) {
	params := resourceReadParams{URI: uri}
	req, err := newRequest(int(c.nextID.Add(1)), "resources/read", params)
	if err != nil {
		return nil, err
	}
	resp, err := c.doRequest(ctx, req)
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
func (c *StreamableClient) ListPrompts(ctx context.Context) ([]PromptDef, error) {
	req, err := newRequest(int(c.nextID.Add(1)), "prompts/list", map[string]any{})
	if err != nil {
		return nil, err
	}
	resp, err := c.doRequest(ctx, req)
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
func (c *StreamableClient) GetPrompt(ctx context.Context, name string, args map[string]string) ([]PromptMessage, error) {
	params := promptGetParams{Name: name, Arguments: args}
	req, err := newRequest(int(c.nextID.Add(1)), "prompts/get", params)
	if err != nil {
		return nil, err
	}
	resp, err := c.doRequest(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("prompts/get %q: %w", name, err)
	}
	var result promptGetResult
	if err := json.Unmarshal(resp.Result, &result); err != nil {
		return nil, fmt.Errorf("prompts/get %q decode: %w", name, err)
	}
	return result.Messages, nil
}

// Close terminates the session if one was established.
// HTTP failures are returned (Manager logs them); they are not silently ignored.
// The DELETE is bounded by sessionDeleteTimeout derived from ctx. If ctx is
// already cancelled, Close returns ctx.Err() without waiting out the timeout.
func (c *StreamableClient) Close(ctx context.Context) error {
	sid := c.session()
	if sid == "" {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, sessionDeleteTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, c.url, nil)
	if err != nil {
		return fmt.Errorf("mcp streamable: delete session request: %w", err)
	}
	req.Header.Set("Mcp-Session-Id", sid)
	for k, v := range c.headers {
		req.Header.Set(k, v)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("mcp streamable: delete session: %w", err)
	}
	defer func() { _ = resp.Body.Close() }() // HTTP body; close error is not actionable
	if resp.StatusCode >= 400 {
		return fmt.Errorf("mcp streamable: delete session: HTTP %d", resp.StatusCode)
	}
	return nil
}
