// Package task implements the "task" tool that spawns an isolated sub-agent to
// accomplish a focused sub-task.
package task

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/daniilperestoronin/ulmi/internal/tool"
)

//go:embed description.md
var descriptionTemplate string

// ── Depth tracking ─────────────────────────────────────────────────────────────

type depthKey struct{}

// MaxDepth is the maximum allowed sub-agent nesting level.
const MaxDepth = 3

// schema is the model-visible JSON schema for task parameters.
const schema = `{
	"type": "object",
	"additionalProperties": false,
	"properties": {
		"prompt": {
			"type": "string",
			"minLength": 1,
			"description": "Complete instructions for the sub-agent. Be explicit: the sub-agent has no access to the parent conversation."
		},
		"description": {
			"type": "string",
			"description": "Short human-readable label for this task (used in logs and status messages)."
		},
		"agent": {
			"type": "string",
			"description": "Named sub-agent profile to use (e.g. explore, implementer, verifier)."
		},
		"model": {
			"type": "string",
			"description": "Optional model override in provider/model format."
		},
		"background": {
			"type": "boolean",
			"description": "Deprecated alias: tasks are background by default. Use wait:true to block the parent on the result."
		},
		"wait": {
			"type": "boolean",
			"description": "When true, run in the foreground and block until the sub-agent finishes (parent needs the result)."
		},
		"worktree": {
			"type": "boolean",
			"description": "When true, run in an isolated git worktree."
		},
		"grade": {
			"type": "boolean",
			"description": "When true, run implementer + verifier grader loop."
		},
		"resume": {
			"type": "string",
			"description": "ID (or prefix) of a finished/failed/cancelled sub-agent job to continue with its full LLM history. Runs in the foreground (wait:true). prompt is the new instruction."
		},
		"batch": {
			"type": "object",
			"description": "Fan-out: expand template over CSV rows or items into nested children under this job. Placeholders: {column} or {{column}}. Concurrency is limited by agents.max_threads.",
			"additionalProperties": false,
			"properties": {
				"template": {
					"type": "string",
					"description": "Prompt template with {column} placeholders. Defaults to the parent prompt when omitted."
				},
				"csv": {
					"type": "string",
					"description": "CSV text with a header row; each data row becomes one child job."
				},
				"items": {
					"type": "array",
					"description": "Explicit rows as objects (column → string). Takes precedence over csv.",
					"items": {
						"type": "object",
						"additionalProperties": {"type": "string"}
					}
				}
			}
		},
		"children": {
			"type": "array",
			"description": "Nested sub-agents under this job (tree in /tasks). Prefer this over multiple top-level task calls when nesting is required. Max nesting depth is 3.",
			"items": {
				"type": "object",
				"additionalProperties": false,
				"properties": {
					"prompt": {"type": "string", "minLength": 1, "description": "Instructions for the nested sub-agent."},
					"description": {"type": "string", "description": "Short label for the nested job."},
					"agent": {"type": "string", "description": "Named sub-agent profile."},
					"model": {"type": "string", "description": "Optional model override."},
					"background": {"type": "boolean", "description": "Deprecated alias; background is the default."},
					"wait": {"type": "boolean", "description": "Block until this nested job finishes."},
					"worktree": {"type": "boolean", "description": "Run in an isolated git worktree."},
					"grade": {"type": "boolean", "description": "Run implementer + verifier grader loop."},
					"context": {
						"type": "object",
						"description": "Structured handoff context for the nested sub-agent.",
						"additionalProperties": false,
						"properties": {
							"files": {"type": "array", "items": {"type": "string"}, "description": "Relevant file paths."},
							"constraints": {"type": "array", "items": {"type": "string"}, "description": "Constraints the sub-agent must follow."},
							"parent_summary": {"type": "string", "description": "Brief summary of relevant parent context."}
						}
					},
					"children": {"type": "array", "items": {"type": "object"}, "description": "Further nested children (subject to max depth)."}
				},
				"required": ["prompt"]
			}
		},
		"context": {
			"type": "object",
			"description": "Structured handoff context from the parent agent.",
			"additionalProperties": false,
			"properties": {
				"files": {
					"type": "array",
					"items": {"type": "string"},
					"description": "Relevant file paths."
				},
				"constraints": {
					"type": "array",
					"items": {"type": "string"},
					"description": "Constraints the sub-agent must follow."
				},
				"parent_summary": {
					"type": "string",
					"description": "Brief summary of relevant parent context."
				}
			}
		}
	},
	"required": ["prompt"]
}`

// WithDepth stores depth in ctx so nested task tools can read it.
func WithDepth(ctx context.Context, depth int) context.Context {
	return context.WithValue(ctx, depthKey{}, depth)
}

// DepthFromContext returns the current nesting depth stored in ctx.
func DepthFromContext(ctx context.Context) int {
	if d, ok := ctx.Value(depthKey{}).(int); ok {
		return d
	}
	return 0
}

// ── Executor abstraction ──────────────────────────────────────────────────────

// TaskContext carries structured handoff data from parent to sub-agent.
type TaskContext struct { //nolint:revive // Context would collide with context.Context at call sites.
	Files         []string `json:"files,omitempty"`
	Constraints   []string `json:"constraints,omitempty"`
	ParentSummary string   `json:"parent_summary,omitempty"`
}

// Request is the full input for a sub-agent invocation.
type Request struct {
	Prompt      string
	Description string
	Agent       string
	Model       string
	Background  bool
	Wait        bool // parent blocks on result (foreground)
	Worktree    bool
	Grade       bool
	// Resume is a terminal job ID to continue with preserved LLM history.
	Resume  string
	Context TaskContext
	// Batch expands into Children (CSV/list fan-out with {column} templates).
	Batch *BatchSpec
	// Children are nested jobs materialized by the runtime under this task
	// (correct ParentJobID / Depth). Prefer this over calling task multiple
	// times from the parent — repeated top-level calls create siblings.
	Children []Request
}

// Executor runs a sub-agent task and returns the final plain-text result.
type Executor interface {
	Run(ctx context.Context, depth int, req Request) (string, error)
}

// Runner executes a sub-agent task (legacy interface for tests).
type Runner interface {
	Run(ctx context.Context, prompt string) (string, error)
}

// RunnerFactory creates a new Runner for each task invocation.
type RunnerFactory func(ctx context.Context, depth int) (Runner, error)

// ── Tool ──────────────────────────────────────────────────────────────────────

const toolName = "task"

// Tool is the "task" tool implementation.
type Tool struct {
	executor Executor
	factory  RunnerFactory
	maxDepth int
	desc     string
	schema   json.RawMessage
}

// BaseDescription returns the embedded task description with max_depth rendered.
func BaseDescription(maxDepth int) string {
	if maxDepth <= 0 {
		maxDepth = MaxDepth
	}
	return tool.MustRenderDescription(descriptionTemplate, map[string]string{
		"max_depth": strconv.Itoa(maxDepth),
	})
}

// DefaultSchema returns the model-visible JSON schema for the task tool.
func DefaultSchema() json.RawMessage {
	return json.RawMessage(schema)
}

// New creates a Task tool backed by the given Executor.
func New(executor Executor) *Tool {
	return &Tool{
		executor: executor,
		maxDepth: MaxDepth,
		desc:     BaseDescription(MaxDepth),
		schema:   DefaultSchema(),
	}
}

// NewWithFactory creates a Task tool backed by a legacy RunnerFactory.
func NewWithFactory(factory RunnerFactory) *Tool {
	return &Tool{
		factory:  factory,
		maxDepth: MaxDepth,
		desc:     BaseDescription(MaxDepth),
		schema:   DefaultSchema(),
	}
}

// WithDescription overrides the tool description shown to the model.
func (t *Tool) WithDescription(desc string) *Tool {
	if desc != "" {
		t.desc = desc
	}
	return t
}

// WithSchema overrides the JSON schema.
func (t *Tool) WithSchema(schema json.RawMessage) *Tool {
	if len(schema) > 0 {
		t.schema = schema
	}
	return t
}

// WithMaxDepth overrides the default maximum nesting depth.
func (t *Tool) WithMaxDepth(n int) *Tool {
	if n > 0 {
		t.maxDepth = n
	}
	return t
}

// Name returns the tool identifier.
func (t *Tool) Name() string { return toolName }

// Schema returns the JSON schema for the tool arguments.
func (t *Tool) Schema() json.RawMessage { return t.schema }

// Description returns the tool description shown to the model.
func (t *Tool) Description() string { return t.desc }

type params struct {
	Prompt      string      `json:"prompt"`
	Description string      `json:"description"`
	Agent       string      `json:"agent"`
	Model       string      `json:"model"`
	Background  bool        `json:"background"`
	Wait        bool        `json:"wait"`
	Worktree    bool        `json:"worktree"`
	Grade       bool        `json:"grade"`
	Resume      string      `json:"resume"`
	Context     TaskContext `json:"context"`
	Batch       *BatchSpec  `json:"batch"`
	Children    []params    `json:"children"`
}

func (p params) toRequest() Request {
	req := Request{
		Prompt:      p.Prompt,
		Description: p.Description,
		Agent:       p.Agent,
		Model:       p.Model,
		Background:  p.Background,
		Wait:        p.Wait,
		Worktree:    p.Worktree,
		Grade:       p.Grade,
		Resume:      p.Resume,
		Context:     p.Context,
		Batch:       p.Batch,
	}
	if len(p.Children) > 0 {
		req.Children = make([]Request, 0, len(p.Children))
		for _, c := range p.Children {
			req.Children = append(req.Children, c.toRequest())
		}
	}
	return req
}

// Run invokes the sub-agent and returns its final response.
func (t *Tool) Run(ctx context.Context, raw json.RawMessage) (string, error) { //nolint:cyclop // resume/batch/children/worktree paths
	var p params
	if err := json.Unmarshal(raw, &p); err != nil {
		return "", fmt.Errorf("task: invalid params: %w", err)
	}
	hasBatch := p.Batch != nil && (strings.TrimSpace(p.Batch.CSV) != "" || len(p.Batch.Items) > 0 || strings.TrimSpace(p.Batch.Template) != "")
	if p.Prompt == "" && p.Resume == "" && !hasBatch {
		return "", fmt.Errorf("task: prompt is required")
	}
	if p.Prompt == "" && p.Resume != "" {
		p.Prompt = "Continue from where you left off."
	}
	if p.Prompt == "" && hasBatch {
		p.Prompt = "Coordinate batch fan-out of child workers and summarize their results when done."
	}

	depth := DepthFromContext(ctx)
	if depth >= t.maxDepth {
		return "", fmt.Errorf(
			"task: maximum sub-agent nesting depth (%d) exceeded; "+
				"complete tasks at the current level before spawning more",
			t.maxDepth,
		)
	}
	if err := validateChildrenDepth(depth, p.Children, t.maxDepth); err != nil {
		return "", err
	}

	req := p.toRequest()
	if req.Batch != nil {
		expanded, err := ExpandBatch(req, *req.Batch)
		if err != nil {
			return "", err
		}
		req.Children = append(expanded, req.Children...)
		req.Batch = nil
	}

	childCtx := WithDepth(ctx, depth+1)

	if t.executor != nil {
		result, err := t.executor.Run(childCtx, depth, req)
		if err != nil {
			return "", fmt.Errorf("task: sub-agent error: %w", err)
		}
		return result, nil
	}

	if t.factory != nil {
		runner, err := t.factory(ctx, depth)
		if err != nil {
			return "", fmt.Errorf("task: create runner: %w", err)
		}
		result, err := runner.Run(childCtx, p.Prompt)
		if err != nil {
			return "", fmt.Errorf("task: sub-agent error: %w", err)
		}
		return result, nil
	}

	return "", fmt.Errorf("task: no executor configured")
}

func validateChildrenDepth(parentDepth int, children []params, maxDepth int) error {
	for _, c := range children {
		d := parentDepth + 1
		if d >= maxDepth {
			return fmt.Errorf(
				"task: children nesting exceeds maximum depth (%d)",
				maxDepth,
			)
		}
		if err := validateChildrenDepth(d, c.Children, maxDepth); err != nil {
			return err
		}
	}
	return nil
}

// RuntimeExecutor adapts agent.Runtime to task.Executor.
type RuntimeExecutor struct {
	RunFunc func(ctx context.Context, depth int, req Request) (string, error)
}

// Run delegates to RunFunc.
func (e RuntimeExecutor) Run(ctx context.Context, depth int, req Request) (string, error) {
	return e.RunFunc(ctx, depth, req)
}
