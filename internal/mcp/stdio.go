package mcp

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"sync/atomic"
)

// StdioClient communicates with an MCP server over a child process's
// stdin/stdout using newline-delimited JSON-RPC 2.0 messages.
type StdioClient struct {
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	stdout *bufio.Scanner

	mu      sync.Mutex
	nextID  atomic.Int64
	pending map[int64]chan *Response
}

// NewStdioClient starts command with args as a child process and performs the
// MCP initialize handshake.
//
// env is merged with the current process environment before the child is started.
// Returns a ready-to-use Client, or an error if the process cannot be started
// or the handshake fails.
func NewStdioClient(ctx context.Context, command []string, env map[string]string) (Client, error) {
	if len(command) == 0 || strings.TrimSpace(command[0]) == "" {
		return nil, fmt.Errorf("mcp stdio: command must not be empty")
	}

	cmd := exec.CommandContext(ctx, command[0], command[1:]...) //nolint:gosec // G204: argv is the user-configured MCP server, not interpolated input
	cmd.Stderr = os.Stderr                                      // surface subprocess errors to the user

	// Merge environment.
	cmd.Env = os.Environ()
	for k, v := range env {
		cmd.Env = append(cmd.Env, k+"="+v)
	}

	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, fmt.Errorf("mcp stdio: stdin pipe: %w", err)
	}
	stdoutPipe, err := cmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("mcp stdio: stdout pipe: %w", err)
	}

	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("mcp stdio: start %q: %w", command[0], err)
	}

	c := &StdioClient{
		cmd:     cmd,
		stdin:   stdin,
		stdout:  bufio.NewScanner(stdoutPipe),
		pending: make(map[int64]chan *Response),
	}

	// Start the response dispatcher goroutine.
	go c.readLoop()

	// Perform the MCP initialize handshake.
	if err := c.initialize(ctx); err != nil {
		_ = c.Close(ctx) // best-effort teardown; Close error would hide initialize err
		return nil, fmt.Errorf("mcp stdio: initialize: %w", err)
	}

	return c, nil
}

// readLoop continuously reads lines from stdout and dispatches responses to
// waiting callers via pending channels.  It exits when the subprocess closes
// its stdout.
func (c *StdioClient) readLoop() {
	for c.stdout.Scan() {
		line := c.stdout.Bytes()
		var resp Response
		if err := json.Unmarshal(line, &resp); err != nil {
			continue // skip malformed lines (e.g. server debug output)
		}

		// Retrieve the numeric ID.
		id, ok := numericID(resp.ID)
		if !ok {
			continue // notification or unknown ID type — ignore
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

// send encodes req as JSON and writes it to the child's stdin followed by a newline.
func (c *StdioClient) send(req *Request) error {
	data, err := json.Marshal(req)
	if err != nil {
		return err
	}
	data = append(data, '\n')
	c.mu.Lock()
	defer c.mu.Unlock()
	_, err = c.stdin.Write(data)
	return err
}

// call sends req and waits for the matching response.
func (c *StdioClient) call(ctx context.Context, req *Request) (*Response, error) {
	id := c.nextID.Add(1)
	req.ID = id

	ch := make(chan *Response, 1)
	c.mu.Lock()
	c.pending[id] = ch
	c.mu.Unlock()

	if err := c.send(req); err != nil {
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
	case <-ctx.Done():
		c.mu.Lock()
		delete(c.pending, id)
		c.mu.Unlock()
		return nil, ctx.Err()
	}
}

// initialize performs the MCP initialize + notifications/initialized handshake.
func (c *StdioClient) initialize(ctx context.Context) error {
	params := initializeParams{
		ProtocolVersion: "2025-03-26",
		Capabilities:    map[string]any{},
		ClientInfo:      clientInfo{Name: "ulmi", Version: "0.1"},
	}
	req, err := newRequest(0, "initialize", params)
	if err != nil {
		return err
	}
	req.ID = c.nextID.Add(1)

	if _, err := c.call(ctx, req); err != nil {
		return err
	}

	// Send the initialized notification (no response expected).
	notif, err := newInitializedNotification(map[string]any{})
	if err != nil {
		return err
	}
	return c.send(notif)
}

// ListTools implements Client.
func (c *StdioClient) ListTools(ctx context.Context) ([]ToolDef, error) {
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
func (c *StdioClient) Call(ctx context.Context, name string, args json.RawMessage) (string, error) {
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
func (c *StdioClient) ListResources(ctx context.Context) ([]ResourceDef, error) {
	req, err := newRequest(int(c.nextID.Add(1)), "resources/list", map[string]any{})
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
func (c *StdioClient) ReadResource(ctx context.Context, uri string) ([]ResourceContent, error) {
	params := resourceReadParams{URI: uri}
	req, err := newRequest(int(c.nextID.Add(1)), "resources/read", params)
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
func (c *StdioClient) ListPrompts(ctx context.Context) ([]PromptDef, error) {
	req, err := newRequest(int(c.nextID.Add(1)), "prompts/list", map[string]any{})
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
func (c *StdioClient) GetPrompt(ctx context.Context, name string, args map[string]string) ([]PromptMessage, error) {
	params := promptGetParams{Name: name, Arguments: args}
	req, err := newRequest(int(c.nextID.Add(1)), "prompts/get", params)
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

// Close stops the child process and releases resources.
func (c *StdioClient) Close(ctx context.Context) error {
	_ = c.stdin.Close() // stdin pipe; close error is not actionable after kill
	_ = c.cmd.Process.Kill()
	waitErr := c.cmd.Wait()
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("mcp stdio: close: %w", err)
	}
	return waitErr
}

// numericID extracts an int64 ID from the any value returned by JSON decoding.
// JSON numbers unmarshal as float64 unless the decoder is configured otherwise.
func numericID(v any) (int64, bool) {
	switch id := v.(type) {
	case float64:
		return int64(id), true
	case int64:
		return id, true
	case int:
		return int64(id), true
	default:
		return 0, false
	}
}
