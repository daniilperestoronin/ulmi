Delete one file or one empty directory.

When to use:
- Remove a known path that the user no longer needs.

When not to use:
- Do not use this for non-empty directories or bulk deletion. Those destructive operations require an explicit user request and the permission-gated `bash` tool.

Behavior and limits:
- Relative paths resolve from the workspace; absolute paths are accepted.
- The path must exist. Non-empty directories are rejected.
- Exactly one path is removed per call.
- When snapshots are enabled, the pre-delete state is recorded for undo.
