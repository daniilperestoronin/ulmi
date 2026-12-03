# status

Status bar, hints line, toast, context overlay, and pinned queue/task
strips. Pinned panels may import `ui/kit`.

Do not import parent `tui`, `views`, `ui/chat`, `ui/composer`, or
`ui/strip`. Widgets stay DTO + `View(th theme.Theme)`.
The pinned task strip holds `PanelJob`; full `TaskItem` lives in `ui/ops`.
