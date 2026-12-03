package llm

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// CloseBody closes c, discarding the error. HTTP response bodies and similar
// read-only streams have no actionable close failure.
func CloseBody(c io.Closer) {
	if c == nil {
		return
	}
	_ = c.Close() // read-only body; close error is not actionable
}

// DoOK executes req. On HTTP 200 the caller owns resp.Body.
// A nil client is an error; DoOK does not use http.DefaultClient (no timeout).
// Any other status drains and closes the body and returns an error that
// includes the provider name, status code, and trimmed response text.
func DoOK(client *http.Client, req *http.Request, provider string) (*http.Response, error) {
	if client == nil {
		return nil, fmt.Errorf("%s: nil http client", provider)
	}
	resp, err := client.Do(req) //nolint:gosec // G704: URL is the configured provider endpoint, not request input
	if err != nil {
		return nil, fmt.Errorf("%s: %w", provider, err)
	}
	if resp.StatusCode == http.StatusOK {
		return resp, nil
	}
	defer CloseBody(resp.Body)
	b, _ := io.ReadAll(resp.Body)
	return nil, &HTTPStatusError{
		Provider: provider,
		Code:     resp.StatusCode,
		Body:     strings.TrimSpace(string(b)),
	}
}

// PostJSON POSTs body as application/json to url, applies extra headers
// (empty values are skipped), and requires HTTP 200.
func PostJSON(ctx context.Context, client *http.Client, url string, body []byte, headers map[string]string, provider string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("%s: build request: %w", provider, err)
	}
	req.Header.Set("Content-Type", "application/json")
	for k, v := range headers {
		if v != "" {
			req.Header.Set(k, v)
		}
	}
	return DoOK(client, req, provider)
}

// SSEDone is the OpenAI-style terminator payload on a `data:` line.
const (
	SSEDone        = "[DONE]"
	sseDataPrefix  = "data: "
	sseEventPrefix = "event: "
)

// SSEDataPayload returns the payload of an SSE data field.
// Comments, event names, and blank lines return ok=false.
func SSEDataPayload(line string) (payload string, ok bool) {
	if !strings.HasPrefix(line, sseDataPrefix) {
		return "", false
	}
	return strings.TrimPrefix(line, sseDataPrefix), true
}

// SSEEventName returns the event type of an SSE event field.
func SSEEventName(line string) (name string, ok bool) {
	if !strings.HasPrefix(line, sseEventPrefix) {
		return "", false
	}
	return strings.TrimPrefix(line, sseEventPrefix), true
}
