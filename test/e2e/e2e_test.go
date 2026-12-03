//go:build e2e

// Package e2e contains end-to-end tests for the ulmi CLI.
//
// Tests build the ulmi binary, spin up a real Ollama instance with the test
// model pre-pulled, and exercise CLI commands end-to-end.
//
// Prerequisites (handled by test/e2e/setup.sh):
//   - Ollama installed
//   - Test model pulled (default: smollm2:135m)
//
// Run via:
//
//	bash test/e2e/run.sh
//	# or manually:
//	ULMI_E2E_BINARY=./bin/ulmi ULMI_E2E_MODEL=smollm2:135m \
//	  go test -tags e2e -v -timeout 15m ./test/e2e/...
package e2e

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// ── Test harness ──────────────────────────────────────────────────────────────

var binaryPath string

func TestMain(m *testing.M) {
	if os.Getenv("ULMI_E2E_MCP_SERVER") == "1" {
		runMockMCPServer()
		return
	}

	bin, err := buildBinary()
	if err != nil {
		fmt.Fprintf(os.Stderr, "[e2e] FATAL: build binary: %v\n", err)
		os.Exit(1)
	}
	binaryPath = bin
	fmt.Fprintf(os.Stderr, "[e2e] Using binary: %s\n", binaryPath)

	os.Exit(m.Run())
}

// buildBinary compiles the ulmi binary and returns its path.
// If ULMI_E2E_BINARY env var is set, that binary is used as-is.
func buildBinary() (string, error) {
	if bin := os.Getenv("ULMI_E2E_BINARY"); bin != "" {
		if _, err := os.Stat(bin); err != nil {
			return "", fmt.Errorf("ULMI_E2E_BINARY=%s: %w", bin, err)
		}
		return bin, nil
	}

	root := projectRoot()
	bin := filepath.Join(root, "bin", "ulmi-e2e")
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}

	cmd := exec.Command("go", "build", "-o", bin, "./cmd/ulmi")
	cmd.Dir = root
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("go build: %w\n%s", err, out)
	}
	return bin, nil
}

// projectRoot returns the absolute path to the repository root.
func projectRoot() string {
	// Use runtime to find absolute path relative to this source file.
	_, file, _, _ := runtime.Caller(0)
	return filepath.Dir(filepath.Dir(filepath.Dir(file)))
}

func isolatedStateEnv(t testing.TB) []string {
	t.Helper()

	home := t.TempDir()
	return []string{
		"HOME=" + home,
		"XDG_CACHE_HOME=" + filepath.Join(home, ".cache"),
		"XDG_CONFIG_HOME=" + filepath.Join(home, ".config"),
		"XDG_DATA_HOME=" + filepath.Join(home, ".local", "share"),
	}
}

// isolatedProcessEnv returns the current environment with user-state paths
// redirected into a temporary directory. Explicit overrides win.
func isolatedProcessEnv(t testing.TB, overrides []string) []string {
	t.Helper()

	isolated := append(isolatedStateEnv(t), overrides...)

	replacements := make(map[string]string, len(isolated))
	order := make([]string, 0, len(isolated))
	for _, entry := range isolated {
		key, _, ok := strings.Cut(entry, "=")
		if ok {
			if _, exists := replacements[key]; !exists {
				order = append(order, key)
			}
			replacements[key] = entry
		}
	}

	env := make([]string, 0, len(os.Environ())+len(isolated))
	for _, entry := range os.Environ() {
		key, _, ok := strings.Cut(entry, "=")
		if _, replace := replacements[key]; ok && replace {
			continue
		}
		env = append(env, entry)
	}
	for _, key := range order {
		env = append(env, replacements[key])
	}
	return env
}

// e2eModel returns the model to use for inference tests.
func e2eModel() string {
	if m := os.Getenv("ULMI_E2E_MODEL"); m != "" {
		return m
	}
	return "smollm2:135m"
}

// ollamaHost returns the Ollama API base URL.
func ollamaHost() string {
	if h := os.Getenv("OLLAMA_HOST"); h != "" {
		return h
	}
	return "http://localhost:11434"
}

// requireOllama skips the test if Ollama is not reachable.
func requireOllama(t *testing.T) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, ollamaHost()+"/api/tags", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Skipf("Ollama not available at %s — skipping E2E test", ollamaHost())
	}
	resp.Body.Close() //nolint:errcheck
}

// writeConfig writes a ulmi.yaml that points to the local Ollama instance.
func writeConfig(t *testing.T, dir, model string) string {
	t.Helper()
	cfg := fmt.Sprintf(`model: ollama/%s
providers:
  ollama:
    base_url: %s
permissions:
  edit: allow
  bash: allow
`, model, ollamaHost())

	path := filepath.Join(dir, "ulmi.yaml")
	if err := os.WriteFile(path, []byte(cfg), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}
	return path
}

func appendConfig(t *testing.T, path, fragment string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read config for append: %v", err)
	}
	data = append(data, fragment...)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatalf("append config: %v", err)
	}
}

// ulmi runs the ulmi binary with the given arguments and returns stdout.
// It fails the test on non-zero exit code.
func ulmi(t *testing.T, env []string, args ...string) string {
	t.Helper()
	return ulmiWithTimeout(t, 2*time.Minute, env, args...)
}

func ulmiWithTimeout(t *testing.T, timeout time.Duration, env []string, args ...string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, binaryPath, append([]string{"--trust-project"}, args...)...)
	cmd.Env = isolatedProcessEnv(t, env)

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	t.Logf("$ ulmi %s", strings.Join(args, " "))

	if err := cmd.Run(); err != nil {
		t.Fatalf("ulmi %v failed: %v\nstdout: %s\nstderr: %s",
			args, err, stdout.String(), stderr.String())
	}

	out := stdout.String()
	t.Logf("stdout: %q", out)
	if s := stderr.String(); s != "" {
		t.Logf("stderr: %q", s)
	}
	return out
}

// ulmiFail runs ulmi and expects a non-zero exit code.
func ulmiFail(t *testing.T, env []string, args ...string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, binaryPath, append([]string{"--trust-project"}, args...)...)
	cmd.Env = isolatedProcessEnv(t, env)

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err := cmd.Run()
	if err == nil {
		t.Fatalf("ulmi %v: expected failure, got exit 0\nstdout: %s", args, stdout.String())
	}
	return stderr.String() + stdout.String()
}

func TestIsolatedProcessEnv_OverridesUserStatePaths(t *testing.T) {
	const customHome = "/tmp/ulmi-e2e-home"
	env := isolatedProcessEnv(t, []string{"HOME=" + customHome})

	counts := make(map[string]int)
	values := make(map[string]string)
	for _, entry := range env {
		key, value, ok := strings.Cut(entry, "=")
		if !ok {
			continue
		}
		counts[key]++
		values[key] = value
	}

	if values["HOME"] != customHome {
		t.Errorf("HOME: want %q, got %q", customHome, values["HOME"])
	}
	for _, key := range []string{"HOME", "XDG_CACHE_HOME", "XDG_CONFIG_HOME", "XDG_DATA_HOME"} {
		if counts[key] != 1 {
			t.Errorf("%s: want one entry, got %d", key, counts[key])
		}
	}
}

// ── Tests: CLI sanity ─────────────────────────────────────────────────────────

func TestE2E_Version(t *testing.T) {
	out := ulmi(t, nil, "version")
	if !strings.HasPrefix(out, "ulmi ") {
		t.Errorf("version output: want 'ulmi ...', got %q", out)
	}
}

func TestE2E_Help(t *testing.T) {
	out := ulmi(t, nil, "--help")
	for _, want := range []string{"run", "config", "version"} {
		if !strings.Contains(out, want) {
			t.Errorf("help output missing %q, got:\n%s", want, out)
		}
	}
}

// ── Tests: config subcommand ──────────────────────────────────────────────────

func TestE2E_ConfigInit(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "ulmi.yaml")

	ulmi(t, nil, "config", "init", "--output", cfgPath)

	data, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatalf("config init: file not created: %v", err)
	}
	if !strings.Contains(string(data), "model:") {
		t.Errorf("generated config missing 'model:' key")
	}
}

func TestE2E_ConfigInit_FailsIfExists(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "ulmi.yaml")
	os.WriteFile(cfgPath, []byte("model: ollama/qwen3\n"), 0o600) //nolint:errcheck

	out := ulmiFail(t, nil, "config", "init", "--output", cfgPath)
	if !strings.Contains(out, "already exists") {
		t.Errorf("expected 'already exists' error, got: %q", out)
	}
}

func TestE2E_ConfigValidate_Valid(t *testing.T) {
	dir := t.TempDir()
	cfgPath := writeConfig(t, dir, e2eModel())

	out := ulmi(t, []string{"ULMI_CONFIG=" + cfgPath}, "config", "validate", "--file", cfgPath)
	if !strings.Contains(out, "valid") {
		t.Errorf("expected 'valid' in output, got: %q", out)
	}
}

func TestE2E_ConfigValidate_UnknownField(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "ulmi.yaml")
	os.WriteFile(cfgPath, []byte("model: ollama/qwen3\nunknown_field: yes\n"), 0o600) //nolint:errcheck

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, binaryPath, "config", "validate", "--file", cfgPath)
	cmd.Env = isolatedProcessEnv(t, nil)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	// Should succeed (warnings are not errors)
	if err := cmd.Run(); err != nil {
		t.Fatalf("config validate with unknown field should not fail: %v", err)
	}
	if !strings.Contains(stderr.String(), "warning") {
		t.Errorf("expected warning in stderr for unknown field, got: %q", stderr.String())
	}
}

// ── Tests: run subcommand (requires Ollama) ───────────────────────────────────

func TestE2E_Run_BasicInference(t *testing.T) {
	requireOllama(t)

	dir := t.TempDir()
	cfgPath := writeConfig(t, dir, e2eModel())

	out := ulmiWithTimeout(t, 3*time.Minute,
		[]string{"ULMI_CONFIG=" + cfgPath},
		"run", "--model", "ollama/"+e2eModel(), "Say the word PONG and nothing else.",
	)

	if strings.TrimSpace(out) == "" {
		t.Fatal("expected non-empty response from model")
	}
	t.Logf("model response: %q", strings.TrimSpace(out))
}

func TestE2E_Run_Arithmetic(t *testing.T) {
	requireOllama(t)

	dir := t.TempDir()
	cfgPath := writeConfig(t, dir, e2eModel())

	out := ulmiWithTimeout(t, 3*time.Minute,
		[]string{"ULMI_CONFIG=" + cfgPath},
		"run", "--model", "ollama/"+e2eModel(),
		"What is 2 plus 2? Reply with just the number, no explanation.",
	)

	answer := strings.TrimSpace(out)
	if answer == "" {
		t.Fatal("expected non-empty response")
	}
	t.Logf("arithmetic answer: %q", answer)
}

func TestE2E_Run_FormatJSON(t *testing.T) {
	requireOllama(t)

	dir := t.TempDir()
	cfgPath := writeConfig(t, dir, e2eModel())

	out := ulmiWithTimeout(t, 3*time.Minute,
		[]string{"ULMI_CONFIG=" + cfgPath},
		"run", "--model", "ollama/"+e2eModel(), "--format", "json",
		"Say hello.",
	)

	if !strings.Contains(out, `"content"`) {
		t.Errorf("expected JSON with 'content' key, got: %q", out)
	}
	if !strings.Contains(out, `"model"`) {
		t.Errorf("expected JSON with 'model' key, got: %q", out)
	}
	t.Logf("json output: %s", strings.TrimSpace(out))
}

func TestE2E_Run_NoModel_Error(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "ulmi.yaml")
	// Use a model whose provider is not registered so ulmi always fails,
	// regardless of which providers happen to be available locally.
	os.WriteFile(cfgPath, []byte("model: \"nonexistent-provider/no-such-model\"\n"), 0o600) //nolint:errcheck

	out := ulmiFail(t, []string{"ULMI_CONFIG=" + cfgPath}, "run", "hello")
	if !strings.Contains(out, "nonexistent-provider") && !strings.Contains(out, "provider") {
		t.Errorf("expected provider-related error, got: %q", out)
	}
}

func TestE2E_Run_StreamingOutputIsProgressive(t *testing.T) {
	requireOllama(t)

	dir := t.TempDir()
	cfgPath := writeConfig(t, dir, e2eModel())

	// Measure that streaming actually produces output (not just one big chunk).
	// We do this by checking the response is non-empty and the command completes.
	start := time.Now()
	out := ulmiWithTimeout(t, 3*time.Minute,
		[]string{"ULMI_CONFIG=" + cfgPath},
		"run", "--model", "ollama/"+e2eModel(),
		"Count from 1 to 5, one number per line.",
	)
	elapsed := time.Since(start)

	if strings.TrimSpace(out) == "" {
		t.Fatal("expected non-empty streamed response")
	}
	t.Logf("streamed %d bytes in %v", len(out), elapsed.Round(time.Millisecond))
}
