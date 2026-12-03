package logger_test

import (
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/config"
	"github.com/daniilperestoronin/ulmi/internal/logger"
)

func restoreDefaultLogger(t *testing.T) {
	t.Helper()
	prev := slog.Default()
	t.Cleanup(func() { slog.SetDefault(prev) })
}

func TestSetup_UsesConfigDir(t *testing.T) {
	restoreDefaultLogger(t)
	dir := t.TempDir()
	closer, err := logger.Setup(config.LogConfig{Dir: dir, Level: "info"})
	if err != nil {
		t.Fatalf("Setup: %v", err)
	}
	if closer == nil {
		t.Fatal("expected file closer, got stderr fallback")
	}
	if err := closer.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	matches, err := filepath.Glob(filepath.Join(dir, "ulmi-*.log"))
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) != 1 {
		t.Fatalf("log files = %v, want one daily file", matches)
	}
	data, err := os.ReadFile(matches[0])
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "logger started") {
		t.Errorf("log missing startup line: %s", data)
	}
}

func TestDir_EmptyUsesXDGState(t *testing.T) {
	state := t.TempDir()
	t.Setenv("XDG_STATE_HOME", state)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	got := logger.Dir("")
	want := filepath.Join(state, "ulmi", "log")
	if got != want {
		t.Fatalf("Dir(\"\") = %q, want %q", got, want)
	}
}

func TestSetup_FallbackWhenDirUnusable(t *testing.T) {
	restoreDefaultLogger(t)
	blocked := filepath.Join(t.TempDir(), "not-a-dir")
	if err := os.WriteFile(blocked, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	closer, err := logger.Setup(config.LogConfig{Dir: blocked})
	if err != nil {
		t.Fatalf("Setup: %v", err)
	}
	if closer == nil {
		t.Fatal("expected no-op closer on stderr fallback")
	}
	if err := closer.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
}

func TestSetup_ExpandHomeDir(t *testing.T) {
	for _, path := range []string{"~/ulmi-test-log", filepath.Join("~", "ulmi-test-log")} {
		t.Run(path, func(t *testing.T) {
			restoreDefaultLogger(t)
			home := t.TempDir()
			t.Setenv("HOME", home)
			t.Setenv("USERPROFILE", home)
			t.Setenv("XDG_CONFIG_HOME", "")

			closer, err := logger.Setup(config.LogConfig{Dir: path})
			if err != nil {
				t.Fatalf("Setup: %v", err)
			}
			if closer == nil {
				t.Fatal("expected file closer")
			}
			if err := closer.Close(); err != nil {
				t.Fatalf("Close: %v", err)
			}
			matches, err := filepath.Glob(filepath.Join(home, "ulmi-test-log", "ulmi-*.log"))
			if err != nil {
				t.Fatal(err)
			}
			if len(matches) != 1 {
				t.Fatalf("expanded home log files = %v", matches)
			}
		})
	}
}

type failCloser struct{ err error }

func (c failCloser) Close() error { return c.err }

func TestClose_NilIsNoOp(t *testing.T) {
	t.Parallel()
	logger.Close(nil)
}

func TestSetup_DefaultUsesXDGState(t *testing.T) {
	restoreDefaultLogger(t)
	state := t.TempDir()
	t.Setenv("XDG_STATE_HOME", state)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("HOME", t.TempDir())

	closer, err := logger.Setup(config.LogConfig{Level: "info"})
	if err != nil {
		t.Fatalf("Setup: %v", err)
	}
	if closer == nil {
		t.Fatal("expected file closer")
	}
	if err := closer.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	matches, err := filepath.Glob(filepath.Join(state, "ulmi", "log", "ulmi-*.log"))
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) != 1 {
		t.Fatalf("state log files = %v", matches)
	}
}

func TestSetup_LegacyConfigDirWhenStateMissing(t *testing.T) {
	restoreDefaultLogger(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_STATE_HOME", "")
	t.Setenv("XDG_CONFIG_HOME", "")
	legacy := filepath.Join(home, ".config", "ulmi", "log")
	if err := os.MkdirAll(legacy, 0o750); err != nil {
		t.Fatal(err)
	}

	closer, err := logger.Setup(config.LogConfig{Level: "info"})
	if err != nil {
		t.Fatalf("Setup: %v", err)
	}
	if closer == nil {
		t.Fatal("expected file closer")
	}
	if err := closer.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	matches, err := filepath.Glob(filepath.Join(legacy, "ulmi-*.log"))
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) != 1 {
		t.Fatalf("legacy log files = %v", matches)
	}
}

func TestClose_LogsWarnOnError(t *testing.T) {
	restoreDefaultLogger(t)
	var buf strings.Builder
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, nil)))
	logger.Close(failCloser{err: os.ErrPermission})
	if !strings.Contains(buf.String(), "logger close") || !strings.Contains(buf.String(), "permission denied") {
		t.Errorf("close warn = %q", buf.String())
	}
}

func TestSetup_MissingHomePreservesRelativePath(t *testing.T) {
	restoreDefaultLogger(t)
	dir := t.TempDir()
	t.Chdir(dir)
	t.Setenv("HOME", "")
	t.Setenv("USERPROFILE", "")
	path := filepath.Join("~", "logs")
	closer, err := logger.Setup(config.LogConfig{Dir: path})
	if err != nil {
		t.Fatal(err)
	}
	if err := closer.Close(); err != nil {
		t.Fatal(err)
	}
	matches, err := filepath.Glob(filepath.Join(dir, path, "ulmi-*.log"))
	if err != nil || len(matches) != 1 {
		t.Fatalf("unexpanded log path = %v, err = %v", matches, err)
	}
}
