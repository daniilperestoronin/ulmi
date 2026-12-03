package tui

import (
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/agent"
	"github.com/daniilperestoronin/ulmi/internal/permission"
)

// TestApp_Inventory_ClustersOnNew locks pointer-held runtime buckets after
// the Deps / SessionRuntime / Turn extract.
//
// New field — where it goes (internal/tui/AGENTS.md):
//  1. Deps — provider, registries, managers, activeGroup, promptCache
//  2. SessionRuntime — history, id, title, goal, stats, persist
//  3. Turn — stream, queue, trackers, toolExecEvents, allowed-tools restore, resume
//  4. overlayState — picker / modal visibility
//  5. bashRunState — PTY / "!" / shellMgr
//  6. permState — eval, confirm pending, question/ask bridges
//  7. sessionFocusState — Session view
//  8. chromeState — strips, toast, tasksGlobal, desktop notify
//  9. App — view / layout / keymap / leader / process lifetime
//
// 10. promptHistState — composer ↑/↓ / Ctrl+R
func TestApp_Inventory_ClustersOnNew(t *testing.T) {
	app := New(streamBufMockProvider{}, "ollama/qwen3", nil)

	if app.overlay == nil || app.bash == nil || app.perm == nil || app.turn.Stream == nil || app.focus == nil || app.chrome == nil {
		t.Fatal("view buckets must be pointer-held after New")
	}

	if app.deps == nil {
		t.Fatal("deps must be pointer-held after New")
	}

	// deps cluster (step 1, done)
	if app.deps.provider == nil {
		t.Fatal("provider (deps) must be set by New")
	}
	if app.deps.model != "ollama/qwen3" {
		t.Fatalf("model (deps) = %q", app.deps.model)
	}
	if app.deps.agentDef.Name != agent.BuildDef.Name {
		t.Fatalf("agentDef (deps) = %q, want BuildDef", app.deps.agentDef.Name)
	}
	if app.deps.activeGroup != "" {
		t.Fatal("activeGroup (deps) is empty until a group is selected")
	}

	if app.sess == nil {
		t.Fatal("sess must be pointer-held after New")
	}

	// session cluster (step 2, done)
	if app.sess.History != nil {
		t.Fatal("new session history starts empty")
	}
	if app.sess.ID != "" || app.sess.Title != "" || app.sess.Goal != "" {
		t.Fatal("session id/title/goal are assigned on first persist or /goal")
	}

	// turn cluster (step 3, done)
	if app.turn.Stream == nil {
		t.Fatal("stream (turn) must be allocated")
	}
	if app.turn.Queue.Len() != 0 {
		t.Fatal("send queue starts empty")
	}
	if app.turn.ReadTracker != nil || app.turn.CallCache != nil {
		t.Fatal("readTracker and callCache are allocated on first turn")
	}
	if app.turn.CustomAllowedToolsRestoreOn || app.turn.PendingSubagentResume != "" {
		t.Fatal("one-turn restore and resume notify start empty on Turn")
	}

	if app.perm.Pending != nil || app.perm.QuestionBridge != nil || app.perm.AskBridge != nil {
		t.Fatal("perm confirm/question/ask start unset until a turn or With*")
	}
	if app.bash.ShellMgr == nil {
		t.Fatal("shellMgr lives on bash after New")
	}
	if app.chrome.TasksGlobal || app.chrome.PendingDesktopNotify != "" {
		t.Fatal("tasksGlobal and desktop notify live on chrome and start empty")
	}
}

func TestApp_WithQuestionBridge_WritesPermBucket(t *testing.T) {
	app := New(streamBufMockProvider{}, "ollama/qwen3", nil)
	b := permission.NewQuestionBridge()
	next := applyOpt(app, WithQuestionBridge(b))
	if next.perm != app.perm {
		t.Fatal("WithQuestionBridge must not replace the perm pointer")
	}
	if next.perm.QuestionBridge != b {
		t.Fatal("WithQuestionBridge must write into perm")
	}
}

func TestApp_WithAskBridge_WritesPermBucket(t *testing.T) {
	app := New(streamBufMockProvider{}, "ollama/qwen3", nil)
	b := permission.NewAskBridge()
	next := applyOpt(app, WithAskBridge(b))
	if next.perm != app.perm {
		t.Fatal("WithAskBridge must not replace the perm pointer")
	}
	if next.perm.AskBridge != b {
		t.Fatal("WithAskBridge must write into perm")
	}
}
