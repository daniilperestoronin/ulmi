Find files by path or file-name pattern.

When to use:
- Discover files such as `**/*.go`, `src/**/*.ts`, or `*_test.go`.
- Build a file set to inspect with `read` or search with `grep`.
- Speculatively run several potentially useful globs as parallel `glob` calls in one message.

When not to use:
- Use `grep` to search file contents.
- Do not run `find` through `bash` when this tool can express the search.
- For open-ended exploration that needs several rounds of glob+grep+read, use `task` (sub-agent) instead of chaining many searches yourself.

Behavior and limits:
- `base_dir` defaults to the workspace; relative values resolve from the workspace.
- `**` matches zero or more path segments. A bare pattern such as `*.go` matches that file name at any depth.
- Hidden and ignored paths, including `.git`, are searched; `.gitignore` is not applied.
- Directory symlinks are not followed. Results are sorted lexicographically.
- Results are capped at {{max_results}} paths; narrow the pattern when truncated.

Example:
```
pattern: "**/*.go"   # Go files at any depth (explicit)
pattern: "*.go"      # same: bare *.go also matches at any depth
pattern: "internal/**/*_test.go"
```
