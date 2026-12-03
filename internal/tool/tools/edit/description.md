Replace one exact, unique string in an existing file.

When to use:
- Make a small, localized change after reading the file.
- Insert text by including a stable anchor in both strings.

When not to use:
- Use `write` to create or completely replace a file.
- Use `patch` for an existing unified diff or several related hunks.

Style rules:
{{style_rules}}

Behavior and limits:
- Relative paths resolve from the workspace; absolute paths are accepted.
- `old_string` must occur exactly once. Zero matches fail with "old_string not found"; multiple matches fail with an occurrence count and ask for more surrounding context. The file is left unchanged in both cases.
- Preserve whitespace exactly (tabs vs spaces). Never copy the `N|` metadata prefix from `read` into `old_string` or `new_string`.
- Read the file with `read` first. This tool errors if you attempt an edit without reading the file in this session.
- The result is a compact diff. When snapshots are enabled, the prior state is recorded.

`N|` prefix trap (most common failure):
`read` emits lines like `  12|\treturn x`. The `  12|` prefix is display metadata only.
- Wrong `old_string`: `"  12|\treturn x"` (includes line number and `|`)
- Correct `old_string`: `"\treturn x"` (exact file bytes after `|`, including leading tabs/spaces)

Example:
```
old_string: "func Ready() bool {\n\treturn false\n}"
new_string: "func Ready() bool {\n\treturn true\n}"
```
