// Package websearch implements the "websearch" tool via Exa hosted MCP.
package websearch

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/daniilperestoronin/ulmi/internal/config"
	"github.com/daniilperestoronin/ulmi/internal/tool"
)

//go:embed description.md
var description string

const (
	toolName = "websearch"

	schema = `{
		"type": "object",
		"additionalProperties": false,
		"properties": {
			"query": {
				"type": "string",
				"minLength": 1,
				"description": "Search query."
			},
			"num_results": {
				"type": "integer",
				"minimum": 1,
				"maximum": 20,
				"default": 8,
				"description": "Number of results to return (default 8, max 20)."
			},
			"type": {
				"type": "string",
				"description": "Exa search type: auto, fast, or deep.",
				"enum": ["auto", "fast", "deep"],
				"default": "auto"
			},
			"livecrawl": {
				"type": "string",
				"description": "Livecrawl mode: fallback (default) or preferred.",
				"enum": ["fallback", "preferred"],
				"default": "fallback"
			}
		},
		"required": ["query"]
	}`
)

// Option configures a Tool.
type Option func(*Tool)

// WithClient overrides the Exa client (tests).
func WithClient(c *Client) Option {
	return func(t *Tool) { t.client = c }
}

// WithHTTPClient sets the HTTP client used by the default Exa client.
func WithHTTPClient(c *http.Client) Option {
	return func(t *Tool) { t.httpClient = c }
}

// Tool implements web search via Exa.
type Tool struct {
	client      *Client
	httpClient  *http.Client
	endpoint    string
	apiKey      string
	description string
}

// NewFromConfig builds a Tool from config.Web.Search.
// The API key must already be resolved onto cfg (see config.Load).
func NewFromConfig(cfg config.WebSearchConfig, opts ...Option) *Tool {
	apiKey := strings.TrimSpace(cfg.APIKey)
	base := []Option{
		func(t *Tool) {
			t.apiKey = apiKey
			t.endpoint = strings.TrimSpace(cfg.Endpoint)
		},
	}
	return New(append(base, opts...)...)
}

// New creates a websearch Tool.
func New(opts ...Option) *Tool {
	t := &Tool{}
	for _, opt := range opts {
		opt(t)
	}
	if t.client == nil {
		hc := t.httpClient
		if hc == nil {
			hc = &http.Client{Timeout: exaTimeout}
		}
		t.client = &Client{
			HTTP:     hc,
			Endpoint: t.endpoint,
			APIKey:   t.apiKey,
		}
	}
	t.description = tool.MustRenderDescription(description, map[string]string{
		"year": strconv.Itoa(time.Now().Year()),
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
	Query      string `json:"query"`
	NumResults int    `json:"num_results"`
	Type       string `json:"type"`
	Livecrawl  string `json:"livecrawl"`
}

// Run executes an Exa web search and returns markdown results.
func (t *Tool) Run(ctx context.Context, raw json.RawMessage) (string, error) {
	var p params
	if err := json.Unmarshal(raw, &p); err != nil {
		return "", fmt.Errorf("invalid params: %w", err)
	}
	p.Query = strings.TrimSpace(p.Query)
	if p.Query == "" {
		return "", fmt.Errorf("query is required")
	}
	n := p.NumResults
	if n <= 0 {
		n = 8
	}
	if n > 20 {
		n = 20
	}
	searchType := strings.ToLower(strings.TrimSpace(p.Type))
	if searchType == "" {
		searchType = "auto"
	}
	switch searchType {
	case "auto", "fast", "deep":
	default:
		return "", fmt.Errorf("type must be auto, fast, or deep")
	}
	live := strings.ToLower(strings.TrimSpace(p.Livecrawl))
	if live == "" {
		live = "fallback"
	}
	switch live {
	case "fallback", "preferred":
	default:
		return "", fmt.Errorf("livecrawl must be fallback or preferred")
	}

	reqCtx, cancel := context.WithTimeout(ctx, exaTimeout)
	defer cancel()

	out, err := t.client.Search(reqCtx, SearchArgs{
		Query:      p.Query,
		NumResults: n,
		Type:       searchType,
		Livecrawl:  live,
	})
	if err != nil {
		return "", err
	}
	return out, nil
}
