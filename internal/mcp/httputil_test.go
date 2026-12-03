package mcp

import (
	"net/http"
	"testing"
)

func TestRequestClient_HasTimeoutAndOwnTransport(t *testing.T) {
	t.Parallel()
	c1 := requestClient()
	c2 := requestClient()
	if c1 == http.DefaultClient || c2 == http.DefaultClient {
		t.Fatal("requestClient must not return http.DefaultClient")
	}
	if c1 == c2 {
		t.Fatal("requestClient must not share a client across servers")
	}
	if c1.Timeout != requestTimeout {
		t.Fatalf("Timeout = %v, want %v", c1.Timeout, requestTimeout)
	}
	if c1.Transport == nil || c1.Transport == http.DefaultTransport {
		t.Fatal("requestClient must use a bounded Transport, not DefaultTransport")
	}
	if c1.Transport == c2.Transport {
		t.Fatal("requestClient must not share a Transport across servers")
	}
}

func TestStreamClient_NoRequestTimeoutAndOwnTransport(t *testing.T) {
	t.Parallel()
	c1 := streamClient()
	c2 := streamClient()
	if c1 == http.DefaultClient || c2 == http.DefaultClient {
		t.Fatal("streamClient must not return http.DefaultClient")
	}
	if c1 == c2 {
		t.Fatal("streamClient must not share a client across servers")
	}
	if c1.Timeout != 0 {
		t.Fatalf("Timeout = %v, want 0 so a live stream is not killed", c1.Timeout)
	}
	if c1.Transport == nil || c1.Transport == http.DefaultTransport {
		t.Fatal("streamClient must use a bounded Transport, not DefaultTransport")
	}
	if c1.Transport == c2.Transport {
		t.Fatal("streamClient must not share a Transport across servers")
	}
}

func TestBoundedTransport_Timeouts(t *testing.T) {
	t.Parallel()
	tr := boundedTransport()
	if tr.TLSHandshakeTimeout != tlsHandshakeTimeout {
		t.Errorf("TLSHandshakeTimeout = %v, want %v", tr.TLSHandshakeTimeout, tlsHandshakeTimeout)
	}
	if tr.ResponseHeaderTimeout != responseHeaderTimeout {
		t.Errorf("ResponseHeaderTimeout = %v, want %v", tr.ResponseHeaderTimeout, responseHeaderTimeout)
	}
	if tr.IdleConnTimeout != idleConnTimeout {
		t.Errorf("IdleConnTimeout = %v, want %v", tr.IdleConnTimeout, idleConnTimeout)
	}
	if !tr.ForceAttemptHTTP2 {
		t.Error("ForceAttemptHTTP2 = false, want true")
	}
	if tr.DialContext == nil {
		t.Error("DialContext is nil")
	}
}
