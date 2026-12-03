package llm

import (
	"context"
	"errors"
	"log/slog"
	"math/rand/v2"
	"time"
)

// retryConfig holds parameters for exponential back-off with jitter.
type retryConfig struct {
	maxAttempts     int
	initialInterval time.Duration
	multiplier      float64
	maxInterval     time.Duration
}

// eventLLMRetry is logger.EventLLMRetry. llm cannot import logger (cycle
// through config); the pin test requires a constant, not a slog string literal.
const eventLLMRetry = "llm_retry"

// defaultRetryConfig is used by RetryProvider.
var defaultRetryConfig = retryConfig{
	maxAttempts:     3,
	initialInterval: 500 * time.Millisecond,
	multiplier:      2.0,
	maxInterval:     10 * time.Second,
}

// withRetry calls op up to cfg.maxAttempts times, sleeping between attempts
// with exponential back-off and full jitter. It stops early if:
//   - op returns nil (success)
//   - ctx is cancelled or deadline exceeded
//   - isRetryableErr(err) is false (permanent error — e.g. HTTP 4xx auth failure)
//
// Each retryable error before the last attempt is logged as llm_retry at WARN
// with provider, attempt, max_attempts, backoff_ms, and err.
func withRetry(ctx context.Context, cfg retryConfig, provider string, op func() error) error {
	var lastErr error
	interval := cfg.initialInterval

	for attempt := 0; attempt < cfg.maxAttempts; attempt++ {
		if c, _ := ctx.Value(retryAttemptsKey{}).(*retryAttemptCounter); c != nil {
			c.n.Store(int32(attempt + 1)) //nolint:gosec // G115: attempt is bounded by maxAttempts
		}
		lastErr = op()
		if lastErr == nil {
			return nil
		}

		if !isRetryableErr(lastErr) {
			return lastErr
		}

		// Last attempt — no need to sleep.
		if attempt == cfg.maxAttempts-1 {
			break
		}

		slog.WarnContext(ctx, eventLLMRetry,
			"provider", provider,
			"attempt", attempt+1,
			"max_attempts", cfg.maxAttempts,
			"backoff_ms", interval.Milliseconds(),
			"err", redactError(lastErr),
		)

		// Full-jitter sleep: uniform sample from [0, interval].
		// Skip the sleep entirely when interval is zero (used in tests).
		if interval > 0 {
			jittered := time.Duration(rand.Int64N(int64(interval))) //nolint:gosec // G404: retry jitter, not security-sensitive
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(jittered):
			}
		}

		next := time.Duration(float64(interval) * cfg.multiplier)
		if next > cfg.maxInterval {
			next = cfg.maxInterval
		}
		interval = next
	}
	return lastErr
}

// isRetryableErr reports whether err should trigger a retry.
// Context errors are never retried; all other errors are considered
// transient (network failures, HTTP 5xx, rate limits, etc.).
func isRetryableErr(err error) bool {
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return false
	}
	var httpErr *HTTPStatusError
	if errors.As(err, &httpErr) {
		return httpErr.Retryable()
	}
	return true
}
