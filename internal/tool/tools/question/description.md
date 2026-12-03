Ask the user one to four structured multiple-choice questions.

When to use:
- A missing user decision materially changes architecture, behavior, or destructive impact.
- Several valid approaches exist and repository context cannot choose among them.
- Prefer this tool over listing options as plain text in the assistant reply when the user must choose.

When not to use:
- Investigate answers available in the codebase with `read` or `grep`.
- Choose a sensible default for trivial and reversible details.

Behavior and limits:
- Each question requires two to six options and may enable multiple selection.
- A free-text “Other” option is added automatically; do not add a duplicate catch-all.
- Put the recommended option first and label it `(Recommended)`.
- The call waits for the interactive answer and fails when no question bridge exists.
