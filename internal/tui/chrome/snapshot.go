package chrome

import "github.com/daniilperestoronin/ulmi/internal/snapshot"

// SnapshotBind is a rebind of the per-session snapshot journal.
type SnapshotBind struct {
	SID  string
	Mgr  *snapshot.Manager
	Out  Outcome
	Skip bool
}

// RebindSnapshot opens or rebinds the journal when the session id changes.
// A nil opener leaves undo disabled. Open failures toast and leave Mgr nil;
// SID is still recorded so callers do not retry every tool call.
func RebindSnapshot(open snapshot.OpenFunc, currentSID, sessID, dir string, current *snapshot.Manager) SnapshotBind {
	if open == nil {
		return SnapshotBind{SID: currentSID, Mgr: current, Skip: true}
	}
	sid := SnapshotSID(sessID)
	if currentSID == sid {
		return SnapshotBind{SID: sid, Mgr: current, Skip: true}
	}
	if current != nil {
		_ = current.Close() // rebind on session id change
	}
	mgr, err := open(sid, dir)
	if err != nil {
		return SnapshotBind{SID: sid, Out: SnapshotError(err)}
	}
	return SnapshotBind{SID: sid, Mgr: mgr}
}

// DiscardMgr closes a snapshot journal for /new.
func DiscardMgr(mgr *snapshot.Manager) {
	if mgr != nil {
		_ = mgr.Close() // /new discards the previous session journal
	}
}

// Undo is chrome for /undo or /redo. A nil manager paints UndoUnavailable.
func Undo(mgr *snapshot.Manager, redo bool) Outcome {
	if mgr == nil {
		return Outcome{ChatNotice: UndoUnavailable}
	}
	return Outcome{Cmd: UndoCmd(mgr, redo)}
}
