package websearch

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	defaultExaURL = "https://mcp.exa.ai/mcp"
	exaTimeout    = 25 * time.Second
)

// SearchArgs are arguments for Exa's web_search_exa tool.
type SearchArgs struct {
	Query      string `json:"query"`
	NumResults int    `json:"numResults,omitempty"`
	Type       string `json:"type,omitempty"`
	Livecrawl  string `json:"livecrawl,omitempty"`
}

type rpcRequest struct {
	JSONRPC string `json:"jsonrpc"`
	ID      int    `json:"id"`
	Method  string `json:"method"`
	Params  any    `json:"params"`
}

type toolsCallParams struct {
	Name      string     `json:"name"`
	Arguments SearchArgs `json:"arguments"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      int             `json:"id"`
	Result  json.RawMessage `json:"result"`
	Error   *rpcError       `json:"error"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type toolResult struct {
	Content []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	} `json:"content"`
	IsError bool `json:"isError"`
}

// Client calls the Exa hosted MCP endpoint.
type Client struct {
	HTTP     *http.Client
	Endpoint string
	APIKey   string
}

func (c *Client) endpoint() string {
	base := c.Endpoint
	if base == "" {
		base = defaultExaURL
	}
	if c.APIKey == "" {
		return base
	}
	u, err := url.Parse(base)
	if err != nil {
		return base
	}
	q := u.Query()
	if q.Get("exaApiKey") == "" {
		q.Set("exaApiKey", c.APIKey)
		u.RawQuery = q.Encode()
	}
	return u.String()
}

func (c *Client) postExa(ctx context.Context, args SearchArgs) ([]byte, string, error) {
	httpClient := c.HTTP
	if httpClient == nil {
		httpClient = &http.Client{Timeout: exaTimeout}
	}

	body, err := json.Marshal(rpcRequest{
		JSONRPC: "2.0",
		ID:      1,
		Method:  "tools/call",
		Params: toolsCallParams{
			Name:      "web_search_exa",
			Arguments: args,
		},
	})
	if err != nil {
		return nil, "", fmt.Errorf("marshal request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint(), bytes.NewReader(body))
	if err != nil {
		return nil, "", fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("User-Agent", "ulmi")

	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, "", fmt.Errorf("exa request: %w", err)
	}
	defer resp.Body.Close() //nolint:errcheck // response body; close error is not actionable

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return nil, "", fmt.Errorf("exa status %d: %s", resp.StatusCode, strings.TrimSpace(string(b)))
	}

	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, "", fmt.Errorf("read exa body: %w", err)
	}
	return raw, resp.Header.Get("Content-Type"), nil
}

func parseExaBody(ct string, raw []byte) (string, error) {
	payload := raw
	if strings.Contains(ct, "text/event-stream") || bytes.Contains(raw, []byte("data:")) {
		var err error
		payload, err = extractSSEJSON(raw)
		if err != nil {
			return "", err
		}
	}

	var rpc rpcResponse
	if err := json.Unmarshal(payload, &rpc); err != nil {
		return "", fmt.Errorf("decode exa response: %w", err)
	}
	if rpc.Error != nil {
		return "", fmt.Errorf("exa rpc error %d: %s", rpc.Error.Code, rpc.Error.Message)
	}
	if len(rpc.Result) == 0 {
		return "", fmt.Errorf("exa: empty result")
	}

	var tr toolResult
	if err := json.Unmarshal(rpc.Result, &tr); err != nil {
		// Some servers return result as a plain string.
		var s string
		if err2 := json.Unmarshal(rpc.Result, &s); err2 == nil {
			return s, nil
		}
		return "", fmt.Errorf("decode tool result: %w", err)
	}
	if tr.IsError {
		msg := "exa tool error"
		if len(tr.Content) > 0 && tr.Content[0].Text != "" {
			msg = tr.Content[0].Text
		}
		return "", errors.New(msg)
	}
	var parts []string
	for _, c := range tr.Content {
		if c.Text != "" {
			parts = append(parts, c.Text)
		}
	}
	if len(parts) == 0 {
		return "", fmt.Errorf("exa: no content in result")
	}
	return strings.Join(parts, "\n\n"), nil
}

// Search performs web_search_exa and returns markdown text for the model.
func (c *Client) Search(ctx context.Context, args SearchArgs) (string, error) {
	raw, ct, err := c.postExa(ctx, args)
	if err != nil {
		return "", err
	}
	return parseExaBody(ct, raw)
}

func extractSSEJSON(raw []byte) ([]byte, error) {
	sc := bufio.NewScanner(bytes.NewReader(raw))
	// Allow large SSE frames.
	buf := make([]byte, 0, 64*1024)
	sc.Buffer(buf, 2<<20)
	var last []byte
	for sc.Scan() {
		line := sc.Text()
		if strings.HasPrefix(line, "data:") {
			data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
			if data == "" || data == "[DONE]" {
				continue
			}
			last = []byte(data)
		}
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("parse sse: %w", err)
	}
	if last == nil {
		return nil, fmt.Errorf("sse: no data frames")
	}
	return last, nil
}
