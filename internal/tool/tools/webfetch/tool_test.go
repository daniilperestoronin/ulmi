package webfetch_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/daniilperestoronin/ulmi/internal/tool/tools/webfetch"
)

func TestTool_Name(t *testing.T) {
	if webfetch.New().Name() != "webfetch" {
		t.Fatal("unexpected name")
	}
}

func TestTool_DescriptionUsesEffectiveLimits(t *testing.T) {
	candidate := webfetch.New(
		webfetch.WithDefaultTimeout(7*time.Second),
		webfetch.WithMaxBytes(1234),
	)
	description := candidate.Description()
	for _, want := range []string{
		"7 seconds", "1234 bytes",
		"rejected", "no automatic upgrade", "does not return a local content cache",
	} {
		if !strings.Contains(description, want) {
			t.Fatalf("Description() missing %q: %q", want, description)
		}
	}
}

func TestTool_Run_HTMLToMarkdown(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<html><body><h1>Title</h1><p>Hello <a href="/x">link</a></p></body></html>`))
	}))
	defer srv.Close()

	tool := webfetch.New(webfetch.WithAllowPrivate(true), webfetch.WithHTTPClient(srv.Client()))
	out, err := tool.Run(context.Background(), mustJSON(t, map[string]any{
		"url":    srv.URL,
		"format": "markdown",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "# Title") {
		t.Fatalf("missing heading: %q", out)
	}
	if !strings.Contains(out, "[link](/x)") {
		t.Fatalf("missing link: %q", out)
	}
}

func TestTool_Run_TextFromHTML(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<html><body><script>x</script><p>Visible</p></body></html>`))
	}))
	defer srv.Close()

	tool := webfetch.New(webfetch.WithAllowPrivate(true), webfetch.WithHTTPClient(srv.Client()))
	out, err := tool.Run(context.Background(), mustJSON(t, map[string]any{
		"url":    srv.URL,
		"format": "text",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "Visible") {
		t.Fatalf("got %q", out)
	}
	if strings.Contains(out, "x") && strings.Contains(out, "script") {
		t.Fatalf("script leaked: %q", out)
	}
}

func TestTool_Run_SizeLimit(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		_, _ = w.Write([]byte(strings.Repeat("a", 200)))
	}))
	defer srv.Close()

	tool := webfetch.New(
		webfetch.WithAllowPrivate(true),
		webfetch.WithHTTPClient(srv.Client()),
		webfetch.WithMaxBytes(50),
	)
	_, err := tool.Run(context.Background(), mustJSON(t, map[string]any{"url": srv.URL}))
	if err == nil || !strings.Contains(err.Error(), "too large") {
		t.Fatalf("want too large error, got %v", err)
	}
}

func TestTool_Run_SSRFLoopback(t *testing.T) {
	tool := webfetch.New()
	_, err := tool.Run(context.Background(), mustJSON(t, map[string]any{
		"url": "http://127.0.0.1:9/",
	}))
	if err == nil || !strings.Contains(err.Error(), "ssrf") {
		t.Fatalf("want ssrf error, got %v", err)
	}
}

func TestTool_Run_SSRFMetadata(t *testing.T) {
	tool := webfetch.New()
	_, err := tool.Run(context.Background(), mustJSON(t, map[string]any{
		"url": "http://169.254.169.254/latest/meta-data/",
	}))
	if err == nil || !strings.Contains(err.Error(), "ssrf") {
		t.Fatalf("want ssrf error, got %v", err)
	}
}

func TestTool_Run_RejectsNonHTTP(t *testing.T) {
	tool := webfetch.New()
	_, err := tool.Run(context.Background(), mustJSON(t, map[string]any{
		"url": "ftp://example.com/x",
	}))
	if err == nil || !strings.Contains(err.Error(), "http") {
		t.Fatalf("want scheme error, got %v", err)
	}
}

func TestTool_Run_ImageContentType(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write([]byte{0x89, 0x50, 0x4e, 0x47})
	}))
	defer srv.Close()

	tool := webfetch.New(webfetch.WithAllowPrivate(true), webfetch.WithHTTPClient(srv.Client()))
	out, err := tool.Run(context.Background(), mustJSON(t, map[string]any{"url": srv.URL}))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "not inlined") {
		t.Fatalf("got %q", out)
	}
}

func mustJSON(t *testing.T, v any) json.RawMessage {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}
