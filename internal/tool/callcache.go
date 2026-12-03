package tool

import (
	"context"
	"encoding/json"
	"sync"
)

type callCacheKey struct{}

// DuplicateCallMessage is returned when the model repeats an identical tool
// call within the same user turn.
const DuplicateCallMessage = "Duplicate tool call skipped. You already ran this exact call earlier in this turn. Reuse that previous result; do not repeat identical calls."

// CallCache records successful tool fingerprints so identical re-calls in the
// same turn can be short-circuited.
type CallCache struct {
	mu   sync.Mutex
	seen map[string]struct{}
}

// NewCallCache creates an empty per-turn call cache.
func NewCallCache() *CallCache {
	return &CallCache{seen: make(map[string]struct{})}
}

// Fingerprint returns a stable key for name + JSON arguments.
func Fingerprint(name string, args json.RawMessage) string {
	normalized := normalizeArgs(args)
	return name + "\x00" + normalized
}

func normalizeArgs(args json.RawMessage) string {
	if len(args) == 0 {
		return ""
	}
	var v any
	if err := json.Unmarshal(args, &v); err != nil {
		return string(args)
	}
	b, err := json.Marshal(v)
	if err != nil {
		return string(args)
	}
	return string(b)
}

// Seen reports whether an identical successful call was already recorded.
func (c *CallCache) Seen(name string, args json.RawMessage) bool {
	if c == nil {
		return false
	}
	key := Fingerprint(name, args)
	c.mu.Lock()
	_, ok := c.seen[key]
	c.mu.Unlock()
	return ok
}

// Remember records a successful tool call fingerprint.
func (c *CallCache) Remember(name string, args json.RawMessage) {
	if c == nil || name == "" {
		return
	}
	key := Fingerprint(name, args)
	c.mu.Lock()
	c.seen[key] = struct{}{}
	c.mu.Unlock()
}

// WithCallCache stores cache in ctx for tool execution.
func WithCallCache(ctx context.Context, cache *CallCache) context.Context {
	if cache == nil {
		return ctx
	}
	return context.WithValue(ctx, callCacheKey{}, cache)
}

// CallCacheFromContext returns the per-turn call cache, or nil.
func CallCacheFromContext(ctx context.Context) *CallCache {
	c, _ := ctx.Value(callCacheKey{}).(*CallCache)
	return c
}

// EnsureCallCache returns ctx with a CallCache, creating one when missing.
func EnsureCallCache(ctx context.Context) context.Context {
	if CallCacheFromContext(ctx) != nil {
		return ctx
	}
	return WithCallCache(ctx, NewCallCache())
}

// DuplicateResult builds a non-error Result that tells the model to reuse the
// earlier identical call.
func DuplicateResult(callID, name string) Result {
	return Result{
		CallID:   callID,
		ToolName: name,
		Output:   DuplicateCallMessage,
	}
}

// CheckDuplicate returns a Result when cache marks this call as already done.
func CheckDuplicate(ctx context.Context, callID, name string, args json.RawMessage) (Result, bool) {
	c := CallCacheFromContext(ctx)
	if c == nil || !c.Seen(name, args) {
		return Result{}, false
	}
	return DuplicateResult(callID, name), true
}

// RememberSuccess records the call when execution succeeded.
func RememberSuccess(ctx context.Context, name string, args json.RawMessage, isError bool) {
	if isError {
		return
	}
	if c := CallCacheFromContext(ctx); c != nil {
		c.Remember(name, args)
	}
}
