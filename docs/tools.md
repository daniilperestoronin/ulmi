---
title: "Tools"
weight: 60
---

# Tools

Tools are the actions an agent can invoke. They are exposed to the LLM as
JSON-schema function definitions, and any conforming `tool_call` from the
model is dispatched to the matching tool implementation.

## The `Tool` interface

The contract every tool implements lives in
[`internal/tool/tool.go`](../internal/tool/tool.go):

```go
type Tool interface {
    Name() string
    Description() string
    Schema() json.RawMessage   // JSON Schema for parameters
    Run(ctx context.Context, params json.RawMessage) (string, error)
}
```

The output is a plain-text string fed back to the model as a `tool` message.
Errors are surfaced through `tool.Result.IsError = true` so the model can
self-correct without aborting the loop.

The registry, permission gating, and parallel execution semantics are
documented in [Architecture](architecture.md).

## Built-in tools

Tools are registered in
[`internal/tool/builtin/registry.go`](../internal/tool/builtin/registry.go)
(`NewRegistry`). Runtime-only tools are added later by the composition
root: `task` and `question` after TUI/sub-agent wiring, `skill` when a
catalog is non-empty, LSP tools when `ULMI_EXPERIMENTAL_LSP` is set,
MCP tools when servers connect.

### File system

| Tool | What it does | Required params |
|---|---|---|
| `read` | Read one or more files or 1-indexed line ranges (2,000 lines / 100 KiB per file). | `path` or `paths` |
| `write` | Create or overwrite a file. | `path`, `content` |
| `edit` | Replace an exact, unique string inside a file. | `path`, `old_string`, `new_string` |
| `delete` | Delete a single file. | `path` |
| `glob` | Find up to 1,000 files by glob pattern. | `pattern` |
| `grep` | Regex search with include / exclude filters (200 matches by default). | `pattern` |
| `list` | Shallow or recursive directory tree, capped at 2,000 entries. | `path` |
| `patch` | Apply a unified diff to one or more files (multi-file, fuzzy, create / delete). | `patch` |

`write`, `edit`, `delete`, and `patch` are confined to the workspace root
(the directory Ulmi was started in, or the value stored by
`tool.WithWorkspace`). Relative paths resolve inside that root. Absolute
paths outside it, `..` escapes, and symlinks that resolve outside the root
are rejected. Read-only tools (`read`, `glob`, `grep`, `list`) still accept
absolute paths anywhere so the model can inspect files the user points at.

`write`, `edit`, `delete`, and `patch` integrate with the
[snapshot manager](snapshots.md): the pre-mutation state is captured before
modifying the file so `/undo` can restore it later.

Multi-file `patch` calls are sequential, not atomic. See the proposed
[V4A `apply_patch` migration](architecture/apply-patch-v4a.md).

### Web

| Tool | What it does | Required params |
|---|---|---|
| `webfetch` | Fetch a public URL; return `markdown` (default), `text`, or `html`. Blocks private/local addresses (SSRF). | `url` |
| `websearch` | Search the web via Exa hosted MCP (`web_search_exa`). Optional `web.search.api_key` (or `$EXA_API_KEY` copied into that field at load). | `query` |
| `question` | Ask the user structured multiple-choice questions (TUI only). | `questions` |

Defaults: `webfetch` / `websearch` require confirmation (`ask`); `question` is `allow`.
Disable search with `web.search.enabled: false`. All three remain available in
`/plan` and `/ask` modes.

### Shell

| Tool | What it does | Required params |
|---|---|---|
| `bash` | Execute a shell command via `/bin/sh -c` with a timeout. | `command` (`timeout`, `working_dir` optional) |

Stdout and stderr are captured. Non-zero exit codes are reported in the
output rather than as Go errors so the model can reason about them. The
default timeout is 30 seconds and is overridable per call. Model history keeps
at most 200 KiB using head-and-tail truncation; the streaming TUI still receives
the complete output.

### Task management

| Tool | What it does |
|---|---|
| `todo_read` | Returns the current todo list as JSON. |
| `todo_write` | Replaces the entire todo list with a new array of `{id, content, status}` items. |

Statuses are `pending`, `in_progress`, `completed`, `cancelled`. The list is
in-memory and shared across the parent agent and any sub-agents launched via
the `task` tool.

### Skills

| Tool | What it does | Required params |
|---|---|---|
| `skill` | Load a skill's full instructions into the volatile system message by name. Registered only when at least one skill is installed. | `name` |

See [Skills](skills.md). Explicit `$skill-name` in the composer and the
`/skills` picker still work when the tool is unregistered (empty catalog).

### Sub-agents

| Tool | What it does | Params |
|---|---|---|
| `task` | Spawn an isolated sub-agent; returns its final answer (or a background job ID). | `prompt` (required); see below |

| Param | Type | Description |
|---|---|---|
| `prompt` | string | Complete instructions (required). |
| `description` | string | Short label for logs and `/tasks`. |
| `agent` | string | Named sub-agent profile (`explore`, `implementer`, `verifier`, …). |
| `model` | string | Optional `provider/model` override for this sub-agent. |
| `background` | bool | Deprecated alias — tasks are **background by default**. Prefer `wait`. |
| `wait` | bool | When `true`, parent blocks until the sub-agent finishes (foreground). |
| `worktree` | bool | Run in an isolated git worktree. |
| `grade` | bool | Run implementer + verifier grader loop (always background unless `wait`). |
| `context` | object | Structured handoff: `files`, `constraints`, `parent_summary`. |
| `children` | array | Nested task requests materialized under this job (real `/tasks` tree). |

Built-in sub-agent presets: `explore`, `implementer`, `verifier`, `bash-runner`
(and hidden `lsp-explore` when LSP is enabled). User-defined profiles use
`subagent: true` in `.ulmi/agents/*.md`. See
[Agents → Sub-agents](agents.md#sub-agents-task-tool).

Sub-agents run with a fresh history (no access to the parent's chat).
Each named profile can use its own model, tool set, and system prompt.
Maximum nesting depth is 3; the loop budget is halved at every level.

#### Example: explore with context

```json
{
  "agent": "explore",
  "prompt": "Map the authentication flow",
  "wait": true,
  "context": {
    "files": ["internal/auth/login.go"],
    "constraints": ["read-only"],
    "parent_summary": "Refactoring JWT refresh"
  }
}
```

#### Example: graded implementation

```json
{
  "agent": "implementer",
  "prompt": "Add retry logic to the HTTP client",
  "grade": true,
  "worktree": true
}
```

### LSP (experimental)

When `ULMI_EXPERIMENTAL_LSP=true` and a language server is detected, five
tools are registered:

| Tool | What it does |
|---|---|
| `lsp_definition` | Go to definition for a symbol at file:line:character. |
| `lsp_references` | All references to the symbol at the given position. |
| `lsp_hover` | Hover documentation. |
| `lsp_symbols` | Workspace symbol search. |
| `lsp_call_hierarchy` | Incoming / outgoing call tree. |

See [LSP](lsp.md).

### MCP

Any tool exposed by a connected MCP server is registered as
`mcp__<server-name>__<tool-name>`. The server's JSON Schema is forwarded
unchanged. See [MCP](mcp.md).

## Examples

### `read`

```json
{ "path": "internal/agent/engine.go", "start_line": 100, "end_line": 150 }
```

Returns the file with line-number prefixes (`100|…`).

### `edit`

```json
{
  "path": "internal/api/handler.go",
  "old_string": "return result",
  "new_string": "if err != nil {\n    return fmt.Errorf(\"handle: %w\", err)\n}\nreturn result"
}
```

`old_string` must match exactly once. The tool returns a small unified diff
with a `@@` hunk header (so the TUI can show a line-number gutter and open
the file at the change) and, when a snapshot manager is wired in, records
the mutation for undo.

### `grep`

```json
{
  "pattern": "func New[A-Z]\\w+",
  "path": "internal/",
  "include": "*.go",
  "exclude": "*_test.go",
  "case_insensitive": false
}
```

Returns up to 200 matches in `file:line:content` form, capped to keep the
context manageable.

### `bash`

Requires `/bin/sh`; shell execution is supported on Unix and WSL, not native
Windows. File tools remain available on native Windows.

```json
{ "command": "go test ./internal/agent/...", "timeout": 60 }
```

Combined stdout / stderr is returned plus a `[exit: …]` line on non-zero
exit codes. Subject to the [permission system](permissions.md) — by default
the TUI asks for confirmation.

### `task`

```json
{
  "description": "Audit the auth handler",
  "prompt": "Open internal/api/auth.go, list every place that calls db.Exec without context, and propose fixes."
}
```

A child agent runs the request and returns a plain-text final answer. The
parent agent sees only the answer, not the child's intermediate reasoning.

### `websearch`

```json
{ "query": "golang context WithCancel Cause", "num_results": 5 }
```

### `webfetch`

```json
{ "url": "https://pkg.go.dev/context", "format": "markdown" }
```

### `question`

```json
{
  "questions": [
    {
      "header": "API style",
      "question": "How should the new endpoint accept input?",
      "options": [
        { "label": "JSON body", "description": "POST application/json" },
        { "label": "Query params", "description": "GET with filters" }
      ]
    }
  ]
}
```

The TUI shows an inline chooser; the tool blocks until the user submits or
cancels. Outside the TUI the tool returns `no interactive user`.

## Tool error handling

When a tool returns an error or panics:

- The registry catches it and emits a `tool.Result{IsError: true}`.
- The TUI shows the error in the chat with a `⚠` prefix.
- The model receives the error as a `tool` message so it can adapt.

This means a single failed tool call rarely aborts the conversation — the
model can read the error, retry, or change strategy.

## Adding a new tool

1. Create a package under
   [`internal/tool/tools/<name>/`](../internal/tool/tools/) with a `tool.go`
   implementing the `Tool` interface.
2. Register statically configured tools in
   [`internal/tool/builtin/registry.go`](../internal/tool/builtin/registry.go)
   (`NewRegistry`). Runtime-only tools (`task`, `question`, `skill`, LSP,
   MCP) stay wired from `internal/cli`.
3. (Optional) Add a permission entry in `internal/permission/permission.go`
   if the tool falls outside the `bash` / `edit` categories.
4. Write unit tests next to the implementation; the `_test.go` files in the
   existing tools are good templates.

`Schema()` must be a JSON Schema object. Do not use `oneOf`, `allOf`, or
`anyOf` at the top level: Anthropic's Messages API rejects them. Express
mutual exclusivity in property descriptions and enforce it in `Run`.

The tool is automatically picked up by every agent unless the agent's
`AllowedTools` list explicitly opts out.
