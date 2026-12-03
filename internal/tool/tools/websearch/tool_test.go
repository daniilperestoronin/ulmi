package websearch_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/daniilperestoronin/ulmi/internal/config"
	"github.com/daniilperestoronin/ulmi/internal/tool/tools/websearch"
)

func TestTool_Name(t *testing.T) {
	if websearch.New().Name() != "websearch" {
		t.Fatal("unexpected name")
	}
}

func TestTool_DescriptionUsesCurrentYear(t *testing.T) {
	description := websearch.New().Description()
	want := fmt.Sprintf("%d", time.Now().Year())
	if !strings.Contains(description, want) {
		t.Fatalf("Description() missing current year %q: %q", want, description)
	}
}

func TestTool_Run_JSONResponse(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method %s", r.Method)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"jsonrpc":"2.0","id":1,
			"result":{"content":[{"type":"text","text":"## Result\n- [Go](https://go.dev)"}]}
		}`))
	}))
	defer srv.Close()

	tool := websearch.NewFromConfig(config.WebSearchConfig{Endpoint: srv.URL}, websearch.WithHTTPClient(srv.Client()))
	out, err := tool.Run(context.Background(), mustJSON(t, map[string]any{"query": "golang"}))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "go.dev") {
		t.Fatalf("got %q", out)
	}
}

func TestTool_Run_SSEResponse(t *testing.T) {
	frame := `{"jsonrpc":"2.0","id":1,"result":{"content":[{"type":"text","text":"hit from sse"}]}}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("event: message\ndata: " + frame + "\n\n"))
	}))
	defer srv.Close()

	tool := websearch.NewFromConfig(config.WebSearchConfig{Endpoint: srv.URL}, websearch.WithHTTPClient(srv.Client()))
	out, err := tool.Run(context.Background(), mustJSON(t, map[string]any{"query": "x"}))
	if err != nil {
		t.Fatal(err)
	}
	if out != "hit from sse" {
		t.Fatalf("got %q", out)
	}
}

func TestTool_Run_RequiresQuery(t *testing.T) {
	tool := websearch.New()
	_, err := tool.Run(context.Background(), []byte(`{}`))
	if err == nil || !strings.Contains(err.Error(), "query") {
		t.Fatalf("got %v", err)
	}
}

func TestTool_Run_RPCError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":1,"error":{"code":-32000,"message":"boom"}}`))
	}))
	defer srv.Close()

	tool := websearch.NewFromConfig(config.WebSearchConfig{Endpoint: srv.URL}, websearch.WithHTTPClient(srv.Client()))
	_, err := tool.Run(context.Background(), mustJSON(t, map[string]any{"query": "x"}))
	if err == nil || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("got %v", err)
	}
}

func TestNewFromConfig_DoesNotReadProcessEnv(t *testing.T) {
	t.Setenv("EXA_API_KEY", "from-env")
	var gotURL string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotURL = r.URL.String()
		_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":1,"result":{"content":[{"type":"text","text":"ok"}]}}`))
	}))
	defer srv.Close()

	tool := websearch.NewFromConfig(config.WebSearchConfig{Endpoint: srv.URL}, websearch.WithHTTPClient(srv.Client()))
	if _, err := tool.Run(context.Background(), mustJSON(t, map[string]any{"query": "x"})); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(gotURL, "from-env") {
		t.Fatalf("tool read EXA_API_KEY from process env: %q", gotURL)
	}
}

func TestClient_EndpointAppendsAPIKey(t *testing.T) {
	var gotURL string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotURL = r.URL.String()
		_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":1,"result":{"content":[{"type":"text","text":"ok"}]}}`))
	}))
	defer srv.Close()

	tool := websearch.NewFromConfig(config.WebSearchConfig{
		Endpoint: srv.URL,
		APIKey:   "secret",
	}, websearch.WithHTTPClient(srv.Client()))
	_, err := tool.Run(context.Background(), mustJSON(t, map[string]any{"query": "x"}))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(gotURL, "exaApiKey=secret") {
		t.Fatalf("url missing key: %q", gotURL)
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
