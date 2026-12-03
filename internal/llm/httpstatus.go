package llm

import (
	"fmt"
	"net/http"
)

// HTTPStatusError is returned when a provider HTTP API responds with a
// non-success status. Callers use errors.As to inspect Code for backoff.
type HTTPStatusError struct {
	Provider string
	Code     int
	Body     string
}

// Error implements the error interface.
func (e *HTTPStatusError) Error() string {
	if e == nil {
		return "http status error"
	}
	msg := fmt.Sprintf("%s: HTTP %d", e.Provider, e.Code)
	if e.Body != "" {
		return msg + ": " + e.Body
	}
	return msg
}

// Retryable reports whether the status is a transient provider failure
// (rate limit, timeout, or 5xx). Auth and other 4xx errors are permanent.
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
