// Package logger configures the global slog logger from ulmi config.
// Call Setup once at startup; all packages then use slog.Info/Debug/Warn/Error
// directly via the package-level functions, which delegate to slog.Default().
package logger

import (
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"github.com/daniilperestoronin/ulmi/internal/config"
)

const (
	defaultMaxSizeMB  = 50
	defaultMaxAgeDays = 7
)

// Setup initialises the global slog logger from cfg.
// It returns an io.Closer that flushes and closes the log file on shutdown.
// When the log directory cannot be created or opened, Setup falls back to
// stderr logging and returns a no-op closer with a nil error — a
// misconfigured logger must never prevent the application from starting.
func Setup(cfg config.LogConfig) (io.Closer, error) {
	level := parseLevel(cfg.Level)

	dir := Dir(cfg.Dir)

	maxSizeMB := cfg.MaxSizeMB
	if maxSizeMB <= 0 {
		maxSizeMB = defaultMaxSizeMB
	}
	maxAgeDays := cfg.MaxAgeDays
	if maxAgeDays <= 0 {
		maxAgeDays = defaultMaxAgeDays
	}

	w, err := newRotatingWriter(dir, maxSizeMB, maxAgeDays)
	if err != nil {
		fmt.Fprintf(os.Stderr, "warning: logger: %v; falling back to stderr\n", err)
		opts := &slog.HandlerOptions{Level: level}
		slog.SetDefault(slog.New(ContextHandler(slog.NewTextHandler(os.Stderr, opts))))
		return nopCloser{}, nil
	}

	opts := &slog.HandlerOptions{
		Level:     level,
		AddSource: level == slog.LevelDebug, // include file:line at debug for easier tracing
	}
	slog.SetDefault(slog.New(ContextHandler(slog.NewJSONHandler(w, opts))))
	slog.Info("logger started", "dir", dir, "level", cfg.Level, "max_size_mb", maxSizeMB, "max_age_days", maxAgeDays)
	return w, nil
}

// Dir returns the log directory Setup would use. An empty configured path
// resolves to the XDG state path (or the legacy config-dir logs).
func Dir(configured string) string {
	if strings.TrimSpace(configured) == "" {
		return defaultLogDir()
	}
	return expandHome(configured)
}

// Close closes the closer returned by Setup. A nil closer is a no-op.
// Close errors are logged at warn so a failed flush is visible
// without blocking shutdown.
func Close(c io.Closer) {
	if c == nil {
		return
	}
	if err := c.Close(); err != nil {
		slog.Warn("logger close", "err", err)
	}
}

func parseLevel(s string) slog.Level {
	switch strings.ToLower(s) {
	case "debug":
		return slog.LevelDebug
	case "warn", "warning":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default: // "info" or empty
		return slog.LevelInfo
	}
}

func defaultLogDir() string {
	state := xdgStateLogDir()
	legacy := xdgLegacyConfigLogDir()
	// One-release migration: keep writing to the old config-dir logs when
	// that directory already exists and the XDG state dir does not.
	if !dirExists(state) && dirExists(legacy) {
		return legacy
	}
	return state
}

func xdgStateLogDir() string {
	if xdg := os.Getenv("XDG_STATE_HOME"); xdg != "" {
		return filepath.Join(xdg, "ulmi", "log")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".local", "state", "ulmi", "log")
}

func xdgLegacyConfigLogDir() string {
	if xdg := os.Getenv("XDG_CONFIG_HOME"); xdg != "" {
		return filepath.Join(xdg, "ulmi", "log")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".config", "ulmi", "log")
}

func dirExists(path string) bool {
	st, err := os.Stat(path)
	return err == nil && st.IsDir()
}

// nopCloser is returned when logging falls back to stderr so callers can
// always Close without treating a missing file as an error.
type nopCloser struct{}

// Close implements io.Closer.
func (nopCloser) Close() error { return nil }

func expandHome(path string) string {
	if len(path) > 1 && path[0] == '~' && os.IsPathSeparator(path[1]) {
		home, err := os.UserHomeDir()
		if err != nil {
			return path
		}
		return filepath.Join(home, path[2:])
	}
	return path
}
