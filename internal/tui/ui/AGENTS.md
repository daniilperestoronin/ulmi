# Widget packages (`internal/tui/ui`)

Sibling widget packages under `internal/tui/ui/`. Do not reintroduce
`internal/tui/views` or add `ui/mcp` / `ui/tasks` (one package per
overlay is a non-goal). Per-package notes live in each subdirectory's
`AGENTS.md`.

Each file is a standalone sub-model. No shared Init/Update/View on a
package itself.

## DAG

| Package | Owns | May import among `ui/*` |
|---|---|---|
| `kit` | picker overlay chrome, inline autocomplete, pinned-strip helpers | none (leaf) |
| `strip` | confirm, retry, question, live terminal (`View() string`) | kit |
| `chat` | transcript, cards, live jobs | kit |
| `composer` | input, slash/@/$, editor overlay, history search | kit only |
| `status` | status bar, hints, toast, context, pinned queue/task strips | kit only |
| `list` | catalog pickers, help, details | kit |
| `ops` | tasks, mcp, ps, permissions, diff | kit, strip, status |

`ui/*` ↛ parent `tui`. `list` ↛ `ops`; `ops` ↛ `list`. `chat` ↛ `strip`
(`SetInlineConfirm(string)` only). `strip` ↛ `chat`.

## New view checklist

1. Exported struct (e.g. `FooModel`)
2. `NewFooModel(...)` constructor with sensible defaults
3. `SetSize(w, h int)` for layout
4. `Update(msg tea.Msg) (FooModel, tea.Cmd)` -- return self by value
5. `View(th theme.Theme) string` — palette is an argument; do not store
   `th` or lipgloss `Style` on the model.

## Layering

Widgets store and render projections. Intent messages keep IDs as
strings (`TaskAbortMsg{ID}`); `App` resolves them against `Deps`.

### DTO checklist

When an overlay would otherwise import a live engine type:

1. Add a copyable `*Item` (or question/permissions labels) in the widget
   package. Do not embed engine structs or hold runtime pointers
   (`*taskmgr.Manager`, MCP clients, session stores).
2. Map engine → DTO in `internal/tui/proj`. Widget tests construct DTO
   literals; mapper tests live beside the helpers.
3. Keep intent messages as IDs (`MCPReconnectMsg{Server}`,
   `PsKillMsg{ID}`). Do not put engine handles on `*Msg`.
4. Do **not** clone types that are already picker values:
   `llm.ModelInfo`, `diff`, `skill.Skill`.

Cloned projections: `TaskItem`, `MCPServerItem` / `MCPToolItem`,
`SessionItem`, `AgentItem`, `TodoItem`, `ShellItem`, `QuestionItem` /
`QuestionOption` / `QuestionAnswer`. Permissions overlay edits
`config.PermissionsConfig` with string presets and levels.

### Forbid (enforced by `internal/buildcheck`)

| Package | Why |
|---------|-----|
| `internal/taskmgr` | live job record; overlay holds `TaskItem` |
| `internal/mcp` | connection runtime |
| `internal/session` | persist entity |
| `internal/agent` | `Def` is engine config |
| `internal/tool/tools/*` | tool implementation types |
| `internal/shellsessions` | live bash / `!` sessions; overlay holds `ShellItem` |
| `internal/permission` | engine evaluator / question bridge; overlays use labels and `config.PermissionsConfig` |

### Allow

| Package | Why |
|---------|-----|
| `internal/theme`; `internal/tui/keymap`, `syntax`, `shell`; `internal/slash` | palette / TUI leaves / slash DTO |
| `internal/llm` | `ModelInfo` is picker data |
| `internal/diff` | hunk / file patch values |
| `internal/skill` | skill metadata |
| `internal/mention/index` | at-picker rows |
| `internal/prompthistory` | composer recall entries |
| `internal/tokencounter` | status-panel numbers |
| `internal/config` | permissions overlay edits `PermissionsConfig` in place |

**Slash:** receive `[]slash.Command` from App. Do not call `slash.All` /
`slash.Parse`.

**Theme:** `View(th)` uses the argument. Do not call `theme.Active()`
from `View`. Chat-card mutators paint with `theme.LoadOrDefault(cacheTheme)`.

## Overlay closing

Emit a `FooClosedMsg` so `App.Update` toggles `showFoo = false`.
Selection: emit `FooSelectedMsg{Value}`.

## Inline confirm pattern

`ConfirmModel`, `RetryConfirmModel`, `TerminalModel` in `internal/tui/ui/strip`
render inside chat via `chat.SetInlineConfirm(view)`.
Not centered overlays -- they live in the viewport.

## Passive sub-models

`SlashPickerModel`, `AtPickerModel` have no `Update` -- App drives them directly (SetMatches, MoveUp/Down).

## Style reference

See `internal/tui/ui/status/status.go` for the pattern: `barStyle(th)` takes the palette passed
into `View(th)`. Do not store styles on the model.
