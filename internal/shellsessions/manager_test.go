package shellsessions

import (
	"strings"
	"testing"
)

func TestManager_StartListFinish(t *testing.T) {
	m := New()
	m.Start("id1", "zsh", "sleep 60", SourceAgent)
	m.SetPID("id1", 42)
	m.AppendOutput("id1", "hello\n")

	list := m.List()
	if len(list) != 1 {
		t.Fatalf("List len = %d, want 1", len(list))
	}
	if list[0].PID != 42 || list[0].Status != StatusRunning {
		t.Fatalf("session = %+v", list[0])
	}
	if list[0].Output != "hello\n" {
		t.Fatalf("output = %q", list[0].Output)
	}

	m.Finish("id1", 0, false, "")
	got, ok := m.Get("id1")
	if !ok || got.Status != StatusDone {
		t.Fatalf("Finish Get = %+v ok=%v", got, ok)
	}
}

func TestManager_List_RunningFirst(t *testing.T) {
	m := New()
	m.Start("old", "zsh", "done", SourceUser)
	m.Finish("old", 0, false, "")
	m.Start("live", "zsh", "sleep 1", SourceAgent)

	list := m.List()
	if len(list) != 2 {
		t.Fatalf("len = %d", len(list))
	}
	if list[0].ID != "live" {
		t.Fatalf("running should be first, got %q", list[0].ID)
	}
}

func TestManager_CancelAndClear(t *testing.T) {
	m := New()
	m.Start("x", "zsh", "sleep 60", SourceAgent)
	m.Cancel("x")
	got, _ := m.Get("x")
	if got.Status != StatusCancelled {
		t.Fatalf("status = %s", got.Status)
	}
	m.Clear()
	if len(m.List()) != 0 {
		t.Fatal("Clear should empty list")
	}
}

func TestManager_RunningCount(t *testing.T) {
	m := New()
	if m.RunningCount() != 0 {
		t.Fatal("want 0")
	}
	m.Start("a", "zsh", "a", SourceAgent)
	m.Start("b", "zsh", "b", SourceUser)
	m.Finish("a", 0, false, "")
	if m.RunningCount() != 1 {
		t.Fatalf("RunningCount = %d", m.RunningCount())
	}
}

func TestPeekOutput_Tail(t *testing.T) {
	var b strings.Builder
	for i := 0; i < 10; i++ {
		b.WriteString("line\n")
	}
	s := Session{Output: b.String()}
	got := peekOutput(s, 3)
	if strings.Count(got, "line") != 3 {
		t.Fatalf("peekOutput = %q", got)
	}
}

func TestEncodePtyKey(t *testing.T) {
	cases := []struct {
		key  string
		want []byte
	}{
		{"a", []byte("a")},
		{"enter", []byte{'\n'}},
		{"ctrl+c", []byte{0x03}},
		{"up", []byte{0x1b, '[', 'A'}},
		{"f1", nil},
	}
	for _, tc := range cases {
		got := EncodePtyKey(tc.key)
		if string(got) != string(tc.want) {
			t.Errorf("EncodePtyKey(%q) = %v, want %v", tc.key, got, tc.want)
		}
	}
}

func TestShortID(t *testing.T) {
	if shortID("abcdefghij") != "abcdefgh" {
		t.Fatal(shortID("abcdefghij"))
	}
	if shortID("ab") != "ab" {
		t.Fatal(shortID("ab"))
	}
	// Prefixed user-shell IDs should not render as "user-she".
	got := shortID("user-shell-abcdef12-3456-7890-abcd-ef0123456789")
	if got != "abcdef12" {
		t.Fatalf("shortID(user-shell-…) = %q, want abcdef12", got)
	}
}

func TestTitle_AndSourceLabel(t *testing.T) {
	user := Session{
		Source:  SourceUser,
		Shell:   "zsh",
		Command: "sleep 60",
	}
	if sourceLabel(user) != "!" {
		t.Fatalf("sourceLabel(user) = %q", sourceLabel(user))
	}
	if got := title(user, 0); got != "! zsh · sleep 60" {
		t.Fatalf("title(user) = %q", got)
	}
	agent := Session{
		Source:  SourceAgent,
		Shell:   "zsh",
		Command: "go test ./...",
	}
	if title(agent, 0) != "bash zsh · go test ./..." {
		t.Fatalf("title(agent) = %q", title(agent, 0))
	}
	long := Session{Source: SourceUser, Command: "abcdefghijklmnopqrstuvwxyz"}
	if got := title(long, 10); got != "! abcdefghi…" {
		t.Fatalf("title truncated = %q", got)
	}
}

func TestRecentOutputLines(t *testing.T) {
	s := Session{Output: "\nfoo\n\nbar\nbaz\n"}
	got := recentOutputLines(s, 2)
	if len(got) != 2 || got[0] != "bar" || got[1] != "baz" {
		t.Fatalf("recentOutputLines = %#v", got)
	}
	if recentOutputLines(Session{}, 3) != nil {
		t.Fatal("empty output should return nil")
	}
}
