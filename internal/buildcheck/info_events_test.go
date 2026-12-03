package buildcheck_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/logger"
)

// slogInfoMsgLit matches slog.Info("msg" or slog.InfoContext(ctx, "msg".
// Canonical events must use logger.Event* constants, not these literals.
var slogInfoMsgLit = regexp.MustCompile(`slog\.Info(?:Context)?\((?:[^,\n"]+,\s*)?"([^"]+)"`)

var snakeCaseMsg = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

func TestINFO_MsgAllowlist(t *testing.T) {
	t.Parallel()
	canonical := make(map[string]struct{})
	for _, e := range logger.INFOEvents() {
		canonical[e] = struct{}{}
	}
	canonical[logger.EventLLMRetry] = struct{}{}

	root := filepath.Join(repoRoot(t), "internal")
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		for _, m := range slogInfoMsgLit.FindAllStringSubmatch(string(data), -1) {
			msg := m[1]
			if _, ok := canonical[msg]; ok {
				t.Errorf("%s: Info msg %q must use logger.Event* constant, not a string literal", rel, msg)
				continue
			}
			if snakeCaseMsg.MatchString(msg) {
				t.Errorf("%s: Info msg %q is a new event; add it to logger.INFOEvents first", rel, msg)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk internal: %v", err)
	}
}

func TestINFO_DurationMSOnLLMRoundAndToolDone(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	round, err := os.ReadFile(filepath.Join(root, "internal", "llm", "logging.go"))
	if err != nil {
		t.Fatalf("read logging.go: %v", err)
	}
	if !strings.Contains(string(round), `"duration_ms"`) || !strings.Contains(string(round), "eventLLMRound") {
		t.Fatal("llm_round must log duration_ms")
	}
	tool, err := os.ReadFile(filepath.Join(root, "internal", "tool", "registry.go"))
	if err != nil {
		t.Fatalf("read registry.go: %v", err)
	}
	if !strings.Contains(string(tool), `"duration_ms"`) || !strings.Contains(string(tool), "EventToolDone") {
		t.Fatal("tool_done must log duration_ms")
	}
}
