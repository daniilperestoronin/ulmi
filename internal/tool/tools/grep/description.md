Search text-file contents with a Go RE2 regular expression.

When to use:
- Locate symbols, literals, configuration keys, or TODOs.
- Find the line range to inspect with `read`.
- Speculatively run several potentially useful searches as parallel `grep` calls in one message.

When not to use:
- Use `glob` for file-name searches.
- Use `bash` with `rg` only when you need features this tool does not expose, such as counts.
- For open-ended exploration that needs several rounds of glob+grep+read, use `task` (sub-agent) instead of chaining many searches yourself.

Behavior and limits:
- `path` defaults to the workspace; relative paths resolve from the workspace.
- RE2 does not support lookaround or backreferences.
- `include` and `exclude` match file names during directory searches.
- Hidden and ignored paths, including `.git`, are searched; `.gitignore` is not applied.
- Directory symlinks are not followed. Results follow lexicographic path order.
- Output is `file:line:content` and is capped at `max_results` (default {{max_results}}, maximum {{max_allowed}}).

Example:
```
pattern: "func New[A-Z]\\w*\\("
include: "*_test.go"
```
Typical output line: `internal/tool/registry_test.go:32:func NewRegistry() *Registry {`
