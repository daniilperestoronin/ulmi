package webfetch

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestAssertPublicURL_BlocksLoopback(t *testing.T) {
	u, err := url.Parse("http://127.0.0.1:8080/")
	if err != nil {
		t.Fatal(err)
	}
	if err := assertPublicURL(t.Context(), u); err == nil || !strings.Contains(err.Error(), "ssrf") {
		t.Fatalf("want ssrf, got %v", err)
	}
}

func TestClient_CheckRedirect_BlocksPrivate(t *testing.T) {
	private := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("secret"))
	}))
	defer private.Close()

	front := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, private.URL, http.StatusFound)
	}))
	defer front.Close()

	client := &http.Client{
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return fmt.Errorf("stopped after 5 redirects")
			}
			return assertPublicURL(req.Context(), req.URL)
		},
	}
	tool := New(WithAllowPrivate(true), WithHTTPClient(client))
	_, err := tool.Run(t.Context(), []byte(`{"url":"`+front.URL+`"}`))
	if err == nil || !strings.Contains(err.Error(), "ssrf") {
		t.Fatalf("want ssrf on redirect, got %v", err)
	}
}
