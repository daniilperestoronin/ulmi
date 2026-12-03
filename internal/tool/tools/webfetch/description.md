Fetch one public HTTP or HTTPS URL as markdown, text, or HTML.

When to use:
- Retrieve a known documentation page, RFC, changelog, or URL found by `websearch`.

When not to use:
- Use `websearch` when the URL is not known.
- Prefer a more targeted tool when one exists for the same data (for example `read` for local files).
- This tool is read-only and cannot perform authenticated or state-changing requests.

Behavior and limits:
- Markdown is the default output format. HTML-to-markdown/text conversion may drop layout or scripts; treat the result as a best-effort extract, not a byte-perfect copy.
- Both `http://` and `https://` are accepted as given; there is no automatic upgrade from HTTP to HTTPS.
- Private, loopback, and link-local targets are blocked, including after redirects.
- Redirects are limited to five.
- The effective default timeout is {{timeout}} seconds; a call may request at most {{max_timeout}} seconds.
- Response bodies larger than {{max_bytes}} bytes are rejected (not silently truncated or summarized).
- Results are fetched live; this tool does not return a local content cache.
