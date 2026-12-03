# Bubble Tea v2

This project uses Bubble Tea **v2** (not v1). Key differences:

- `View()` returns `tea.View` struct, not string. Use `v.SetContent(s)`.
- Imports: `charm.land/bubbletea/v2`, `charm.land/bubbles/v2`, `charm.land/lipgloss/v2`.

## Onboarding

Thirty minutes for a new developer. Read in this order:

1. This file — contract: no event bus, no pointer-`App`, where a field
   goes. New work starts on a bucket, not with `func (a App)`.
2. `app.go` + `update.go` + `view.go` — `App` is a router. The dispatcher
   list in `update.go` is the message map.
3. `turn/` + `turn_apply.go` — the gold standard: policy never takes `App`;
   chrome mutates only in `App.applyTurnOutcome`.
4. [`ui/AGENTS.md`](ui/AGENTS.md) and one widget (`ui/list/help.go`) —
   DTO + `View(th)`. Widgets do not import engine types. Sibling packages
   live under `internal/tui/ui/`. Do not reintroduce `internal/tui/views`.
5. A feature bucket (`overlay` / `perm` / `bash` / `focus` / `chrome`) —
   **new code starts here**. Packages return named outcomes, not `App`.

### New code: bucket vs App

A new `func (a App)` is allowed only for layout, key routing, chrome-apply,
or tea.Model (`Init` / `Update` / `View`). Message and key dispatchers are
package functions (`updateDispatcher` / `keyRouter`): a thin `handleX` /
`update*` router takes `App` as the first argument (msg → bucket → apply).
Method values are not required to fill those slices. Everything else
belongs on a pointer-held bucket or returns an outcome.

| Work | Where |
|---|---|
| Overlay / picker visibility | `overlayState` (`open*` / `close*` / `showing` / `top`) |
| Permission eval, mode, confirm queue | `permState`; chrome via outcome |
| Session-view focus / interrupt menu | `focus.State` (`sessionFocusState`); chrome via `applyFocusOutcome` |
| Bash PTY / `!` runtime | `bash.State` (`bashRunState`); PTY chrome via `applyBashOutcome` |
| Queue/task strips, toast, chrome focus | `chrome.State` (`chromeState`); chrome via `applyChromeOutcome` |
| Engine → widget DTO mapping | `internal/tui/proj` |
| Stream, send queue, tool trackers | `Turn` + `App.applyTurnOutcome` |
| History, identity, persist | `SessionRuntime` |
| Provider, registries, managers | `Deps` |
| Composer ↑/↓ / Ctrl+R | `promptHistState` |
| `tea.Msg` dispatch | package `updateDispatcher` / `keyRouter` (not `App.update*`) |
| Size after visibility change | `App.relayout` |
| Chrome outside the agent cycle | Named `applyXOutcome` per family (`applyTurnOutcome`, `applyPermOutcome`; TUI 10.0 adds overlay/bash/focus/chrome). No generic `applyChrome`. |

Do not add a generic `applyChrome`. Named `applyXOutcome` per bucket
family is the Turn pattern scaled (`applyTurnOutcome`, `applyPermOutcome`,
and during TUI 10.0 `applyOverlayOutcome`, `applyBashOutcome`,
`applyFocusOutcome`, `applyChromeOutcome`). If no bucket fits, extend an existing one or
introduce an outcome. The method-set budget is
`TestApp_MethodBudget` (12 after the dispatcher extract, ceiling 14;
later work only lowers it). Coordinator package funcs that take `App`
are ratcheted by `TestApp_CoordinatorBudget` (`appCoordinatorBudget`
next to `appMethodBudget = 12`; live count, later PRs only lower it;
TUI 10.0 ceiling 40).
The current engineering plan (module bar: gates vs Kubernetes / CoreDNS
internals) lives in [`todo.md`](../../todo.md) (not a product queue).
TUI 9.5 is done and frozen here; TUI 10.0 is the next slice in that plan.
This file holds the invariants.

## Layering

These rules are the contract. Do not introduce a second event bus
(`EventBus`, pub/sub, weakly typed `Event{Kind, Payload}`). Bubble Tea
(`tea.Msg` → `updateDispatchers` → `tea.Cmd`) is the only event loop.

- **Turn must not take `App`.** Do not add `func (t *Turn) ...(a App)`.
  Policy (`OnStreamDone` / `OnToolsDone`, `DecideNext`, `AfterToolRound`,
  `ExecuteAll`) returns a `TurnOutcome`. Chrome (chat, spinner, confirm,
  terminal, persist, stats, compact, dequeue, resume) runs only in
  `App.applyTurnOutcome`. Inputs are `StreamDoneInput` / `ToolsDoneInput`
  / `ToolEnv`; do not pass the root model. One LLM stream completion is
  one outcome — do not split a turn into flush/usage/history messages.
- **No event bus.** Bubble Tea is the only event loop. Views emit typed
  `*Msg`; `updateDispatchers` is the router.
- **Views DTOs.** Widgets store projections, not live engine types
  (`taskmgr.Job`, `mcp.*`, `session.Session`, `agent.Def`,
  `tool/tools/*`, `shellsessions`). Mapping happens in `package tui`
  until `internal/tui/proj` exists, then there. Allowlisted value types
  (`llm.ModelInfo`, `diff`, `skill.Skill`, TUI leaves) stay as-is; do
  not clone them into DTOs.
- **`View(th theme.Theme)`.** Palette is an argument. Do not store `th`
  or lipgloss `Style` on sub-models. Do not call `theme.Active()` from
  `View`. `theme.Active()` / `Set()` stay for tests that prove paint
  ignores the process global; production TUI does not call them.
- **Slash via `*slash.Registry`.** `App` holds a non-nil registry after
  `New`. Composer, help, and toolux parse against that instance. Views
  may import `internal/slash` for the `Command` DTO; they must not call
  package `Parse` / `All` / `RegisterCustom`.
- **Leaves do not import parent `tui` or `views`.** `syntax`,
  `keymap`, `fileopener`, `shell`, `sess`, `turn`, `ui/kit`, `ui/strip` import
  stdlib / chroma / yaml / engine packages only. Enforced by
  `internal/buildcheck`. `turn` must not import `views`.
  `internal/slash` and `internal/theme` must not import `tui`.

Non-goals: second event-driven framework; merge interactive Turn into
`agent.RunLoop`; pointer `tea.Model` App; reintroducing
`internal/tui/views`; one package per overlay (`ui/mcp`, `ui/tasks`, …);
extract `keys.go`; store `context.Context` on Turn.

TUI 10.0 ([`todo.md`](../../todo.md)): coordinator packages return named
outcomes; widgets live in sibling packages under `internal/tui/ui/`
(`kit`, `strip`, `chat`, `composer`, `status`, `list`, `ops`). Do not
reintroduce `internal/tui/views`.

## Sub-model pattern

Root `App` (app.go) delegates to sub-models via typed messages.
Each sub-model: struct + `New*()` constructor + `Update(msg) (Self, tea.Cmd)` + `View(th theme.Theme) string`.

## Messages

- Unexported structs in the file that produces them (e.g. `streamTokenMsg`).
- Exported only if cross-package (e.g. `composer.SendMsg`).
- Always wrap in closure: `func() tea.Msg { return FooMsg{} }`.

## Styles & themes

- Compute at render time via helpers that take `theme.Theme`. Example:
  `barStyle(th)`, `modelStyle(th)`. `View` receives the palette as an
  argument: `View(th theme.Theme) string`. Do not store `th` on sub-models.
  Do not call `theme.Active()` from `View`.
- NEVER store themed lipgloss styles in package-level vars (they'd freeze on first theme).
- `App` owns `theme.Theme`. `/themes` and preview write `a.th` only.

## Layout & overlays

- `App.relayout()` propagates sizes to all sub-models; call after visibility changes. `App.View` lives in `view.go` so `app.go` stays under 500 lines.
- Overlay picker models live on `App.overlay` (`*overlay.State`, aliased
  `overlayState`) with `Open*` / `Close*` / `CloseAll`. Full-screen windows
  live on `Stack` (`overlay.ID`); `Showing(id)` is derived from the stack.
  View and keys use `Top()`. Confirm/question/retry are chat strips, not
  stack layers; `CloseAll` clears windows only. Never nil after `New`;
  mutate fields, do not replace the pointer. `overlay.OpenHelp(HelpInput)`
  returns `Outcome`; `App.applyOverlayOutcome` writes the model.
- Provider, registries, and managers live on `App.deps` (`*Deps`). Same pointer-held rule. `WithTools` / `WithAgent` / other `tui.Option` values write into `Deps` at construction; do not replace the pointer.
- Conversation history, session id/title/goal, stats, and persist store live on `App.sess` (`*SessionRuntime`, type `sess.Runtime`). Same pointer-held rule. Persist (save/load/list/export/fork I/O, compact) lives in `internal/tui/sess`; chat rebuild stays in `chatrebuild.go` as a reaction to history change, not persist. `App.saveSessionCmd` is a thin chrome wrapper around `SessionRuntime.SaveCmd`.
- In-flight stream, send queue, and per-turn tool trackers live on `App.turn` (`*Turn` in `internal/tui/turn`). Same pointer-held rule. `updateStreamChain` is a thin package router (msg → Turn). Turn returns `turn.Outcome` (aliased `TurnOutcome`); `App.applyTurnOutcome` is the only place that mutates chrome. Permission confirm, PTY terminal, and chat cards stay on `App`. `DecideNext` / `AfterToolRound` stay in `internal/agent`.
- Permissions live on `App.perm` (`*perm.State`, aliased `permState`).
  `perm.State` never takes `App`; `App.applyPermOutcome` applies chrome.
- Bash PTY / `!` shell runtime lives on `App.bash` (`*bash.State`, aliased
  `bashRunState`). `bash.State` never takes `App` or chat; PTY chrome is a
  string. `App.applyBashOutcome` writes `chat.SetInlineConfirm`.
  Stream / tool-run / compact-loop counters live on `App.turn.Stream`
  (`*turn.Stream`). Session view focus / interrupt menu live on
  `App.focus` (`*focus.State`, aliased `sessionFocusState`).
  `focus.State` holds `ChatModel` / `InputModel` values and never takes
  `App`; `App.applyFocusOutcome` applies chrome. Pinned queue/task strips, toast,
  and chrome focus live on `App.chrome` (`*chrome.State`, aliased `chromeState`).
  `chrome.State` never takes `App`; `App.applyChromeOutcome` applies composer
  focus and layout. Same
  pointer-held rule. Pending token buffers are plain strings, never
  `strings.Builder`.
- Production I/O uses `App.Context()`, cancelled in `quit()`. Do not fall back to `context.Background()` when a live `streamCtx` is missing; use `a.Context()` so quit still stops the work. `New` may root `appCtx` at `Background`.
- `App` stays a value `tea.Model`. Do not switch to `*App` without a test that a mutation inside a `tea.Cmd` is visible in the next `Update`.
- All `App` methods use a value receiver. Do not add `func (a *App)`.
  Pointer-held buckets already share state across Bubble Tea copies;
  mutations of value fields must return `App` so callers can write
  `a = a.foo()`.

  | Helper | Signature |
  |---|---|
  | Only pointer buckets | `func (a App) foo()` — no return |
  | Mutates value fields (`status`, `chat`, `input`, `spinner`, `width`, flags, …) | `func (a App) foo() App` — callers `a = a.foo()` |
  | Needs `tea.Cmd` and mutates value fields | `(App, tea.Cmd)` or `(tea.Model, tea.Cmd)` |
  | Forbidden | `func (a *App)` |

- `App` methods may route messages, compute layout, and update view
  sub-models. They must not implement the agent loop, session
  persistence, or tool execution. Those live on `Turn`,
  `SessionRuntime`, and `Deps`. New fields on `App` need a reason they
  are not one of those three.
- Key priority: exit confirm > bash > window stack (if any) > confirm/question/retry > slash > at > leader > direct.
- Never block in `Update`; return `tea.Cmd` for async work.
- Large `Update` dispatchers live in `update_stream.go` / `update_tasks.go`.
  Keep `update.go` under 400 lines. Non-test `ui/*` sources stay at most
  450 lines (`internal/buildcheck`). Fill `updateDispatchers` / `keyRouters`
  with package functions, not `App.update*` method values.

## New field — where it goes

Before adding a field to `App`, pick the bucket. Pointer-held buckets
are never nil after `New`; mutate fields, do not replace the pointer.

1. Provider, registry, or manager wired at the composition root → `Deps`
   (`snapshot.OpenFunc`, the live `*snapshot.Manager`, `activeGroup`,
   and `promptCache` live here).
2. Conversation identity, history, stats, or persist store → `SessionRuntime`.
3. In-flight stream, send queue, or per-turn tool trackers → `Turn`
   (`ToolExecEvents`, one-turn allowed-tools restore, and
   `PendingSubagentResume` live here).
4. Overlay / picker visibility → `overlayState`.
5. Bash PTY / `!` shell runtime and `shellMgr` → `bash.State` (`bashRunState`).
6. Permission confirm queue, question/ask bridges → `permState`.
7. Session-view focus / interrupt menu → `focus.State` (`sessionFocusState`).
8. Pinned strips, toast, chrome focus, taskmgr listen, `tasksGlobal`,
   desktop notify → `chrome.State` (`chromeState`).
9. Layout sizes, keymap, leader mode, view sub-models → `App` (view only).
10. Composer prompt history (↑/↓ / Ctrl+R) → `promptHistState`.

Tests for `Turn` live in `internal/tui/turn` (`package turn`) and App-integration
files in `package tui`. Tests for `SessionRuntime` live in `internal/tui/sess`
(`package sess`) plus chrome tests in `package tui`. `App` tests cover layout,
keys, overlay, and chrome — not a second copy of the agent loop.
