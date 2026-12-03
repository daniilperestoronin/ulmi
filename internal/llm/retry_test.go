package llm

import (
	"context"
	"errors"
	"testing"
)

// fakeProvider is a test double for Provider.
// sendErr / streamErr are returned on every call unless succeedAfter > 0,
// in which case the first succeedAfter calls fail and subsequent ones succeed.
type fakeProvider struct {
	id           string
	sendErr      error
	streamErr    error
	sendCalls    int
	streamCalls  int
	succeedAfter int
}

func (f *fakeProvider) ID() string          { return f.id }
func (f *fakeProvider) SupportsTools() bool { return false }

func (f *fakeProvider) Send(_ context.Context, _ *Request) (*Response, error) {
	f.sendCalls++
	if f.sendErr != nil && (f.succeedAfter == 0 || f.sendCalls <= f.succeedAfter) {
		return nil, f.sendErr
	}
	return &Response{Content: "ok"}, nil
}

func (f *fakeProvider) Stream(_ context.Context, _ *Request) (StreamIterator, error) {
	f.streamCalls++
	if f.streamErr != nil && (f.succeedAfter == 0 || f.streamCalls <= f.succeedAfter) {
		return nil, f.streamErr
	}
	return &nopIterator{}, nil
}

// nopIterator immediately signals EventDone.
type nopIterator struct{}

func (n *nopIterator) Next(context.Context) (StreamEvent, error) {
	return StreamEvent{Type: EventDone}, nil
}
func (n *nopIterator) Close() error { return nil }

// fastCfg disables sleep so retry tests run without waiting.
var fastCfg = retryConfig{maxAttempts: 3, initialInterval: 0, multiplier: 1, maxInterval: 0}

func TestRetryProvider_DelegatesID(t *testing.T) {
	rp := NewRetryProvider(&fakeProvider{id: "myprovider"})
	if rp.ID() != "myprovider" {
		t.Fatalf("expected 'myprovider', got %q", rp.ID())
	}
}

func TestRetryProvider_SendSucceedsFirstTry(t *testing.T) {
	fake := &fakeProvider{id: "test"}
	rp := NewRetryProvider(fake)

	resp, err := rp.Send(context.Background(), &Request{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Content != "ok" {
		t.Fatalf("unexpected response content: %q", resp.Content)
	}
	if fake.sendCalls != 1 {
		t.Fatalf("expected 1 send call, got %d", fake.sendCalls)
	}
}

func TestRetryProvider_SendDoesNotRetryContextCanceled(t *testing.T) {
	fake := &fakeProvider{id: "test", sendErr: context.Canceled}
	rp := NewRetryProvider(fake)

	_, err := rp.Send(context.Background(), &Request{})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
	if fake.sendCalls != 1 {
		t.Fatalf("expected exactly 1 call (no retry on cancel), got %d", fake.sendCalls)
	}
}

func TestRetryProvider_StreamSucceedsFirstTry(t *testing.T) {
	fake := &fakeProvider{id: "test"}
	rp := NewRetryProvider(fake)

	iter, err := rp.Stream(context.Background(), &Request{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if iter == nil {
		t.Fatal("expected non-nil iterator")
	}
	if fake.streamCalls != 1 {
		t.Fatalf("expected 1 stream call, got %d", fake.streamCalls)
	}
}

// TestRetryProvider_SendRetriesTransientError uses withRetry directly with
// fastCfg so the test does not sleep.
func TestRetryProvider_SendRetriesTransientError(t *testing.T) {
	// Fail first 2 calls, succeed on 3rd.
	fake := &fakeProvider{id: "test", sendErr: errTransient, succeedAfter: 2}

	calls := 0
	err := withRetry(context.Background(), fastCfg, "test", func() error {
		calls++
		_, e := fake.Send(context.Background(), &Request{})
		return e
	})
	if err != nil {
		t.Fatalf("expected success on 3rd attempt, got %v", err)
	}
	if calls != 3 {
		t.Fatalf("expected 3 attempts, got %d", calls)
	}
}

// TestRetryProvider_StreamExhaustsRetries verifies all attempts are used.
func TestRetryProvider_StreamExhaustsRetries(t *testing.T) {
	fake := &fakeProvider{id: "test", streamErr: errTransient}

	calls := 0
	err := withRetry(context.Background(), fastCfg, "test", func() error {
		calls++
		_, e := fake.Stream(context.Background(), &Request{})
		return e
	})
	if !errors.Is(err, errTransient) {
		t.Fatalf("expected errTransient after exhaustion, got %v", err)
	}
	if calls != fastCfg.maxAttempts {
		t.Fatalf("expected %d attempts, got %d", fastCfg.maxAttempts, calls)
	}
}
