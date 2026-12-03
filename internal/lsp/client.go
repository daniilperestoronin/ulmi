package lsp

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// ── JSON-RPC 2.0 wire types ───────────────────────────────────────────────────

const jsonrpcVersion = "2.0"

// shutdownTimeout bounds the LSP shutdown request during Close.
const shutdownTimeout = 3 * time.Second

// rpcRequest is a JSON-RPC 2.0 request or notification.
type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      any             `json:"id,omitempty"` // nil for notifications
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

// rpcResponse is a JSON-RPC 2.0 response.
type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      any             `json:"id"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

// rpcError is a JSON-RPC 2.0 error object.
type rpcError struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data,omitempty"`
}

// Error implements the error interface for a JSON-RPC 2.0 error object.
func (e *rpcError) Error() string {
	return fmt.Sprintf("lsp rpc error %d: %s", e.Code, e.Message)
}

// ── Client ────────────────────────────────────────────────────────────────────

// Client communicates with an LSP server over a child process's stdin/stdout
// using Content-Length–framed JSON-RPC 2.0 messages.
//
// All methods are safe to call concurrently.  The client must be closed when
// done to stop the server process.
type Client struct {
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	reader *bufio.Reader

	mu      sync.Mutex
	nextID  atomic.Int64
	pending map[int64]chan *rpcResponse

	// serverCapabilities is populated after Initialize completes.
	serverCapabilities map[string]any
}

// NewClient starts command as a child LSP server and performs the
// LSP initialize / initialized handshake.
//
// rootURI should be the workspace root as a file:// URI (e.g. "file:///home/user/project").
// env is merged with the current process environment.
func NewClient(ctx context.Context, command []string, rootURI string, env map[string]string) (*Client, error) {
	if len(command) == 0 || strings.TrimSpace(command[0]) == "" {
		return nil, fmt.Errorf("lsp: command must not be empty")
	}

	cmd := exec.CommandContext(ctx, command[0], command[1:]...) //nolint:gosec // G204: argv is the user-configured language server, not interpolated input
	cmd.Stderr = os.Stderr

	cmd.Env = os.Environ()
	for k, v := range env {
		cmd.Env = append(cmd.Env, k+"="+v)
	}

	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, fmt.Errorf("lsp: stdin pipe: %w", err)
	}
	stdoutPipe, err := cmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("lsp: stdout pipe: %w", err)
	}

	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("lsp: start %q: %w", command[0], err)
	}

	c := &Client{
		cmd:     cmd,
		stdin:   stdin,
		reader:  bufio.NewReader(stdoutPipe),
		pending: make(map[int64]chan *rpcResponse),
	}

	go c.readLoop()

	if err := c.initialize(ctx, rootURI); err != nil {
		_ = c.Close(ctx) // best-effort teardown; Close error would hide initialize err
		return nil, fmt.Errorf("lsp: initialize: %w", err)
	}

	return c, nil
}

// ── Message framing ───────────────────────────────────────────────────────────

// writeMessage writes a JSON-RPC message with the Content-Length header.
func (c *Client) writeMessage(msg any) error {
	body, err := json.Marshal(msg)
	if err != nil {
		return err
	}
	header := fmt.Sprintf("Content-Length: %d\r\n\r\n", len(body))

	c.mu.Lock()
	defer c.mu.Unlock()
	if _, err := io.WriteString(c.stdin, header); err != nil {
		return err
	}
	_, err = c.stdin.Write(body)
	return err
}

// readMessage reads the next Content-Length–framed message from the server.
func (c *Client) readMessage() (json.RawMessage, error) {
	// Read headers until blank line.
	contentLen := -1
	for {
		line, err := c.reader.ReadString('\n')
		if err != nil {
			return nil, err
		}
		line = strings.TrimRight(line, "\r\n")
		if line == "" {
			break // end of headers
		}
		const prefix = "Content-Length: "
		if strings.HasPrefix(line, prefix) {
			n, err := strconv.Atoi(strings.TrimPrefix(line, prefix))
			if err != nil {
				return nil, fmt.Errorf("lsp: invalid Content-Length: %w", err)
			}
			contentLen = n
		}
	}
	if contentLen < 0 {
		return nil, fmt.Errorf("lsp: no Content-Length header received")
	}

	buf := make([]byte, contentLen)
	if _, err := io.ReadFull(c.reader, buf); err != nil {
		return nil, fmt.Errorf("lsp: read body: %w", err)
	}
	return buf, nil
}

// ── Read loop ─────────────────────────────────────────────────────────────────

func (c *Client) readLoop() {
	for {
		raw, err := c.readMessage()
		if err != nil {
			// EOF / process exit: drain pending with an error.
			c.drainPending(err)
			return
		}

		var resp rpcResponse
		if err := json.Unmarshal(raw, &resp); err != nil {
			continue // skip malformed messages
		}

		id, ok := numericID(resp.ID)
		if !ok {
			continue // notification — ignore for now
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

func (c *Client) drainPending(err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	errResp := &rpcResponse{Error: &rpcError{Message: err.Error()}}
	for id, ch := range c.pending {
		ch <- errResp
		delete(c.pending, id)
	}
}

// ── Call / Notify ─────────────────────────────────────────────────────────────

// Call sends a request and blocks until the response arrives.
// params is encoded with encoding/json; any is required because JSON-RPC
// methods take heterogeneous structs (or nil).
func (c *Client) Call(ctx context.Context, method string, params any) (json.RawMessage, error) {
	id := c.nextID.Add(1)

	raw, err := json.Marshal(params)
	if err != nil {
		return nil, err
	}
	req := &rpcRequest{JSONRPC: jsonrpcVersion, ID: id, Method: method, Params: raw}

	ch := make(chan *rpcResponse, 1)
	c.mu.Lock()
	c.pending[id] = ch
	c.mu.Unlock()

	if err := c.writeMessage(req); err != nil {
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
		return resp.Result, nil
	case <-ctx.Done():
		c.mu.Lock()
		delete(c.pending, id)
		c.mu.Unlock()
		return nil, ctx.Err()
	}
}

// Notify sends a JSON-RPC notification (no response expected).
// params is encoded with encoding/json; any is required because notification
// payloads vary by method (or are nil).
func (c *Client) Notify(method string, params any) error {
	raw, err := json.Marshal(params)
	if err != nil {
		return err
	}
	return c.writeMessage(&rpcRequest{JSONRPC: jsonrpcVersion, Method: method, Params: raw})
}

// ── LSP handshake ─────────────────────────────────────────────────────────────

func (c *Client) initialize(ctx context.Context, rootURI string) error {
	params := InitializeParams{
		ProcessID:  os.Getpid(),
		RootURI:    rootURI,
		ClientInfo: clientInfo{Name: "ulmi", Version: "0.1"},
		Capabilities: ClientCapabilities{
			TextDocument: TextDocumentClientCapabilities{
				Hover: HoverClientCapabilities{ContentFormat: []string{"plaintext", "markdown"}},
			},
		},
	}

	result, err := c.Call(ctx, "initialize", params)
	if err != nil {
		return err
	}

	// Parse capabilities (best-effort; used for feature detection).
	var initResult struct {
		Capabilities map[string]any `json:"capabilities"`
	}
	_ = json.Unmarshal(result, &initResult)
	c.serverCapabilities = initResult.Capabilities

	// Send initialized notification.
	return c.Notify("initialized", map[string]any{})
}

// Capabilities returns the server capabilities as reported during initialize.
// The returned map is a shallow copy; map[string]any is required because the
// LSP initialize result is an open JSON object.
func (c *Client) Capabilities() map[string]any {
	if c.serverCapabilities == nil {
		return map[string]any{}
	}
	out := make(map[string]any, len(c.serverCapabilities))
	for k, v := range c.serverCapabilities {
		out[k] = v
	}
	return out
}

// ── Close ─────────────────────────────────────────────────────────────────────

// Close sends an LSP shutdown/exit sequence and stops the server process.
// The shutdown RPC is bounded by shutdownTimeout derived from ctx. If ctx is
// already cancelled, Close returns ctx.Err() after killing the process.
func (c *Client) Close(ctx context.Context) error {
	shutdownCtx, cancel := context.WithTimeout(ctx, shutdownTimeout)
	defer cancel()
	// Shutdown may fail if the process already exited.
	_, _ = c.Call(shutdownCtx, "shutdown", nil)
	_ = c.Notify("exit", nil)
	if c.stdin != nil {
		_ = c.stdin.Close() // stdin pipe; close error is not actionable after shutdown
	}
	if c.cmd != nil && c.cmd.Process != nil {
		_ = c.cmd.Process.Kill()
	}
	var waitErr error
	if c.cmd != nil {
		waitErr = c.cmd.Wait()
	}
	if err := shutdownCtx.Err(); err != nil {
		return fmt.Errorf("lsp: close: %w", err)
	}
	if waitErr != nil {
		return fmt.Errorf("lsp: wait for server: %w", waitErr)
	}
	return nil
}

// ── Helpers ───────────────────────────────────────────────────────────────────

// numericID extracts an int64 ID from the any value returned by JSON decoding.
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
