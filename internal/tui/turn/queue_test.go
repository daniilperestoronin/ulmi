package turn

import "testing"

func TestQueue_EnqueueDequeue(t *testing.T) {
	t.Parallel()
	var q Queue
	if !q.Enqueue("hello") {
		t.Fatal("enqueue failed")
	}
	if q.Len() != 1 {
		t.Fatalf("len = %d", q.Len())
	}
	got, ok := q.Dequeue()
	if !ok || got != "hello" {
		t.Fatalf("dequeue = %q, %v", got, ok)
	}
}

func TestQueue_MaxCapacity(t *testing.T) {
	t.Parallel()
	var q Queue
	for i := range MaxSendQueue + 1 {
		if !q.Enqueue("msg") && i < MaxSendQueue {
			t.Fatalf("enqueue %d failed unexpectedly", i)
		}
	}
	if q.Len() != MaxSendQueue {
		t.Fatalf("len = %d, want %d", q.Len(), MaxSendQueue)
	}
}

func TestQueue_PopLastAndRemoveAt(t *testing.T) {
	t.Parallel()
	var q Queue
	if !q.Enqueue("a") || !q.Enqueue("b") || !q.Enqueue("c") {
		t.Fatal("enqueue failed")
	}
	got, ok := q.PopLast()
	if !ok || got != "c" {
		t.Fatalf("popLast = %q, %v", got, ok)
	}
	got, ok = q.RemoveAt(0)
	if !ok || got != "a" {
		t.Fatalf("removeAt = %q, %v", got, ok)
	}
	if q.Len() != 1 || q.Items[0].Text != "b" {
		t.Fatalf("remaining = %#v", q.Items)
	}
}

func TestQueue_EditKeepsSlotAndBlocksDequeue(t *testing.T) {
	t.Parallel()
	var q Queue
	if !q.Enqueue("a") || !q.Enqueue("b") || !q.Enqueue("c") {
		t.Fatal("enqueue failed")
	}
	got, ok := q.BeginEditAt(1)
	if !ok || got != "b" {
		t.Fatalf("beginEditAt = %q, %v", got, ok)
	}
	if q.Len() != 3 {
		t.Fatalf("slot should stay, len=%d", q.Len())
	}
	idx, editing := q.EditSlot()
	if !editing || idx != 1 {
		t.Fatalf("editSlot = %d, %v", idx, editing)
	}
	if _, ok := q.Dequeue(); ok {
		t.Fatal("dequeue must fail while editing")
	}
	if !q.CommitEdit("b2") {
		t.Fatal("commitEdit failed")
	}
	if q.IsEditing() {
		t.Fatal("editing should end")
	}
	if q.Len() != 3 || q.Items[0].Text != "a" || q.Items[1].Text != "b2" || q.Items[2].Text != "c" {
		t.Fatalf("after commit = %#v", q.Items)
	}
}

func TestQueue_CancelEditKeepsOriginal(t *testing.T) {
	t.Parallel()
	var q Queue
	_ = q.Enqueue("a")
	_ = q.Enqueue("b")
	_, _ = q.BeginEditAt(0)
	if q.Len() != 2 {
		t.Fatalf("slot should stay while editing, len=%d", q.Len())
	}
	q.CancelEdit()
	if q.IsEditing() || q.Len() != 2 || q.Items[0].Text != "a" {
		t.Fatalf("cancel = editing=%v items=%#v", q.Editing, q.Items)
	}
}

func TestQueue_OccupiedUnchangedWhileEditing(t *testing.T) {
	t.Parallel()
	var q Queue
	for range MaxSendQueue {
		if !q.Enqueue("x") {
			t.Fatal("enqueue failed")
		}
	}
	_, ok := q.BeginEditAt(0)
	if !ok {
		t.Fatal("beginEditAt failed")
	}
	if q.Occupied() != MaxSendQueue {
		t.Fatalf("occupied = %d, want %d", q.Occupied(), MaxSendQueue)
	}
	if q.Enqueue("overflow") {
		t.Fatal("enqueue should fail when queue is at capacity")
	}
}

func TestQueue_RemoveEditingSlotClearsSession(t *testing.T) {
	t.Parallel()
	var q Queue
	_ = q.Enqueue("a")
	_ = q.Enqueue("b")
	_, _ = q.BeginEditAt(1)
	if _, ok := q.RemoveAt(1); !ok {
		t.Fatal("removeAt failed")
	}
	if q.IsEditing() {
		t.Fatal("removing edit slot should end editing")
	}
	if q.Len() != 1 || q.Items[0].Text != "a" {
		t.Fatalf("remaining = %#v", q.Items)
	}
}

func TestQueue_BeginEditOrphan(t *testing.T) {
	t.Parallel()
	var q Queue
	if !q.BeginEditOrphan("stale") {
		t.Fatal("orphan edit failed")
	}
	if q.Len() != 1 || !q.IsEditing() || q.Items[0].Text != "stale" {
		t.Fatalf("orphan = %#v editing=%v", q.Items, q.IsEditing())
	}
	if q.BeginEditOrphan("") {
		t.Fatal("empty orphan must fail")
	}
}

func TestQueue_SnapshotAndBeginEditLast(t *testing.T) {
	t.Parallel()
	var q Queue
	if q.Snapshot() != nil {
		t.Fatal("empty snapshot should be nil")
	}
	_ = q.Enqueue("a")
	_ = q.Enqueue("b")
	snap := q.Snapshot()
	if len(snap) != 2 || snap[1].Text != "b" {
		t.Fatalf("snapshot = %#v", snap)
	}
	got, ok := q.BeginEditLast()
	if !ok || got != "b" {
		t.Fatalf("BeginEditLast = %q, %v", got, ok)
	}
	if !q.IsEditing() {
		t.Fatal("should be editing last item")
	}
}

func TestQueue_Texts(t *testing.T) {
	t.Parallel()
	var q Queue
	if q.Texts() != nil {
		t.Fatal("empty texts should be nil")
	}
	_ = q.Enqueue("a")
	_ = q.Enqueue("b")
	got := q.Texts()
	if len(got) != 2 || got[0] != "a" || got[1] != "b" {
		t.Fatalf("texts = %v", got)
	}
}
