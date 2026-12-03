Read the current session todo list.

When to use:
- Resume a multi-step task when the current statuses are uncertain.

When not to use:
- Do not call repeatedly when the current list is already visible in context.

Behavior and limits:
- Returns a JSON array of `id`, `content`, and `status`.
- Valid statuses are `pending`, `in_progress`, `completed`, and `cancelled`.
- Returns `[]` when empty and never modifies the list.
