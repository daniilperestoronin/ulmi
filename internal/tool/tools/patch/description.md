Apply a standard unified diff to one or more files.

When to use:
- Apply an existing `diff -u` or `git diff`.
- Make several related hunks that are clearer as one patch.

When not to use:
- Use `edit` for one exact replacement.
- Use `write` to create or replace a complete file.

Behavior and limits:
- Each file section requires `--- old`, `+++ new`, and one or more `@@ -old,count +new,count @@` hunks.
- Context lines start with a space, removals with `-`, and additions with `+`.
- `/dev/null` in the old or new header creates or deletes a file.
- Relative header paths resolve from the workspace; `path` overrides the first file section only.
- `fuzz` defaults to 2 lines and may be set to zero for exact positions.
- Multi-file application is sequential, not atomic: earlier files may be changed before a later hunk fails.
- When snapshots are enabled, each changed file is recorded for undo.

Example:
```diff
--- a/app.go
+++ b/app.go
@@ -1,2 +1,2 @@
-old
+new
 keep
```
