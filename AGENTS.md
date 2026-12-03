# Ulmi

Engineering guide for humans and coding agents working in this repository. Keep
it aligned with the code, `Makefile`, and the living architecture documentation.

`CLAUDE.md` and any other agent entry points are thin wrappers that include this
file. Edit this document only; do not duplicate its content into the wrappers.

## What this service is

Open-source terminal AI agent for coding, research, and automation, built in Go.
TUI-first, provider-agnostic.

This file is the engineering contract for humans and coding agents.
Pull-request process: [`CONTRIBUTING.md`](CONTRIBUTING.md).
How-to guides: [`docs/development.md`](docs/development.md).

## Stack

- Go 1.26.11+, module `github.com/daniilperestoronin/ulmi`
- Bubble Tea v2 (`charm.land/bubbletea/v2`) + Bubbles v2 + Lipgloss v2
- SQLite (`modernc.org/sqlite`) for session persistence
- Glamour for markdown rendering, go-git for VCS ops
- Dependencies are vendored under `vendor/`. After changing `go.mod`, run `make vendor`. Do not hand-edit `vendor/`.

## Commands

Run from the repository root. Format and verify before finishing a change:

```
make fmt
make build-check
make test
make lint
```

`make fmt test lint` is the check CI expects on a pull request.

## Code conventions

Follow [Effective Go](https://go.dev/doc/effective_go),
[Go Code Review Comments](https://go.dev/wiki/CodeReviewComments), and the
[Google Go Style Guide](https://google.github.io/styleguide/go/) (the same
baseline Kubernetes / CoreDNS use). `gofmt` / `goimports` are mandatory
(`make fmt`); `golangci-lint` (`make lint`) is the source of truth for style.

### Errors and control flow

- Wrap errors with `fmt.Errorf("context: %w", err)` at third-party and
  process boundaries. wrapcheck ignores this module
  (`github.com/daniilperestoronin/ulmi/**`); do not re-wrap every
  internal-to-internal return. Use `%w` when a caller must unwrap;
  otherwise `%v` to keep the error contract private.
- Define sentinel errors as `var ErrFoo = errors.New("...")`; compare with `errors.Is` / `errors.As`, never by matching the message string.
- Handle an error once: either log it or return it, not both.
- Check every error, including `Close` on writable files. Do not discard with `_` unless a comment explains why.
- A `Close(ctx)` error on a network or child-process resource (MCP) is
  logged (`slog.WarnContext`) or returned, never both. `_ = x.Close(...)`
  is allowed only with a justifying comment.
- Error strings are lowercase and have no trailing punctuation (`"open config: %w"`, not `"Open config: %w."`).
- Indent the error path: `if err != nil { return ... }` first. Happy path stays at the lowest indent; no `else` after a `return`.
- Return errors; do not panic in library code. `panic` only for truly unrecoverable state in `main`/`init`.
- `context.Context` is the first parameter when present; never store it in a struct.

### Names

- Name length is proportional to scope: `i`, `buf`, `r` locally; descriptive names for exported API.
- Package names: short, lowercase, singular, matching the directory. No `util`, `common`, `misc`, or `helper` packages.
- Do not stutter: `tool.Registry` not `tool.ToolRegistry`; `chat.Model` not `chat.ChatModel`.
- Getters carry no `Get` prefix: `s.Name()`, not `s.GetName()`.
- Initialisms stay caps: `HTTP`, `URL`, `ID`, `JSON` (not `Http`, `Url`, `Id`).
- Receiver names: a 1–2 letter abbreviation of the type (`s *Store`), never `this` or `self`. Use the same name on every method.

### Packages and APIs

- Small packages; composition over inheritance.
- Accept interfaces, return concrete types. Define interfaces in the *consumer* package, with only the methods it needs. Boundaries that already do this: LLM provider, tool, snapshot backend, MCP client, session store.
- Make the zero value useful where practical; avoid `any` / `interface{}` in exported APIs without a clear reason.
- Use the functional options pattern for constructors with many optional parameters.
- `internal/cli` is the composition root; other internal packages must not import it.
- Read configuration through `internal/config`, not ad-hoc environment variables (exceptions: `ULMI_EXPERIMENTAL_LSP`, `EDITOR`).
- Exported symbols need GoDoc that states intent: a full sentence starting with the name and ending with a period. Inline comments explain *why*, not *what*.

### LLM and store ports

- `llm.StreamIterator.Next` takes `context.Context` first. Callers pass the
  stream ctx; a canceled ctx returns `ctx.Err()` immediately. Do not store
  that ctx on the provider iterator (`loggingIterator` included).
- Chat `llm.Provider` has no `Models()` I/O. Config catalog is
  `Registry.Models()`. Live discovery is an optional `Cataloger`
  (`ListModels(ctx)`); type-assert, do not add `ErrNotCataloger`.
- Session and prompt-history stores open with `OpenContext(ctx, …)` only.
  Do not add `Open()` wrappers on `context.Background`.
- `Close()` (no ctx) for local resources (`io.Closer`: sqlite, files).
  `Close(ctx)` when shutdown waits on a child process or the network (MCP).
  Do not add ctx to `session.Store.Close` or prompt-history `Close`.
- `taskmgr.Manager` does not store `context.Context`. Correlation
  (`session_id`, `model`) is mixed onto the argument ctx via
  `logger.WithAttrs` / `SetLogAttrs`, not an owner-fallback Context.
  `App.appCtx` and `turn.Stream.Ctx` are TEA exceptions (see
  `internal/tui/AGENTS.md`).

### Concurrency

- Pass `context.Context` into every blocking, I/O, or network call so it can be cancelled.
- The sender closes a channel, never the receiver.
- Protect shared state with a mutex **or** communicate over a channel — do not mix both on the same data.
- Do not start a goroutine without a clear owner and a way to stop it (`context` or `WaitGroup`).
- Tests run with `-race` (`make test`); keep them race-clean.

### Style

- `golangci-lint` gates every PR. Beyond the v2 defaults (`errcheck`, `govet`, `staticcheck`, `ineffassign`, `unused`), the enabled linters are `bodyclose`, `contextcheck`, `noctx`, `unparam`, `nakedret`, `unconvert`, `copyloopvar`, `misspell`, `errorlint`, `errname`, `revive`, `gocritic`, `gosec`, `cyclop`, `gocyclo`, `funlen`, `wrapcheck`, `sloglint`, `forcetypeassert`, `nilnil`, `rowserrcheck`, and `sqlclosecheck`.
- No naked returns. funlen is **80 lines / 60 statements** (same as
  `.golangci.yml`); `//nolint:funlen` is only for linear composition
  roots, cobra wiring, and wire-format switches.
- Declare variables in the smallest possible scope; no magic numbers — use named constants.
- Prefer stdlib over external deps, and modern Go (`for range n`, `min`/`max`, ...).
- Never embed `sync.Mutex`; name the field (`mu sync.Mutex`).
- Log through `internal/logger` — never `fmt.Println` from library code.
- `//nolint:` only with a justification comment (e.g. `//nolint:cyclop`).

## Testing

- Stdlib `testing` only (no testify, no gomega).
- Black-box tests: `package foo_test`, import the package under test.
- Mocks: define inline in the test file (see `internal/tui/app_test.go`).
- Table-driven tests with `t.Run` when > 2 cases.
- Naming: `Test<Type>_<Method>_<Scenario>` (e.g. `TestStatusModel_View_ContainsModel`).
- Helper funcs: unexported, accept `*testing.T`, call `t.Helper()`.
- Test fixtures: functional options pattern (see `hintsState()` in `status_test.go`).
- New tests use `t.Context()` instead of `context.Background()` (Go 1.24+).
  Do not mass-rewrite existing tests.
- Parallelize independent table-driven cases with `t.Parallel()`. Do not
  parallelize tests that touch `theme.Active()`. Slash commands are
  per-`App` (`*slash.Registry`); two tests may use different registries
  without a process-wide reset. Do not enable the `tparallel` linter.

## Architecture

```
internal/tui/          Bubble Tea v2 TUI (root model: App in app.go)
internal/tui/ui/       Widget siblings: kit, strip, chat, composer, status, list, ops
internal/tui/turn/     In-flight stream, send queue, tool-batch execution
internal/tui/sess/     Conversation history, identity, stats, persist I/O
internal/tui/keymap/   Configurable keybindings
internal/theme/        Themable palette (App.Theme() at render; Active() shim)
internal/slash/        Slash-command registry
internal/llm/          LLM provider abstraction (streaming, retry, registry)
internal/tool/         Tool interface + registry
internal/tool/tools/   Built-in tool implementations (bash, read, write, edit, ...)
internal/agent/        Agent definitions, system prompt builder, sub-agents
internal/taskmgr/      Foreground/background sub-agent job tracking
internal/worktree/     Git worktree isolation for sub-agents
internal/config/       YAML config loading with env var substitution
internal/session/      Session persistence (SQLite/JSON), compact, export, subtasks
internal/prompthistory/ Composer ↑/↓ / Ctrl+R recall (SQLite Store)
internal/permission/   Allow / Ask / Deny permission evaluator
internal/snapshot/     Undo/redo via file snapshots
internal/skill/        Workspace-aware skill matching and injection
internal/mcp/          MCP client and server manager
internal/lsp/          Experimental language-server client and tools
internal/customcmd/    User-defined slash commands
internal/mention/      @file mention parse and resolve
internal/tokencounter/ Token estimates and session cost
internal/shellsessions/ User-shell session tracking for /ps
internal/logger/       slog setup (file path, level)
internal/diff/         Unified-diff parse and workspace git diff
```

## Nested instructions

When editing these trees, also follow the nearest `AGENTS.md` (read it if the tool does not auto-load nested files):

- `internal/tui/AGENTS.md` — Bubble Tea v2 patterns
- `internal/tui/ui/AGENTS.md` — widget DAG and DTO conventions
- `internal/tool/AGENTS.md` — tool interface and registration

## Before finishing

- Add or update tests for behaviour you change.
- User-facing changes: update `docs/` and `[Unreleased]` in `CHANGELOG.md`.
- Do not commit secrets, API keys, or `.env` files.
- Do not open a public issue for a security-sensitive bug; see `SECURITY.md`.
- Keep commits small and focused. Conventional prefixes (`feat:`, `fix:`, `docs:`, `refactor:`, `test:`, `chore:`) are encouraged. Full PR workflow: `CONTRIBUTING.md`.
- Do not add AI agents as commit co-authors or include `Co-authored-by` trailers for them.

## Docs

- `CONTRIBUTING.md` — issues, PRs
- `SECURITY.md` — private vulnerability disclosure
- `docs/development.md` — build, CI, adding a provider / tool / MCP transport; doc freshness checklist
- `docs/architecture.md` — design overview and package map
- `docs/tui.md` — TUI layout, slash commands, keybindings, themes
- `docs/tui-multitask.md` — queue, `/tasks`, `/ps`, `/batch`
- `docs/agents.md` — agent system, user-defined agents, sub-agents
