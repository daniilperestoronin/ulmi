package mcp

import (
	"net"
	"net/http"
	"time"
)

// HTTP client profiles for MCP transports. Each constructor calls
// requestClient or streamClient so servers do not share a Client or
// Transport (connection pool and lifetime stay per server).
const (
	requestTimeout        = 5 * time.Minute
	dialTimeout           = 30 * time.Second
	tlsHandshakeTimeout   = 10 * time.Second
	responseHeaderTimeout = 30 * time.Second
	idleConnTimeout       = 90 * time.Second
)

// ClientOption configures HTTP-backed MCP clients (HTTP, SSE, streamable).
type ClientOption func(*clientOptions)

type clientOptions struct {
	http *http.Client
}

// WithHTTPClient overrides the HTTP client used by HTTP, SSE, and streamable
// transports. Tests inject httptest clients so they do not wait on the
// production timeout clock. A nil client is ignored.
func WithHTTPClient(c *http.Client) ClientOption {
	return func(o *clientOptions) {
		if c != nil {
			o.http = c
		}
	}
}

func applyClientOptions(opts []ClientOption) clientOptions {
	var o clientOptions
	for _, opt := range opts {
		if opt != nil {
			opt(&o)
		}
	}
	return o
}

// requestClient is for request/response HTTP (plain POST). Timeout covers
// the whole exchange, matching openai.Provider.
func requestClient() *http.Client {
	return &http.Client{
		Timeout:   requestTimeout,
		Transport: boundedTransport(),
	}
}

// streamClient is for SSE and streamable HTTP. Timeout stays 0 so a live
// response body is not killed; dial/TLS/headers are still bounded.
func streamClient() *http.Client {
	return &http.Client{
		Timeout:   0,
		Transport: boundedTransport(),
	}
}

func boundedTransport() *http.Transport {
	return &http.Transport{
		Proxy: http.ProxyFromEnvironment,
		DialContext: (&net.Dialer{
			Timeout: dialTimeout,
		}).DialContext,
		ForceAttemptHTTP2:     true,
		TLSHandshakeTimeout:   tlsHandshakeTimeout,
		ResponseHeaderTimeout: responseHeaderTimeout,
		IdleConnTimeout:       idleConnTimeout,
	}
}
