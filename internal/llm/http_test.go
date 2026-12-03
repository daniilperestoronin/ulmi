package llm_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/llm"
)

func TestCloseBody_Nil(t *testing.T) {
	t.Parallel()
	llm.CloseBody(nil)
}

func TestDoOK_SuccessAndStatusErrors(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name   string
		status int
		body   string
		wantOK bool
		substr string
	}{
		{name: "ok", status: http.StatusOK, body: `{"ok":true}`, wantOK: true},
		{name: "unauthorized", status: http.StatusUnauthorized, body: " no key \n", substr: "HTTP 401: no key"},
		{name: "rate limited", status: http.StatusTooManyRequests, body: "slow down", substr: "HTTP 429: slow down"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tc.status)
				_, _ = io.WriteString(w, tc.body)
			}))
			t.Cleanup(srv.Close)

			req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, srv.URL, nil)
			if err != nil {
				t.Fatalf("new request: %v", err)
			}
			resp, err := llm.DoOK(srv.Client(), req, "testprov")
			if tc.wantOK {
				if err != nil {
					t.Fatalf("DoOK: %v", err)
				}
				defer func() { _ = resp.Body.Close() }()
				got, _ := io.ReadAll(resp.Body)
				if string(got) != tc.body {
					t.Errorf("body: got %q", got)
				}
				return
			}
			if resp != nil {
				t.Error("expected nil response on error")
			}
			if err == nil {
				t.Fatal("expected error")
			}
			if !strings.Contains(err.Error(), "testprov") {
				t.Errorf("error missing provider: %v", err)
			}
			if !strings.Contains(err.Error(), tc.substr) {
				t.Errorf("error %q, want substring %q", err, tc.substr)
			}
			var statusErr *llm.HTTPStatusError
			if !errors.As(err, &statusErr) {
				t.Fatalf("error type %T, want *llm.HTTPStatusError", err)
			}
			if statusErr.Code != tc.status {
				t.Errorf("Code = %d, want %d", statusErr.Code, tc.status)
			}
		})
	}
}

func TestDoOK_NilClient(t *testing.T) {
	t.Parallel()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://example.com", nil)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	_, err = llm.DoOK(nil, req, "openai")
	if err == nil || !strings.Contains(err.Error(), "nil http client") {
		t.Fatalf("got %v, want nil http client", err)
	}
}

func TestDoOK_WrapsTransportError(t *testing.T) {
	t.Parallel()
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "http://127.0.0.1:1", nil)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	_, err = llm.DoOK(&http.Client{}, req, "ollama")
	if err == nil {
		t.Fatal("expected transport error")
	}
	if !strings.HasPrefix(err.Error(), "ollama: ") {
		t.Errorf("error = %v, want ollama: prefix", err)
	}
	if errors.Is(err, context.Canceled) {
		t.Error("unexpected cancel")
	}
}

func TestPostJSON_SetsHeadersAndPostsBody(t *testing.T) {
	t.Parallel()
	var (
		gotMethod string
		gotCT     string
		gotAuth   string
		gotBeta   string
		gotBody   string
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotCT = r.Header.Get("Content-Type")
		gotAuth = r.Header.Get("Authorization")
		gotBeta = r.Header.Get("anthropic-beta")
		b, _ := io.ReadAll(r.Body)
		gotBody = string(b)
		_, _ = io.WriteString(w, `{}`)
	}))
	t.Cleanup(srv.Close)

	resp, err := llm.PostJSON(context.Background(), srv.Client(), srv.URL, []byte(`{"n":1}`), map[string]string{
		"Authorization":  "Bearer sk",
		"anthropic-beta": "",
	}, "openai")
	if err != nil {
		t.Fatalf("PostJSON: %v", err)
	}
	_ = resp.Body.Close()

	if gotMethod != http.MethodPost {
		t.Errorf("method: got %s", gotMethod)
	}
	if gotCT != "application/json" {
		t.Errorf("Content-Type: got %q", gotCT)
	}
	if gotAuth != "Bearer sk" {
		t.Errorf("Authorization: got %q", gotAuth)
	}
	if gotBeta != "" {
		t.Errorf("empty header should be skipped, got %q", gotBeta)
	}
	if gotBody != `{"n":1}` {
		t.Errorf("body: got %q", gotBody)
	}
}

func TestPostJSON_InvalidURL(t *testing.T) {
	t.Parallel()
	_, err := llm.PostJSON(context.Background(), nil, "://bad", nil, nil, "gemini")
	if err == nil || !strings.Contains(err.Error(), "gemini: build request") {
		t.Fatalf("got %v", err)
	}
}

func TestSSEDataPayload(t *testing.T) {
	t.Parallel()
	cases := []struct {
		line   string
		want   string
		wantOK bool
	}{
		{line: "data: {\"a\":1}", want: `{"a":1}`, wantOK: true},
		{line: "data: [DONE]", want: llm.SSEDone, wantOK: true},
		{line: "event: message_stop", wantOK: false},
		{line: "", wantOK: false},
		{line: ": comment", wantOK: false},
		{line: "data:", wantOK: false},
	}
	for _, tc := range cases {
		t.Run(tc.line, func(t *testing.T) {
			t.Parallel()
			got, ok := llm.SSEDataPayload(tc.line)
			if ok != tc.wantOK {
				t.Fatalf("ok=%v, want %v", ok, tc.wantOK)
			}
			if got != tc.want {
				t.Fatalf("payload=%q, want %q", got, tc.want)
			}
		})
	}
}

func TestSSEEventName(t *testing.T) {
	t.Parallel()
	name, ok := llm.SSEEventName("event: message_start")
	if !ok || name != "message_start" {
		t.Fatalf("got %q ok=%v", name, ok)
	}
	if _, ok := llm.SSEEventName("data: x"); ok {
		t.Fatal("data line must not parse as event")
	}
}
