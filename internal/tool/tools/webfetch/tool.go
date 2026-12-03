// Package webfetch implements the "webfetch" tool for fetching URL content.
package webfetch

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/daniilperestoronin/ulmi/internal/config"
	"github.com/daniilperestoronin/ulmi/internal/tool"
)

//go:embed description.md
var description string

const (
	toolName = "webfetch"

	defaultTimeout  = 30 * time.Second
	maxTimeout      = 120 * time.Second
	defaultMaxBytes = 5 << 20 // 5 MiB

	schema = `{
		"type": "object",
		"additionalProperties": false,
		"properties": {
			"url": {
				"type": "string",
				"minLength": 1,
				"description": "The URL to fetch (http or https)."
			},
			"format": {
				"type": "string",
				"description": "Return format: markdown (default), text, or html.",
				"enum": ["markdown", "text", "html"],
				"default": "markdown"
			},
			"timeout": {
				"type": "integer",
				"minimum": 1,
				"maximum": 120,
				"description": "Timeout in seconds (max 120). Uses the configured default when omitted."
			}
		},
		"required": ["url"]
	}`
)

// Option configures a Tool.
type Option func(*Tool)

// WithHTTPClient overrides the HTTP client (tests).
func WithHTTPClient(c *http.Client) Option {
	return func(t *Tool) { t.client = c }
}

// WithAllowPrivate disables SSRF private-IP checks (tests only).
func WithAllowPrivate(allow bool) Option {
	return func(t *Tool) { t.allowPrivate = allow }
}

// WithMaxBytes sets the response size cap.
func WithMaxBytes(n int64) Option {
	return func(t *Tool) {
		if n > 0 {
			t.maxBytes = n
		}
	}
}

// WithDefaultTimeout sets the default request timeout.
func WithDefaultTimeout(d time.Duration) Option {
	return func(t *Tool) {
		if d > 0 {
			if d > maxTimeout {
				d = maxTimeout
			}
			t.defaultTimeout = d
		}
	}
}

// Tool implements URL fetching with SSRF protections.
type Tool struct {
	client         *http.Client
	maxBytes       int64
	defaultTimeout time.Duration
	allowPrivate   bool
	description    string
}

// NewFromConfig builds a Tool from config.Web.Fetch.
func NewFromConfig(cfg config.WebFetchConfig, opts ...Option) *Tool {
	opts = append([]Option{
		WithMaxBytes(cfg.MaxBytes),
		WithDefaultTimeout(time.Duration(cfg.TimeoutSeconds) * time.Second),
	}, opts...)
	return New(opts...)
}

// New creates a webfetch Tool.
func New(opts ...Option) *Tool {
	t := &Tool{
		maxBytes:       defaultMaxBytes,
		defaultTimeout: defaultTimeout,
	}
	for _, opt := range opts {
		opt(t)
	}
	if t.client == nil {
		t.client = t.buildClient()
	}
	t.description = tool.MustRenderDescription(description, map[string]string{
		"timeout":     strconv.Itoa(int(t.defaultTimeout / time.Second)),
		"max_timeout": strconv.Itoa(int(maxTimeout / time.Second)),
		"max_bytes":   strconv.FormatInt(t.maxBytes, 10),
	})
	return t
}

// Name returns the tool identifier.
func (t *Tool) Name() string { return toolName }

// Schema returns the JSON schema for the tool arguments.
func (t *Tool) Schema() json.RawMessage { return json.RawMessage(schema) }

// Description returns the tool description shown to the model.
func (t *Tool) Description() string { return t.description }

type params struct {
	URL     string `json:"url"`
	Format  string `json:"format"`
	Timeout int    `json:"timeout"`
}

func (t *Tool) buildClient() *http.Client {
	return &http.Client{
		Timeout: t.defaultTimeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return fmt.Errorf("stopped after 5 redirects")
			}
			if !t.allowPrivate {
				if err := assertPublicURL(req.Context(), req.URL); err != nil {
					return err
				}
			}
			return nil
		},
	}
}

type fetchParams struct {
	URL     *url.URL
	Format  string
	Timeout time.Duration
}

func validateFetchParams(raw json.RawMessage, defaultTimeout time.Duration) (fetchParams, error) {
	var p params
	if err := json.Unmarshal(raw, &p); err != nil {
		return fetchParams{}, fmt.Errorf("invalid params: %w", err)
	}
	p.URL = strings.TrimSpace(p.URL)
	if p.URL == "" {
		return fetchParams{}, fmt.Errorf("url is required")
	}
	u, err := validateURLScheme(p.URL)
	if err != nil {
		return fetchParams{}, err
	}

	format := strings.ToLower(strings.TrimSpace(p.Format))
	if format == "" {
		format = "markdown"
	}
	switch format {
	case "markdown", "text", "html":
	default:
		return fetchParams{}, fmt.Errorf("format must be markdown, text, or html")
	}

	timeout := defaultTimeout
	if p.Timeout > 0 {
		timeout = time.Duration(p.Timeout) * time.Second
	}
	if timeout > maxTimeout {
		timeout = maxTimeout
	}
	return fetchParams{URL: u, Format: format, Timeout: timeout}, nil
}

type fetchBody struct {
	Bytes []byte
	MIME  string
}

func (t *Tool) doFetch(ctx context.Context, p fetchParams) (fetchBody, error) {
	reqCtx, cancel := context.WithTimeout(ctx, p.Timeout)
	defer cancel()

	if !t.allowPrivate {
		if err := assertPublicURL(reqCtx, p.URL); err != nil {
			return fetchBody{}, err
		}
	}

	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, p.URL.String(), nil)
	if err != nil {
		return fetchBody{}, fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; ulmi/1.0)")
	req.Header.Set("Accept", acceptFor(p.Format))
	req.Header.Set("Accept-Language", "en-US,en;q=0.9")

	client := t.client
	if client == nil {
		client = t.buildClient()
	}
	// Per-call timeout via context; keep client Timeout as upper bound.
	resp, err := client.Do(req)
	if err != nil {
		return fetchBody{}, fmt.Errorf("fetch: %w", err)
	}
	defer resp.Body.Close() //nolint:errcheck // response body; close error is not actionable

	if resp.ContentLength > 0 && resp.ContentLength > t.maxBytes {
		return fetchBody{}, fmt.Errorf("response too large (exceeds %d byte limit)", t.maxBytes)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fetchBody{}, fmt.Errorf("unexpected status %d", resp.StatusCode)
	}

	limited := io.LimitReader(resp.Body, t.maxBytes+1)
	body, err := io.ReadAll(limited)
	if err != nil {
		return fetchBody{}, fmt.Errorf("read body: %w", err)
	}
	if int64(len(body)) > t.maxBytes {
		return fetchBody{}, fmt.Errorf("response too large (exceeds %d byte limit)", t.maxBytes)
	}

	ct := resp.Header.Get("Content-Type")
	mime := strings.ToLower(strings.TrimSpace(strings.Split(ct, ";")[0]))
	return fetchBody{Bytes: body, MIME: mime}, nil
}

func formatBody(format, mime, content string) string {
	switch format {
	case "html":
		return content
	case "text":
		if strings.Contains(mime, "html") {
			return htmlToText(content)
		}
		return content
	default: // markdown
		if strings.Contains(mime, "html") {
			return htmlToMarkdown(content)
		}
		return content
	}
}

// Run fetches the URL and returns formatted content.
func (t *Tool) Run(ctx context.Context, raw json.RawMessage) (string, error) {
	p, err := validateFetchParams(raw, t.defaultTimeout)
	if err != nil {
		return "", err
	}
	body, err := t.doFetch(ctx, p)
	if err != nil {
		return "", err
	}
	if strings.HasPrefix(body.MIME, "image/") {
		return fmt.Sprintf("Image content type %q at %s; not inlined in v1.", body.MIME, p.URL.String()), nil
	}
	return formatBody(p.Format, body.MIME, string(body.Bytes)), nil
}

func acceptFor(format string) string {
	switch format {
	case "text":
		return "text/plain;q=1.0, text/markdown;q=0.9, text/html;q=0.8, */*;q=0.1"
	case "html":
		return "text/html;q=1.0, application/xhtml+xml;q=0.9, text/plain;q=0.8, */*;q=0.1"
	default:
		return "text/markdown;q=1.0, text/plain;q=0.8, text/html;q=0.7, */*;q=0.1"
	}
}
