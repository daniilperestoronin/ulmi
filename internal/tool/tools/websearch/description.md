Search the public web through Exa for current information.

When to use:
- Find recent facts, documentation, releases, versions, or candidate URLs.
- Include {{year}} in queries for latest or current information.

When not to use:
- Use `webfetch` when a concrete URL is already known.
- Use `grep` and `read` when the answer is in the workspace.

Behavior and limits:
- Returns ranked titles, URLs, and snippets; use `webfetch` for a full page.
- `num_results` defaults to 8 and is capped at 20.
- `type` is `auto`, `fast`, or `deep`; `livecrawl` is `fallback` or `preferred`.
- This integration exposes no domain-filter parameter. Put domain constraints such as `site:example.com` in the query.
