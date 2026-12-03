Read one or more text files with stable line numbers.

When to use:
- Inspect source, configuration, documentation, or logs.
- Read a file before composing an `edit`.
- Read several known files at once through `paths`, or issue parallel `read` calls in one message when the files are independent.
- Prefer a wider window when you need surrounding context. Avoid tiny repeated slices of 20–30 lines.

When not to use:
- Use `grep` to locate content in unknown or large files.
- Use `glob` to discover file names.
- Images, PDFs, and binary attachments are not supported.

Behavior and limits:
- Relative paths resolve from the workspace; absolute paths are accepted.
- Use either `path` or `paths`, never both.
- `start_line` and `end_line` are 1-indexed and inclusive. For a full file, omit both and let the tool return up to the per-file cap.
- Output lines use `N|content`; the `N|` prefix is metadata and must not be copied into `edit`.
- Large results are capped at {{max_lines}} lines or {{max_bytes}} bytes per file. Continue with a later `start_line` only when that cap is hit — do not pre-slice into many micro-reads.
