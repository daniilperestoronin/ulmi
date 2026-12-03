---
title: "FAQ"
linkTitle: "FAQ & Troubleshooting"
weight: 300
---

# FAQ & Troubleshooting

## What can I use Ulmi for?

Ulmi is a terminal AI agent for coding, research, and automation. You can
explore a project, write code, summarize text files, research a topic with
web tools, or automate tasks through shell commands. Available actions depend
on your selected agent, configured tools, and permission rules.

Connect external tools through [MCP](mcp.md), add reusable instructions with
[skills](skills.md), and choose which actions are allowed in
[Permissions](permissions.md). See [Tools](tools.md) for the built-in actions.

## Where is my config?

| Layer | Path |
|---|---|
| Global | `~/.config/ulmi/config.yaml` (or `$XDG_CONFIG_HOME/ulmi/config.yaml`) |
| Project | `ulmi.yaml` in the current working directory |
| Alternate project path | `ULMI_CONFIG=/path/to/config.yaml` (replaces cwd `ulmi.yaml`; not merged on top of it) |

Run `ulmi config init` to scaffold one. Merge order:
[Configuration](configuration.md#source-precedence).

## Where are logs?

JSON files named `ulmi-YYYY-MM-DD.log` under `~/.local/state/ulmi/log`
(or `$XDG_STATE_HOME/ulmi/log`). If you still have files in
`~/.config/ulmi/log` and the state directory has not been created, that
legacy path is used. Set `logging.dir` to override.

At the default `logging.level: info`, a TUI turn and a `ulmi run` are
reconstructable from one file: filter on `turn_id`. Example:

```bash
# latest turn_id
jq -r 'select(.msg == "turn_start") | .turn_id' \
  ~/.local/state/ulmi/log/ulmi-$(date +%F).log | tail -n1

# every record for that turn
jq 'select(.turn_id == "TURN_ID")' \
  ~/.local/state/ulmi/log/ulmi-$(date +%F).log
```

See [Configuration → logging](configuration.md#logging) for the `msg`
table. `logging.level: debug` plus `logging.log_prompts: true` is only
needed when the bug is in prompt shape (redact secrets first).

## Where are sessions stored?

By default `~/.local/share/ulmi/sessions.db` (SQLite). Switch to JSON or
override the path with the `sessions` block. See [Sessions](sessions.md).

## Where is prompt input history stored?

Composer ↑/↓ / Ctrl+R recall uses
`~/.local/share/ulmi/prompt-history.db` by default (separate from
sessions). Configure with `tui.prompt_history` — see
[Configuration](configuration.md) and [TUI Guide](tui.md#prompt-history).

## Where are snapshots stored?

`~/.cache/ulmi/snapshots/<session-id>/` by default. Configure with the
`snapshots` block — see [Snapshots](snapshots.md).

## How do I run with a specific model?

```bash
ulmi --model anthropic/claude-sonnet-4-5
ulmi --model ollama/qwen3:8b
ulmi --model @smart                  # named model group
```

Model groups are defined under `model_groups` in your config and provide
fallback chains.

## How do I use Ollama?

1. Install [Ollama](https://ollama.com).
2. Start the daemon: `ollama serve` (often automatic).
3. Pull a tool-capable model: `ollama pull qwen3-coder`.
4. Run `ulmi`. The default model is `ollama/qwen3-coder`.

## "no provider registered for model …"

You have asked for `provider/model` but the provider is not enabled. Most
likely the provider entry is missing from the config or its API key
environment variable is not set.

Check your config:

```bash
ulmi config validate
```

## "model_group X has no models configured"

The named group exists but its `models:` list is empty (or the entries
were filtered out because their providers are disabled). Add concrete
model IDs whose providers are configured.

## A tool prompt won't go away

The TUI is asking for confirmation because the tool's permission level is
`ask`. Press `y` to allow once, `a` for Always session, `A` for Always
global, or `n` to deny. To skip prompts permanently without the dialog,
add a rule to your config:

```yaml
permissions:
  tools:
    read: allow
    bash: ask
  rules:
    - pattern: "**/*.go"
      edit: allow
    - pattern: "go test*"
      bash: allow
```

See [Permissions](permissions.md) for the priority chain and pattern
syntax.

## How do I read a stuck turn?

A hung stream has `turn_start` without a matching `turn_end`. Filter
today's file by `turn_id` ([Where are logs?](#where-are-logs)):

```bash
jq 'select(.turn_id == "TURN_ID") | {time, msg, duration_ms, stop, err, name, attempts}' \
  ~/.local/state/ulmi/log/ulmi-$(date +%F).log
```

Read records in order:

1. `turn_start` — the turn began (`session_id`, `model`).
2. `llm_round` — each provider call (`duration_ms`, `attempts`, `stop_reason`, `err`).
3. `llm_retry` (WARN) — a 429/5xx that was retried.
4. `tool_done` — each tool (`name`, `call_id`, `is_error`, `denied`).
5. `compact` — history trimmed (`breaker_tripped` if the circuit opened).
6. `turn_end` — `stop` is `ok`, `error`, `cancel`, or `loop_cap`.

If the last line is `llm_round` with a large `duration_ms` and no
`turn_end`, the provider call is still in flight. If you see `tool_done`
without a later `llm_round` or `turn_end`, a tool is blocking. Default
`info` is enough; `debug` is only for prompt-shape bugs.

## How do I undo a change made by the agent?

`/undo` (or `Ctrl+X U`) reverts the last file mutation. `/redo` re-applies
it. List the journal with:

```bash
ulmi snapshot list
```

Details: [Snapshots](snapshots.md).

## Auto-compact removed too much / too little

Auto-compact triggers at 80% of the model context window and asks the
model to summarise the older history while keeping the recent turns. Tune
`sessions.auto_compact_tokens` as the fallback when the window is unknown.
Use `/compact` for a manual, whole-conversation pass. `/context` shows
headroom and the prompt-cache hit-rate.

## Streaming hangs forever

Press `Ctrl+C` once to cancel the stream (the chat shows
`⊘ interrupted`). Press `Ctrl+C` again when idle to quit.

If a remote provider is the cause, check connectivity and provider
credentials. Local Ollama models can hang if they have not finished
loading; try a smaller model or wait for the model to warm up. Then
read the JSON log for the open `turn_id` — see
[How do I read a stuck turn?](#how-do-i-read-a-stuck-turn).

## I want to inspect what the agent is doing

- `/details` (or `Ctrl+X D`) opens the session-statistics overlay.
- `/thinking` toggles display of reasoning blocks for models that emit them
  (currently Claude with extended thinking). `Ctrl+X T` is the **themes**
  picker, not thinking.
- `Ctrl+S` toggles mouse capture. By default mouse capture is on (wheel
  scrolling works immediately). Press `Ctrl+S` to enter select mode, which
  restores the terminal's native text selection so you can copy chunks of the
  chat. Press `Ctrl+S` again to re-enable scrolling. While mouse capture is
  on, hold `Shift` while clicking/dragging to use the OS-native selection.

## Can I run Ulmi headless?

```bash
ulmi run "your prompt here"
ulmi run --format json "..."
```

`ulmi run` does not currently load tools. For full agent runs in CI,
watch the [CLI Reference](cli.md) — `ulmi serve` is roadmap only and
does not exist yet.

## Why is the binary so large?

A typical stripped binary is around 25–30 MB; the size is enforced in CI.
Most of it comes from `go-git`, the SQLite driver, and the embedded
markdown / chroma renderers. If you do not need undo via `shadowgit`, the
default `cas` backend keeps `go-git` out of the working set at runtime
but it is still linked. Removing optional dependencies is on the roadmap.

## Where do skill / agent files go?

| Type | Global | Project |
|---|---|---|
| Agents | `~/.config/ulmi/agents/<name>.md` | `.ulmi/agents/<name>.md` |
| Skills | `~/.config/ulmi/skills/<name>.md` | `.ulmi/skills/<name>.md` |
| Themes | `~/.config/ulmi/themes/<name>.yaml` | _n/a_ |

Project-level files override same-named global ones.

## How do I report a bug?

Open an issue on
[GitHub](https://github.com/daniilperestoronin/ulmi/issues) with:

- The output of `ulmi version`.
- Your platform (`uname -a`).
- Your config (with secrets redacted).
- A minimal reproduction or transcript.
- JSON logs for the affected `turn_id` at default `info` (see
  [Where are logs?](#where-are-logs)). That is enough to reconstruct the
  turn. Set `logging.level: debug` and `logging.log_prompts: true` only if
  the bug is in prompt shape (redact secrets first); both are off by
  default.

If Ulmi misbehaves with a particular model, mention the provider and
model ID — and whether the same prompt works through the provider's
official client.

## How do I propose a new feature?

Open an issue describing the use case before sending a large pull
request. Significant features usually start with a discussion. See
[`CONTRIBUTING.md`](../CONTRIBUTING.md) for the full workflow.
