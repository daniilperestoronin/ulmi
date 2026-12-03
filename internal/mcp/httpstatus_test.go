package mcp_test

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/mcp"
)

func TestNewStdioClient_RejectsEmptyCommand(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	for _, cmd := range [][]string{nil, {}, {"  "}} {
		_, err := mcp.NewStdioClient(ctx, cmd, nil)
		if err == nil || !strings.Contains(err.Error(), "command must not be empty") {
			t.Errorf("command %q: got %v", cmd, err)
		}
	}
}

func TestHTTPStatusError_AsAndRetryable(t *testing.T) {
	t.Parallel()
	err := &mcp.HTTPStatusError{Op: "POST https://example/mcp", Code: http.StatusTooManyRequests, Body: "slow"}
	var got *mcp.HTTPStatusError
	if !errors.As(err, &got) {
		t.Fatal("errors.As failed")
	}
	if got.Code != http.StatusTooManyRequests {
		t.Errorf("Code = %d", got.Code)
	}
	if !got.Retryable() {
		t.Error("429 should be retryable")
	}
	perm := &mcp.HTTPStatusError{Code: http.StatusUnauthorized}
	if perm.Retryable() {
		t.Error("401 should not be retryable")
	}
}
