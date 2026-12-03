Create a file or replace its complete contents.

When to use:
- Create a file required by the task.
- Rewrite a small file when a targeted replacement would be less clear.

When not to use:
- Use `edit` for localized changes to an existing file.

Style rules:
{{style_rules}}

Behavior and limits:
- Relative paths resolve from the workspace; absolute paths are accepted.
- Parent directories are created automatically.
- Existing content is overwritten completely; there is no append mode.
- Read an existing file with `read` before overwriting it. This tool errors if you overwrite without reading the file in this session. Creating a new file does not require a prior read.
- When snapshots are enabled, the previous state is recorded for undo.
