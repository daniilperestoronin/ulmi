package mcp_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/daniilperestoronin/ulmi/internal/mcp"
)

// blockUntilCancel is a RoundTripper that waits until the request context
// is done. Tests inject it via WithHTTPClient so cancelled ctx unblocks Do
// without a hanging httptest handler (Server.Close waits for those).
type blockUntilCancel struct{}

func (blockUntilCancel) RoundTrip(req *http.Request) (*http.Response, error) {
	<-req.Context().Done()
	return nil, req.Context().Err()
}

func cancelledDoClient() *http.Client {
	return &http.Client{Transport: blockUntilCancel{}}
}

func TestHTTPClient_CancelledContextUnblocksDo(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	time.AfterFunc(20*time.Millisecond, cancel)

	start := time.Now()
	_, err := mcp.NewHTTPClient(ctx, "http://127.0.0.1:1/mcp", nil, mcp.WithHTTPClient(cancelledDoClient()))
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("cancelled Do took %v, want prompt unblock", elapsed)
	}
	if err == nil {
		t.Fatal("NewHTTPClient: want error, got nil")
	}
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("NewHTTPClient: %v, want context.Canceled", err)
	}
}

func TestSSEClient_CancelledContextUnblocksDo(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	time.AfterFunc(20*time.Millisecond, cancel)

	start := time.Now()
	_, err := mcp.NewSSEClient(ctx, "http://127.0.0.1:1/sse", nil, mcp.WithHTTPClient(cancelledDoClient()))
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("cancelled Do took %v, want prompt unblock", elapsed)
	}
	if err == nil {
		t.Fatal("NewSSEClient: want error, got nil")
	}
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("NewSSEClient: %v, want context.Canceled", err)
	}
}

func TestStreamableClient_CancelledContextUnblocksDo(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	time.AfterFunc(20*time.Millisecond, cancel)

	start := time.Now()
	_, err := mcp.NewStreamableClient(ctx, "http://127.0.0.1:1/mcp", nil, mcp.WithHTTPClient(cancelledDoClient()))
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("cancelled Do took %v, want prompt unblock", elapsed)
	}
	if err == nil {
		t.Fatal("NewStreamableClient: want error, got nil")
	}
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("NewStreamableClient: %v, want context.Canceled", err)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func TestWithHTTPClient_InjectsClient(t *testing.T) {
	t.Parallel()
	injectedErr := errors.New("injected client")
	newInjected := func(used *atomic.Bool) *http.Client {
		return &http.Client{
			Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
				used.Store(true)
				return nil, injectedErr
			}),
		}
	}

	cases := []struct {
		name string
		call func(context.Context, *http.Client) error
	}{
		{
			name: "http",
			call: func(ctx context.Context, c *http.Client) error {
				_, err := mcp.NewHTTPClient(ctx, "http://127.0.0.1:1/mcp", nil, mcp.WithHTTPClient(c))
				return err
			},
		},
		{
			name: "sse",
			call: func(ctx context.Context, c *http.Client) error {
				_, err := mcp.NewSSEClient(ctx, "http://127.0.0.1:1/sse", nil, mcp.WithHTTPClient(c))
				return err
			},
		},
		{
			name: "streamable",
			call: func(ctx context.Context, c *http.Client) error {
				_, err := mcp.NewStreamableClient(ctx, "http://127.0.0.1:1/mcp", nil, mcp.WithHTTPClient(c))
				return err
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var used atomic.Bool
			err := tc.call(t.Context(), newInjected(&used))
			if !used.Load() {
				t.Fatal("injected HTTP client was not used")
			}
			if err == nil {
				t.Fatal("want error from injected client")
			}
			if !strings.Contains(err.Error(), injectedErr.Error()) {
				t.Fatalf("err = %v, want %v", err, injectedErr)
			}
		})
	}
}

func TestWithHTTPClient_NilLeavesLaterClient(t *testing.T) {
	t.Parallel()
	var used atomic.Bool
	_, err := mcp.NewHTTPClient(t.Context(), "http://127.0.0.1:1/mcp", nil,
		mcp.WithHTTPClient(nil),
		mcp.WithHTTPClient(&http.Client{
			Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
				used.Store(true)
				return &http.Response{
					StatusCode: http.StatusTeapot,
					Body:       io.NopCloser(strings.NewReader("")),
					Header:     make(http.Header),
				}, nil
			}),
		}),
	)
	if !used.Load() {
		t.Fatal("nil WithHTTPClient replaced a later non-nil client")
	}
	if err == nil {
		t.Fatal("want error from injected client")
	}
}
