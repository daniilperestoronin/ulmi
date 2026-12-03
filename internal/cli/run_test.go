package cli_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/cli"
)

// startMockOllama creates a test Ollama server that returns a streaming response.
func startMockOllama(t *testing.T, words []string) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/tags":
			json.NewEncoder(w).Encode(map[string]interface{}{ //nolint:errcheck
				"models": []map[string]interface{}{{"name": "smollm2:135m"}},
			})
		case "/api/chat":
			w.Header().Set("Content-Type", "application/x-ndjson")
			fl, _ := w.(http.Flusher)
			for _, word := range words {
				chunk, _ := json.Marshal(map[string]interface{}{
					"model":   "smollm2:135m",
					"message": map[string]string{"role": "assistant", "content": word},
					"done":    false,
				})
				_, _ = fmt.Fprintln(w, string(chunk))
				if fl != nil {
					fl.Flush()
				}
			}
			done, _ := json.Marshal(map[string]interface{}{
				"model":             "smollm2:135m",
				"message":           map[string]string{"role": "assistant", "content": ""},
				"done":              true,
				"prompt_eval_count": 3,
				"eval_count":        7,
			})
			_, _ = fmt.Fprintln(w, string(done))
		}
	}))
}

// configWithOllamaURL writes a temp ulmi.yaml pointing to the mock server URL
// and sets ULMI_CONFIG so the loader picks it up.
func configWithOllamaURL(t *testing.T, ollamaURL string) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	cfgPath := filepath.Join(dir, "ulmi.yaml")
	content := fmt.Sprintf("providers:\n  ollama:\n    base_url: %s\nsessions:\n  path: %s\n", ollamaURL, filepath.Join(dir, "sessions.db"))
	if err := os.WriteFile(cfgPath, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ULMI_CONFIG", cfgPath)
}

func TestRunCmd_StreamOutput(t *testing.T) {
	srv := startMockOllama(t, []string{"Hello", " world"})
	defer srv.Close()
	configWithOllamaURL(t, srv.URL)

	cmd := cli.NewRootCmd()
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetArgs([]string{"--trust-project", "run", "--model", "ollama/smollm2:135m", "say hello"})

	if err := cmd.Execute(); err != nil {
		t.Fatalf("run: %v", err)
	}

	got := out.String()
	if !strings.Contains(got, "Hello") || !strings.Contains(got, "world") {
		t.Errorf("unexpected output: %q", got)
	}
}

func TestRunCmd_FormatJSON(t *testing.T) {
	singleResp, _ := json.Marshal(map[string]interface{}{
		"model":             "smollm2:135m",
		"message":           map[string]string{"role": "assistant", "content": "Hi there"},
		"done":              true,
		"prompt_eval_count": 4,
		"eval_count":        6,
	})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/tags" {
			json.NewEncoder(w).Encode(map[string]interface{}{"models": []interface{}{}}) //nolint:errcheck
			return
		}
		w.Write(singleResp) //nolint:errcheck
	}))
	defer srv.Close()
	configWithOllamaURL(t, srv.URL)

	cmd := cli.NewRootCmd()
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetArgs([]string{"--trust-project", "run", "--model", "ollama/smollm2:135m", "--format", "json", "hi"})

	if err := cmd.Execute(); err != nil {
		t.Fatalf("run --format json: %v", err)
	}

	got := out.String()
	if !strings.Contains(got, `"content"`) {
		t.Errorf("expected JSON output with 'content', got: %q", got)
	}
	if !strings.Contains(got, "Hi there") {
		t.Errorf("expected 'Hi there' in JSON output, got: %q", got)
	}
}

func TestRunCmd_NoModel_Error(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	cfgPath := filepath.Join(dir, "ulmi.yaml")
	// Use an unregistered provider to guarantee failure regardless of what is
	// locally available (empty model falls back to the builtin default).
	os.WriteFile(cfgPath, []byte("model: \"nonexistent-provider/no-such-model\"\n"), 0o600) //nolint:errcheck
	t.Setenv("ULMI_CONFIG", cfgPath)

	cmd := cli.NewRootCmd()
	cmd.SetArgs([]string{"--trust-project", "run", "hello"})

	err := cmd.Execute()
	if err == nil {
		t.Fatal("expected error when no model is set")
	}
}
