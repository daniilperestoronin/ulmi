package mcp

import (
	"fmt"
	"net/http"
	"strings"
)

// HTTPStatusError is returned when an MCP HTTP transport gets a non-success
// status. Callers use errors.As to inspect Code (for example 429).
type HTTPStatusError struct {
	Op   string
	Code int
	Body string
}

// Error implements the error interface.
func (e *HTTPStatusError) Error() string {
	if e == nil {
		return "http status error"
	}
	msg := fmt.Sprintf("%s: status %d", e.Op, e.Code)
	if e.Body != "" {
		return msg + ": " + e.Body
	}
	return msg
}

// Retryable reports whether the status is a transient transport failure.
func (e *HTTPStatusError) Retryable() bool {
	if e == nil {
		return false
	}
	switch e.Code {
	case http.StatusTooManyRequests, http.StatusRequestTimeout:
		return true
	default:
		return e.Code >= 500
	}
}

func httpStatusError(op string, code int, body []byte) error {
	return &HTTPStatusError{Op: op, Code: code, Body: strings.TrimSpace(string(body))}
}
