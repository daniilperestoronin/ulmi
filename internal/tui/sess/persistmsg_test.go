package sess_test

import (
	"errors"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/tui/sess"
)

func TestApplyPersistMsg_LoadError(t *testing.T) {
	t.Parallel()
	ev, ok := sess.ApplyPersistMsg(sess.LoadedMsg{Err: errors.New("boom")}, 0)
	if !ok || ev.LoadErr == "" {
		t.Fatalf("ev = %+v ok=%v", ev, ok)
	}
}

func TestApplyPersistMsg_CompactFailure(t *testing.T) {
	t.Parallel()
	ev, ok := sess.ApplyPersistMsg(sess.CompactDoneMsg{Err: errors.New("nope")}, 0)
	if !ok || ev.CompactErr == "" || ev.Failures != 1 {
		t.Fatalf("ev = %+v ok=%v", ev, ok)
	}
}
