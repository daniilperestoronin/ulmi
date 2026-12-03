package tool

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"slices"
	"sort"
	"sync"
	"time"

	"golang.org/x/sync/errgroup"

	"github.com/daniilperestoronin/ulmi/internal/llm"
	"github.com/daniilperestoronin/ulmi/internal/logger"
)

// PermissionChecker is a synchronous hook called before each tool execution.
// It returns true if the call is permitted to proceed, false to deny.
//
// The TUI parent loop pre-screens Ask-level calls. Sub-agents use this hook
// with an AskBridge so prompts can be routed to the parent TUI.
type PermissionChecker func(ctx context.Context, toolName string, params json.RawMessage) bool

// Registry manages a set of available tools.
type Registry struct {
	mu        sync.RWMutex
	tools     map[string]Tool
	order     []string // preserves registration order
	permCheck PermissionChecker
}

// NewRegistry creates an empty Registry.
func NewRegistry() *Registry {
	return &Registry{tools: make(map[string]Tool)}
}

// SetPermissionChecker attaches a synchronous permission checker.
// The checker is called before every Execute; returning false causes the
// call to be denied with an error result.
func (r *Registry) SetPermissionChecker(fn PermissionChecker) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.permCheck = fn
}

// Register adds a tool to the registry.
// If a tool with the same name already exists it is replaced.
func (r *Registry) Register(t Tool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.tools[t.Name()]; !exists {
		r.order = append(r.order, t.Name())
	}
	r.tools[t.Name()] = t
}

// Unregister removes a tool by name. No-op if the tool doesn't exist.
func (r *Registry) Unregister(name string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.tools[name]; !exists {
		return
	}
	delete(r.tools, name)
	for i, n := range r.order {
		if n == name {
			r.order = append(r.order[:i], r.order[i+1:]...)
			break
		}
	}
}

// Get returns the tool with the given name, or false if not found.
func (r *Registry) Get(name string) (Tool, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	t, ok := r.tools[name]
	return t, ok
}

// Clone returns a shallow copy of the registry (same tool instances, independent
// permission checker and order slice).
func (r *Registry) Clone() *Registry {
	if r == nil {
		return NewRegistry()
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := &Registry{
		tools: make(map[string]Tool, len(r.tools)),
		order: slices.Clone(r.order),
	}
	for k, v := range r.tools {
		out.tools[k] = v
	}
	return out
}

// Tools returns all registered tools in registration order.
func (r *Registry) Tools() []Tool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]Tool, 0, len(r.order))
	for _, name := range r.order {
		out = append(out, r.tools[name])
	}
	return out
}

// Definitions returns the list of llm.ToolDefinition values to be sent to the LLM.
// Names are sorted so the JSON payload is byte-identical across registrations
// that contain the same tools, which keeps prompt-cache prefixes stable.
func (r *Registry) Definitions() []llm.ToolDefinition {
	r.mu.RLock()
	defer r.mu.RUnlock()
	names := slices.Clone(r.order)
	sort.Strings(names)
	defs := make([]llm.ToolDefinition, 0, len(names))
	for _, name := range names {
		t := r.tools[name]
		defs = append(defs, llm.ToolDefinition{
			Name:        t.Name(),
			Description: t.Description(),
			Parameters:  t.Schema(),
		})
	}
	return defs
}

// Execute runs the tool identified by name with the given JSON-encoded parameters.
// Returns a Result regardless of success or failure.
//
// If a PermissionChecker is set and returns false, the call is denied before
// the tool runs and an error Result is returned.
func (r *Registry) Execute(ctx context.Context, callID, name string, params json.RawMessage) Result {
	start := time.Now()
	if callID != "" {
		ctx = logger.WithAttrs(ctx, slog.String(logger.AttrCallID, callID))
	}
	res := r.execute(ctx, callID, name, params)
	args := []any{
		"name", name,
		"duration_ms", time.Since(start).Milliseconds(),
		"is_error", res.IsError,
		"denied", res.Denied,
	}
	if callID != "" {
		args = append(args, logger.AttrCallID, callID)
	}
	slog.InfoContext(ctx, logger.EventToolDone, args...)
	return res
}

func (r *Registry) execute(ctx context.Context, callID, name string, params json.RawMessage) Result {
	// Permission check (synchronous; used by non-interactive callers).
	r.mu.RLock()
	checker := r.permCheck
	r.mu.RUnlock()

	if checker != nil && !checker(ctx, name, params) {
		return Result{
			CallID:   callID,
			ToolName: name,
			Output:   fmt.Sprintf("permission denied for tool %q", name),
			IsError:  true,
			Denied:   true,
		}
	}

	if dup, ok := CheckDuplicate(ctx, callID, name, params); ok {
		return dup
	}

	t, ok := r.Get(name)
	if !ok {
		return Result{
			CallID:   callID,
			ToolName: name,
			Output:   fmt.Sprintf("tool %q not found", name),
			IsError:  true,
		}
	}

	ctx = WithCallID(ctx, callID)
	out, err := t.Run(ctx, params)
	if err != nil {
		return Result{
			CallID:   callID,
			ToolName: name,
			Output:   fmt.Sprintf("error: %v", err),
			IsError:  true,
		}
	}
	RememberSuccess(ctx, name, params, false)
	return Result{CallID: callID, ToolName: name, Output: out}
}

// executeAllParallelism caps the number of concurrently-running tool calls.
const executeAllParallelism = 10

type executeAllConfig struct {
	parallel int
	onInvoke func(context.Context, llm.ToolCall)
}

// ExecuteAllOption configures a single ExecuteAll batch.
type ExecuteAllOption func(*executeAllConfig)

// WithParallelism caps concurrent tool executions for this batch.
// Values ≤ 0 are ignored.
func WithParallelism(n int) ExecuteAllOption {
	return func(c *executeAllConfig) {
		if n > 0 {
			c.parallel = n
		}
	}
}

// WithInvokeHook is called after a concurrency slot is acquired and before
// Execute. Used by the agent engine to report tool-start events without
// reimplementing the semaphore.
func WithInvokeHook(fn func(ctx context.Context, call llm.ToolCall)) ExecuteAllOption {
	return func(c *executeAllConfig) {
		c.onInvoke = fn
	}
}

func applyExecuteAllOptions(opts []ExecuteAllOption) executeAllConfig {
	cfg := executeAllConfig{parallel: executeAllParallelism}
	for _, opt := range opts {
		opt(&cfg)
	}
	return cfg
}

// ExecuteAll runs all tool calls concurrently (up to executeAllParallelism at a
// time, or WithParallelism) and returns results in call order.
//
// Context cancellation stops new goroutines from starting; in-flight executions
// receive a derived context and can observe cancellation themselves.
// Slots that never started are filled with CallID, ToolName, IsError, and the
// cancel cause so callers never see a zero Result.
// Tool-level errors are captured in Result.IsError — they do not abort the batch.
func (r *Registry) ExecuteAll(ctx context.Context, calls []llm.ToolCall, opts ...ExecuteAllOption) []Result {
	cfg := applyExecuteAllOptions(opts)
	results := make([]Result, len(calls))
	started := make([]bool, len(calls))

	// One tracker/cache for the whole batch so parallel calls share state.
	ctx = EnsureReadTracker(ctx)
	ctx = EnsureCallCache(ctx)

	tokens := make(chan struct{}, cfg.parallel)
	g, gCtx := errgroup.WithContext(ctx)

outer:
	for i, call := range calls {
		// Prefer cancel over a free token so an already-done ctx never starts work.
		if gCtx.Err() != nil {
			break
		}
		select {
		case tokens <- struct{}{}:
		case <-gCtx.Done():
			break outer
		}
		started[i] = true
		g.Go(func() error {
			defer func() { <-tokens }()
			if cfg.onInvoke != nil {
				cfg.onInvoke(gCtx, call)
			}
			results[i] = r.Execute(gCtx, call.ID, call.Name, json.RawMessage(call.Arguments))
			return nil
		})
	}

	_ = g.Wait()
	fillCanceledResults(results, calls, started, gCtx.Err())
	return results
}

func fillCanceledResults(results []Result, calls []llm.ToolCall, started []bool, err error) {
	out := "canceled"
	if err != nil {
		out = err.Error()
	}
	for i, call := range calls {
		if started[i] {
			continue
		}
		results[i] = Result{
			CallID:   call.ID,
			ToolName: call.Name,
			Output:   out,
			IsError:  true,
		}
	}
}
