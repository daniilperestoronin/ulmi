package permission_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/daniilperestoronin/ulmi/internal/config"
	"github.com/daniilperestoronin/ulmi/internal/permission"
)

func TestAskBridge_AskAndReply(t *testing.T) {
	b := permission.NewAskBridge()
	defer b.Close()

	done := make(chan bool, 1)
	go func() {
		done <- b.Ask(context.Background(), "job-1", "explore", "bash", "ls")
	}()

	select {
	case req := <-b.Requests():
		if req.Agent != "explore" || req.ToolName != "bash" {
			t.Fatalf("unexpected ask: %+v", req)
		}
		req.Reply(true)
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for ask")
	}

	select {
	case allow := <-done:
		if !allow {
			t.Fatal("expected allow=true")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for Ask return")
	}
}

func TestAskBridge_ContextCancelDenies(t *testing.T) {
	t.Parallel()
	b := permission.NewAskBridge()
	defer b.Close()

	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if b.Ask(ctx, "j", "a", "bash", "x") {
		t.Fatal("cancelled ctx should deny")
	}
}

func TestAskBridge_NilContextDenies(t *testing.T) {
	t.Parallel()
	b := permission.NewAskBridge()
	defer b.Close()

	var ctx context.Context
	if b.Ask(ctx, "j", "a", "bash", "x") {
		t.Fatal("nil ctx should deny")
	}
}

func TestNewSubagentChecker_AskRoutesViaBridge(t *testing.T) {
	eval := permission.New(config.PermissionsConfig{Bash: "ask"}, nil)
	b := permission.NewAskBridge()
	defer b.Close()
	check := permission.NewSubagentChecker(permission.CheckerConfig{Eval: eval, Bridge: b})

	done := make(chan bool, 1)
	go func() {
		ctx := permission.WithJobMeta(context.Background(), "jid", "implementer")
		done <- check(ctx, "bash", json.RawMessage(`{"command":"echo hi"}`))
	}()

	select {
	case req := <-b.Requests():
		if req.Agent != "implementer" || req.JobID != "jid" {
			t.Fatalf("meta missing: %+v", req)
		}
		req.Reply(false)
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for ask")
	}

	select {
	case allow := <-done:
		if allow {
			t.Fatal("expected deny")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for checker")
	}
}

func TestNewSubagentChecker_AllowBypassesBridge(t *testing.T) {
	eval := permission.New(config.PermissionsConfig{Bash: "allow"}, nil)
	check := permission.NewSubagentChecker(permission.CheckerConfig{Eval: eval, Bridge: nil})
	if !check(context.Background(), "bash", json.RawMessage(`{"command":"echo"}`)) {
		t.Fatal("allow should pass without bridge")
	}
}
