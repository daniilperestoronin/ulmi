package llm

import (
	"context"
	"sync/atomic"
)

type retryAttemptsKey struct{}

type retryAttemptCounter struct{ n atomic.Int32 }

// attachRetryAttempts puts a retry counter on ctx so WithLogging can read
// how many times withRetry invoked the inner provider. Idempotent.
func attachRetryAttempts(ctx context.Context) context.Context {
	if _, ok := ctx.Value(retryAttemptsKey{}).(*retryAttemptCounter); ok {
		return ctx
	}
	return context.WithValue(ctx, retryAttemptsKey{}, &retryAttemptCounter{})
}

func retryAttempts(ctx context.Context) int {
	v, _ := ctx.Value(retryAttemptsKey{}).(*retryAttemptCounter)
	if v == nil {
		return 1
	}
	n := int(v.n.Load())
	if n < 1 {
		return 1
	}
	return n
}

// RetryProvider wraps any Provider and transparently retries transient errors.
//
// Both Send and Stream (the initial connection) are retried up to
// defaultRetryConfig.maxAttempts times using exponential back-off with full
// jitter. Errors caused by context cancellation or deadline are never retried.
//
// Mid-stream errors (from StreamIterator.Next) are not retried at this layer;
// the TUI surfaces them to the user as a retryable action instead.
type RetryProvider struct {
	inner Provider
	cfg   retryConfig
}

// NewRetryProvider returns a Provider that wraps p with automatic retry logic.
func NewRetryProvider(p Provider) Provider {
	return &RetryProvider{inner: p, cfg: defaultRetryConfig}
}

// ID returns the inner provider's identifier.
func (r *RetryProvider) ID() string { return r.inner.ID() }

// SupportsTools reports whether the inner provider can invoke tools.
func (r *RetryProvider) SupportsTools() bool { return r.inner.SupportsTools() }

// Send delegates to the inner provider, retrying on transient errors.
func (r *RetryProvider) Send(ctx context.Context, req *Request) (*Response, error) {
	var resp *Response
	err := withRetry(ctx, r.cfg, r.inner.ID(), func() error {
		var e error
		resp, e = r.inner.Send(ctx, req)
		return e
	})
	return resp, err
}

// Stream opens a streaming connection, retrying on transient connection errors.
// Once the iterator is returned, mid-stream errors are the caller's concern.
func (r *RetryProvider) Stream(ctx context.Context, req *Request) (StreamIterator, error) {
	var iter StreamIterator
	err := withRetry(ctx, r.cfg, r.inner.ID(), func() error {
		var e error
		iter, e = r.inner.Stream(ctx, req)
		return e
	})
	return iter, err
}
