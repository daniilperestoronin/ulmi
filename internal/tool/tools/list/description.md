List a directory as a shallow or recursive tree. This is the only directory-listing tool.

When to use:
- Inspect immediate children with `recursive:false` (shallow peek).
- Understand a nested project layout with `recursive:true` before choosing files to read.

When not to use:
- Use `glob` when you know a file-name pattern.
- Use `grep` when you know content to search for.

Behavior and limits:
- `path` defaults to the workspace; relative paths resolve from the workspace.
- `recursive` defaults to true and `max_depth` defaults to {{max_depth}} (maximum {{max_depth_limit}}); zero lists only the top level.
- Hidden entries are omitted unless `show_hidden:true`. `.gitignore` is not applied.
- Directory symlinks are listed but not followed. Directories sort before files, then alphabetically.
- Files include size in bytes and modification time — do not use `bash ls` for metadata.
- Unreadable subdirectories are reported inline.
- Output is capped at {{max_entries}} entries; lower `max_depth` or narrow `path` when truncated.
