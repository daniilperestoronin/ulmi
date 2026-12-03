Spawn an isolated sub-agent to accomplish a focused task. The sub-agent runs with its own conversation history and returns its final answer. Maximum nesting depth is {{max_depth}}.

When to use:
- Multi-hop or multi-file research of an existing codebase that needs several glob/grep/read rounds.
- Parallelizable independent workstreams that benefit from separate agents in one message.
- Named workflows such as explore → implementer → verifier via `children` or nested `task` calls.
- Long-running work that should run in the background and notify the parent when done.

When not to use:
- Do not delegate reading a specific known file — call `read` (or `glob` to locate it) yourself.
- Do not spawn a sub-agent for a pinpoint class/symbol/string search — use `grep`.
- Do not use `task` when the answer lives in 2–3 known files — `read` them directly.
- Simple directory/file questions (“what's here?”): call `list` — do not spawn explore or bash-runner.
- Greenfield create/scaffold work (new app, empty folder): implement with `write`/`edit` (or spawn implementer with `wait:true`). Do not spawn explore first.
- One-off shell commands: use `bash` yourself.
- Do not re-spawn the same agent after a successful result; only retry on a real failure with a changed prompt.

Usage notes:
- Launch several independent sub-agents in parallel with multiple `task` calls in one message.
- Do not redo work the sub-agent already completed; trust its result unless verification fails.
- Tell the sub-agent explicitly whether to write code or only explore, and how to verify success.
- Background is the default: a job ID returns immediately. When a background wave finishes, the parent is notified — continue then; do not claim you already waited. Set `wait:true` only when you must block in the same tool turn.
- Calling `task` multiple times from the current agent creates siblings (flat `/tasks` list), not a parent→child tree. For a nested tree (explore → implementer → verifier), use one `task` call with a `children` array, or let a running sub-agent call `task` itself.
- Prefer `children` when the user asks for a nested chain up front. Do not use that pattern for greenfield create tasks.

Behavior and limits:
- Nesting deeper than {{max_depth}} fails with an error.
- Optional `agent`, `model`, `wait`, `worktree`, `grade`, `resume`, `batch`, `context`, and `children` control profile, model, blocking, isolation, grader loop, resume, fan-out, handoff, and nested jobs.
- Use `resume: <jobID>` with a new `prompt` to continue a done/failed/cancelled sub-agent with its full tool-call history (runs in the foreground).
- Use `batch` with `template` + `csv` or `items` to fan out `{column}` placeholders into nested children under this job (concurrency: `agents.max_threads`).
- `context.files`, `context.constraints`, and `context.parent_summary` pass structured handoff; the sub-agent cannot see the parent chat.
