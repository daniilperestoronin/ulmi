package sess

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/prompthistory"
)

func TestExpandMentions_NilResolver(t *testing.T) {
	t.Parallel()
	if got := ExpandMentions(t.Context(), nil, "see @foo"); got != "see @foo" {
		t.Fatalf("got %q", got)
	}
}

func TestPromptTexts(t *testing.T) {
	t.Parallel()
	got := PromptTexts([]prompthistory.Entry{{Text: "a"}, {Text: "b"}})
	if len(got) != 2 || got[0] != "a" || got[1] != "b" {
		t.Fatalf("got %v", got)
	}
}

func TestWriteStarterConfig_AlreadyExists(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	if err := os.WriteFile("ulmi.yaml", []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := WriteStarterConfig()
	if err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("err=%v", err)
	}
}

func TestRecordPrompt_IgnoresEmpty(t *testing.T) {
	t.Parallel()
	RecordPrompt(t.Context(), PromptRecord{})
}

func TestInitDoneNotice(t *testing.T) {
	t.Parallel()
	if !strings.Contains(InitDoneNotice("ulmi.yaml", nil), "Created") {
		t.Fatal("success notice")
	}
	if !strings.Contains(InitDoneNotice("", os.ErrExist), "config init") {
		t.Fatal("error notice")
	}
}

func TestCustomSlashDisplay(t *testing.T) {
	t.Parallel()
	if CustomSlashDisplay("foo", "a", "shown") != "shown" {
		t.Fatal("explicit display wins")
	}
	if CustomSlashDisplay("foo", "a", "") != "/foo a" {
		t.Fatal("name and args")
	}
	if CustomSlashDisplay("foo", "", "") != "/foo" {
		t.Fatal("name only")
	}
}

func TestRuntime_EnsureIDAndTitle(t *testing.T) {
	t.Parallel()
	s := &Runtime{}
	if !s.EnsureID() || s.ID == "" {
		t.Fatal("empty runtime must allocate an id")
	}
	if s.EnsureID() {
		t.Fatal("second EnsureID must be a no-op")
	}
	s.EnsureTitle("hello world")
	if s.Title != "hello world" {
		t.Fatalf("title = %q", s.Title)
	}
	s.EnsureTitle("ignored")
	if s.Title != "hello world" {
		t.Fatal("title must stick")
	}
	s.AppendUser("hi")
	if len(s.History) != 1 || s.History[0].Role != "user" {
		t.Fatalf("history = %+v", s.History)
	}
}

func TestCompactBlocked(t *testing.T) {
	t.Parallel()
	if _, blocked := CompactBlocked(true, 3); !blocked {
		t.Fatal("streaming must block compact")
	}
	notice, blocked := CompactBlocked(false, 0)
	if !blocked || notice != CompactEmpty {
		t.Fatalf("empty history notice=%q blocked=%v", notice, blocked)
	}
}

func TestForkBlocked(t *testing.T) {
	t.Parallel()
	if ForkBlocked(true, true) != ForkStreaming {
		t.Fatal("streaming fork")
	}
	if ForkBlocked(false, false) != ForkEmpty {
		t.Fatal("empty fork")
	}
	if ForkBlocked(false, true) != "" {
		t.Fatal("ready fork must be empty")
	}
}

func TestOr_PrefersPrimary(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	var unset context.Context
	if Or(ctx, unset) != ctx {
		t.Fatal("primary")
	}
	if Or(unset, ctx) != ctx {
		t.Fatal("fallback")
	}
}

func TestTurnAccForLog(t *testing.T) {
	t.Parallel()
	s := New()
	s.Stats.TurnAcc.NTools = 1
	s.Stats.LastTurn.NTools = 2
	if s.TurnAccForLog(false).NTools != 1 || s.TurnAccForLog(true).NTools != 2 {
		t.Fatal("acc")
	}
}
