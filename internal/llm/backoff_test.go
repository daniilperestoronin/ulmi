package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"testing"
	"time"
)

var errTransient = errors.New("transient network error")

func TestWithRetry_SuccessOnFirstAttempt(t *testing.T) {
	t.Parallel()
	calls := 0
	err := withRetry(t.Context(), defaultRetryConfig, "test", func() error {
		calls++
		return nil
	})
	if err != nil {
		t.Fatalf("expected nil, got %v", err)
	}
	if calls != 1 {
		t.Fatalf("expected 1 call, got %d", calls)
	}
}

func TestWithRetry_SuccessOnSecondAttempt(t *testing.T) {
	cfg := retryConfig{maxAttempts: 3, initialInterval: time.Millisecond, multiplier: 2, maxInterval: time.Second}
	calls := 0
	err := withRetry(t.Context(), cfg, "test", func() error {
		calls++
		if calls < 2 {
			return errTransient
		}
		return nil
	})
	if err != nil {
		t.Fatalf("expected nil after retry, got %v", err)
	}
	if calls != 2 {
		t.Fatalf("expected 2 calls, got %d", calls)
	}
}

func TestWithRetry_ExhaustsAllAttempts(t *testing.T) {
	cfg := retryConfig{maxAttempts: 3, initialInterval: time.Millisecond, multiplier: 2, maxInterval: time.Second}
	calls := 0
	err := withRetry(t.Context(), cfg, "test", func() error {
		calls++
		return errTransient
	})
	if !errors.Is(err, errTransient) {
		t.Fatalf("expected errTransient, got %v", err)
	}
	if calls != 3 {
		t.Fatalf("expected 3 calls, got %d", calls)
	}
}

func TestWithRetry_DoesNotRetryOnContextCanceled(t *testing.T) {
	t.Parallel()
	cfg := retryConfig{maxAttempts: 3, initialInterval: time.Millisecond, multiplier: 2, maxInterval: time.Second}
	calls := 0
	err := withRetry(t.Context(), cfg, "test", func() error {
		calls++
		return context.Canceled
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
	if calls != 1 {
		t.Fatalf("expected 1 call (no retry on cancel), got %d", calls)
	}
}

func TestWithRetry_DoesNotRetryOnContextDeadlineExceeded(t *testing.T) {
	t.Parallel()
	cfg := retryConfig{maxAttempts: 3, initialInterval: time.Millisecond, multiplier: 2, maxInterval: time.Second}
	calls := 0
	err := withRetry(t.Context(), cfg, "test", func() error {
		calls++
		return context.DeadlineExceeded
	})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected context.DeadlineExceeded, got %v", err)
	}
	if calls != 1 {
		t.Fatalf("expected 1 call (no retry on deadline), got %d", calls)
	}
}

func TestWithRetry_StopsWhenContextCanceledDuringSleep(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	// Cancel before first sleep fires.
	cancel()

	cfg := retryConfig{maxAttempts: 5, initialInterval: time.Second, multiplier: 2, maxInterval: 10 * time.Second}
	calls := 0
	err := withRetry(ctx, cfg, "test", func() error {
		calls++
		return errTransient
	})
	// Should return ctx.Err() (Canceled) after the first attempt when the
	// context is already done.
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
	if calls != 1 {
		t.Fatalf("expected 1 call before context cancel, got %d", calls)
	}
}

func TestWithRetry_DoesNotRetryHTTPClientError(t *testing.T) {
	t.Parallel()
	cfg := retryConfig{maxAttempts: 3, initialInterval: time.Millisecond, multiplier: 2, maxInterval: time.Second}
	calls := 0
	err401 := &HTTPStatusError{Provider: "openai", Code: http.StatusUnauthorized, Body: "no key"}
	err := withRetry(t.Context(), cfg, "test", func() error {
		calls++
		return err401
	})
	var got *HTTPStatusError
	if !errors.As(err, &got) || got.Code != http.StatusUnauthorized {
		t.Fatalf("got %v", err)
	}
	if calls != 1 {
		t.Fatalf("expected 1 call (no retry on 401), got %d", calls)
	}
}

func TestWithRetry_LogsLLMRetry(t *testing.T) {
	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelWarn})))
	t.Cleanup(func() { slog.SetDefault(prev) })

	cfg := retryConfig{maxAttempts: 3, initialInterval: 0, multiplier: 2, maxInterval: time.Second}
	calls := 0
	err := withRetry(t.Context(), cfg, "stub", func() error {
		calls++
		if calls < 2 {
			return errTransient
		}
		return nil
	})
	if err != nil {
		t.Fatalf("expected success after retry, got %v", err)
	}

	recs := parseSlogJSON(t, buf.Bytes())
	var retries []map[string]any
	for _, rec := range recs {
		if rec["msg"] == eventLLMRetry {
			retries = append(retries, rec)
		}
	}
	if len(retries) != 1 {
		t.Fatalf("want 1 %s record, got %d in %s", eventLLMRetry, len(retries), buf.String())
	}
	rec := retries[0]
	if rec["provider"] != "stub" {
		t.Errorf("provider = %v, want stub", rec["provider"])
	}
	if rec["attempt"] != float64(1) {
		t.Errorf("attempt = %v, want 1", rec["attempt"])
	}
	if rec["max_attempts"] != float64(3) {
		t.Errorf("max_attempts = %v, want 3", rec["max_attempts"])
	}
	if _, ok := rec["backoff_ms"].(float64); !ok {
		t.Errorf("backoff_ms = %v", rec["backoff_ms"])
	}
	if rec["err"] == nil {
		t.Errorf("err missing: %v", rec)
	}
}

func TestWithRetry_NoLLMRetryOnFirstSuccess(t *testing.T) {
	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelWarn})))
	t.Cleanup(func() { slog.SetDefault(prev) })

	err := withRetry(t.Context(), defaultRetryConfig, "stub", func() error {
		return nil
	})
	if err != nil {
		t.Fatalf("expected nil, got %v", err)
	}
	for _, rec := range parseSlogJSON(t, buf.Bytes()) {
		if rec["msg"] == eventLLMRetry {
			t.Fatalf("unexpected %s on first-attempt success: %v", eventLLMRetry, rec)
		}
	}
}

func TestWithRetry_NoLLMRetryOnLastAttempt(t *testing.T) {
	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelWarn})))
	t.Cleanup(func() { slog.SetDefault(prev) })

	cfg := retryConfig{maxAttempts: 3, initialInterval: 0, multiplier: 2, maxInterval: time.Second}
	err := withRetry(t.Context(), cfg, "stub", func() error {
		return errTransient
	})
	if !errors.Is(err, errTransient) {
		t.Fatalf("expected errTransient, got %v", err)
	}
	var retries []map[string]any
	for _, rec := range parseSlogJSON(t, buf.Bytes()) {
		if rec["msg"] == eventLLMRetry {
			retries = append(retries, rec)
		}
	}
	// Three attempts: warn before sleeps after 1 and 2, never after the last.
	if len(retries) != 2 {
		t.Fatalf("want 2 %s records (not the last attempt), got %d in %s", eventLLMRetry, len(retries), buf.String())
	}
	if retries[0]["attempt"] != float64(1) || retries[1]["attempt"] != float64(2) {
		t.Errorf("attempts = %v, %v", retries[0]["attempt"], retries[1]["attempt"])
	}
}

func parseSlogJSON(t *testing.T, raw []byte) []map[string]any {
	t.Helper()
	var recs []map[string]any
	for _, line := range bytes.Split(raw, []byte("\n")) {
		if len(line) == 0 {
			continue
		}
		var rec map[string]any
		if err := json.Unmarshal(line, &rec); err != nil {
			t.Fatalf("unmarshal log: %v\n%s", err, line)
		}
		recs = append(recs, rec)
	}
	return recs
}

func TestRetryAttempts_WithoutCounterDefaultsToOne(t *testing.T) {
	t.Parallel()
	if got := retryAttempts(t.Context()); got != 1 {
		t.Fatalf("attempts = %d, want 1", got)
	}
}

func TestWithRetry_AttemptCounterIsOneWithoutRetry(t *testing.T) {
	t.Parallel()
	ctx := attachRetryAttempts(t.Context())
	if err := withRetry(ctx, defaultRetryConfig, "stub", func() error {
		return nil
	}); err != nil {
		t.Fatalf("expected nil, got %v", err)
	}
	if got := retryAttempts(ctx); got != 1 {
		t.Fatalf("attempts = %d, want 1", got)
	}
}

func TestWithRetry_AttemptCounterTracksRetries(t *testing.T) {
	ctx := attachRetryAttempts(t.Context())
	cfg := retryConfig{maxAttempts: 3, initialInterval: 0, multiplier: 2, maxInterval: time.Second}
	calls := 0
	if err := withRetry(ctx, cfg, "stub", func() error {
		calls++
		if calls < 3 {
			return errTransient
		}
		return nil
	}); err != nil {
		t.Fatalf("expected success, got %v", err)
	}
	if got := retryAttempts(ctx); got != 3 {
		t.Fatalf("attempts = %d, want 3", got)
	}
}

func TestIsRetryableErr(t *testing.T) {
	t.Parallel()
	tests := []struct {
		err      error
		wantBool bool
	}{
		{errors.New("network error"), true},
		{context.Canceled, false},
		{context.DeadlineExceeded, false},
		{&HTTPStatusError{Provider: "openai", Code: 500, Body: "internal"}, true},
		{&HTTPStatusError{Provider: "openai", Code: 429, Body: "rate limit"}, true},
		{&HTTPStatusError{Provider: "openai", Code: 401, Body: "no key"}, false},
		{&HTTPStatusError{Provider: "anthropic", Code: 400, Body: "bad request"}, false},
	}
	for _, tc := range tests {
		got := isRetryableErr(tc.err)
		if got != tc.wantBool {
			t.Errorf("isRetryableErr(%v) = %v, want %v", tc.err, got, tc.wantBool)
		}
	}
}
