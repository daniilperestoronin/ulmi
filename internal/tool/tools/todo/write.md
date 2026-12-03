Create or replace the structured todo list for the current task.

When to use:
- Track work with at least three distinct steps or multiple user requirements.
- Keep progress and verification state visible during non-trivial work.

When not to use:
- Skip a todo list for a single trivial or conversational request.

Behavior and limits:
- Every call replaces the complete list; omitted items are deleted.
- Send stable `id`, actionable `content`, and a valid `status` for every item.
- Keep exactly one item `in_progress` while work remains.
- Mark completion only after implementation and required verification finish.
- `todos` may be a JSON array or a string containing that array.

Use it:
- Multi-step feature with implementation, tests, and verification.
- User listed several independent requirements to complete in order.
- Long-running task where progress must stay visible across tool rounds.

Skip it:
- One-line typo fix or a single-file rename.
- Pure Q&A with no implementation work.
- Exploring the codebase before any concrete plan exists.

Example:
```
todos: [
  {"id": "1", "content": "Find auth middleware", "status": "completed"},
  {"id": "2", "content": "Add rate-limit check", "status": "in_progress"},
  {"id": "3", "content": "Add unit tests", "status": "pending"}
]
```
