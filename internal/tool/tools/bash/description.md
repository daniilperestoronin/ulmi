Execute one shell command through {{shell}} and return its output.

When to use:
- Run builds, tests, linters, package managers, version control, or system commands.
- Perform an operation that has no dedicated tool.

When not to use:
- Use `read`, `grep`, `glob`, `list`, `edit`, `write`, or `patch` for their dedicated operations.
- Do not use `ls`, `find`, `tree`, or `dir` to list directories — use `list` (it already includes size and mtime).
- Do not use `cat`, `head`, or `tail` merely to hide output; output is limited automatically.
- Do not commit, push, or perform destructive commands unless the user requested them.

Behavior and limits:
- Commands run via `/bin/sh -c`; `working_dir` defaults to the workspace and is preferred over `cd`.
- Chain dependent commands with `&&`. Send independent commands as separate calls so they can run in parallel.
- Default timeout is {{headless_timeout}} seconds headless and {{interactive_timeout}} seconds with streaming.
- Non-zero exit status is returned as output so the model can inspect it.
- Streaming output remains visible in the TUI. Model history is capped at {{max_bytes}} bytes using head-and-tail truncation.
