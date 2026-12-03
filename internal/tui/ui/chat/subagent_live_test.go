package chat_test

import (
	"strings"
	"testing"
	"time"

	"github.com/daniilperestoronin/ulmi/internal/theme"

	"github.com/charmbracelet/x/ansi"

	"github.com/daniilperestoronin/ulmi/internal/tui/ui/chat"
)

func TestFormatSubagentLiveLine_RunningUsesSpinner(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 7, 25, 12, 0, 30, 0, time.UTC)
	line := chat.FormatSubagentLiveLine(chat.SubagentLiveEntry{
		ID:        "6454b78d-ffff-aaaa-bbbb-cccccccccccc",
		Agent:     "implementer",
		Status:    "running",
		Phase:     "implementing",
		Detail:    "round 1/2",
		StartedAt: now.Add(-12 * time.Second),
	}, "⠋", now)
	for _, want := range []string{"⠋", "implementer", "6454b78d", "running", "implementing · round 1/2", "elapsed 12s"} {
		if !strings.Contains(line, want) {
			t.Fatalf("line %q missing %q", line, want)
		}
	}
	if strings.Contains(line, "6454b78d-ffff") {
		t.Fatalf("expected short id, got %q", line)
	}
}

func TestFormatSubagentLiveLine_Done(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 7, 25, 12, 0, 0, 0, time.UTC)
	line := chat.FormatSubagentLiveLine(chat.SubagentLiveEntry{
		ID:         "abcdef12",
		Agent:      "explore",
		Status:     "done",
		StartedAt:  now.Add(-45 * time.Second),
		FinishedAt: now,
	}, "⠋", now)
	if !strings.HasPrefix(line, "✓ ") {
		t.Fatalf("want checkmark prefix, got %q", line)
	}
	if !strings.Contains(line, "done") || !strings.Contains(line, "elapsed 45s") {
		t.Fatalf("line = %q", line)
	}
}

func TestFormatSubagentLiveLine_CancelledUsesCheckmark(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 7, 25, 12, 0, 0, 0, time.UTC)
	line := chat.FormatSubagentLiveLine(chat.SubagentLiveEntry{
		ID:          "cancelf1",
		Agent:       "explore",
		Status:      "cancelled",
		StartedAt:   now.Add(-73 * time.Second),
		FinishedAt:  now,
		InputTokens: 7000, OutputTokens: 1000,
	}, "⠋", now)
	if !strings.HasPrefix(line, "✓ ") {
		t.Fatalf("want checkmark for cancelled, got %q", line)
	}
	if strings.Contains(line, "⊘") {
		t.Fatalf("cancelled must not use ⊘, got %q", line)
	}
	if !strings.Contains(line, "cancelled") {
		t.Fatalf("line = %q", line)
	}
}

func TestFormatSubagentLiveLine_ShowsTokensAndStep(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 7, 25, 12, 0, 30, 0, time.UTC)
	line := chat.FormatSubagentLiveLine(chat.SubagentLiveEntry{
		ID: "abc", Agent: "explore", Status: "running",
		Step: `rg "func"`, InputTokens: 30000, OutputTokens: 4000, TokenBudget: 128000,
		StartedAt: now.Add(-2 * time.Minute),
	}, "⠋", now)
	for _, want := range []string{`step: rg "func"`, "tok 34k/128k", "elapsed 2m0s"} {
		if !strings.Contains(line, want) {
			t.Fatalf("line %q missing %q", line, want)
		}
	}
}

func TestFormatSubagentBatchSummary(t *testing.T) {
	t.Parallel()
	got := chat.FormatSubagentBatchSummary([]chat.SubagentLiveEntry{
		{Status: "done"},
		{Status: "done"},
		{Status: "failed"},
		{Status: "cancelled"},
	})
	if !strings.Contains(got, "2/4 sub-agents done") || !strings.Contains(got, "1 failed") {
		t.Fatalf("summary = %q", got)
	}
	if !strings.HasPrefix(got, "⚠") || !strings.Contains(got, "/tasks") {
		t.Fatalf("summary = %q", got)
	}
}

func TestFormatSubagentBatchSummary_CancelledOnlyUsesCheckmark(t *testing.T) {
	t.Parallel()
	got := chat.FormatSubagentBatchSummary([]chat.SubagentLiveEntry{
		{Status: "cancelled"},
	})
	if !strings.HasPrefix(got, "✓") {
		t.Fatalf("want ✓ for cancelled-only wave, got %q", got)
	}
	if strings.Contains(got, "⊘") {
		t.Fatalf("must not use ⊘, got %q", got)
	}
}

func TestChatModel_UpsertSubagentLive_InPlaceOnTaskCard(t *testing.T) {
	m := chat.NewChatModel()
	m.SetSize(100, 24)
	m.AddMessage("user", "explore the server")
	m.AddMessage("tool", "⚒ task explore · Анализ сервера (bg)")
	m.AddMessage("assistant", "Sorry about the cancel.")

	start := time.Now().Add(-5 * time.Second)
	m.UpsertSubagentLive(chat.SubagentLiveEntry{
		ID: "64cfc885-aaaa", Agent: "explore", Status: "running",
		Phase: "starting", StartedAt: start,
	})
	m.TickSpinner("⠋")

	plain := ansi.Strip(m.View(theme.CatppuccinMocha))
	taskIdx := strings.Index(plain, "⚒ task explore")
	liveIdx := strings.Index(plain, "explore (64cfc885)")
	asstIdx := strings.Index(plain, "Sorry about the cancel")
	if taskIdx < 0 || liveIdx < 0 || asstIdx < 0 {
		t.Fatalf("missing pieces in view:\n%s", plain)
	}
	if taskIdx >= liveIdx || liveIdx >= asstIdx {
		t.Fatalf("live status must sit between task card and assistant reply; task=%d live=%d asst=%d\n%s",
			taskIdx, liveIdx, asstIdx, plain)
	}
	// Must not dump a trailing live block after the assistant reply.
	after := plain[asstIdx:]
	if strings.Count(after, "64cfc885") != 0 {
		t.Fatalf("live status leaked after assistant reply:\n%s", after)
	}
}

func TestChatModel_UpsertSubagentLive_FreezeCancelled(t *testing.T) {
	m := chat.NewChatModel()
	m.SetSize(100, 20)
	m.AddMessage("tool", "⚒ task explore · Анализ сервера (bg)")

	start := time.Now().Add(-73 * time.Second)
	m.UpsertSubagentLive(chat.SubagentLiveEntry{
		ID: "64cfc885-aaaa", Agent: "explore", Status: "running",
		StartedAt: start, InputTokens: 7000, OutputTokens: 1000,
	})
	m.UpsertSubagentLive(chat.SubagentLiveEntry{
		ID: "64cfc885-aaaa", Agent: "explore", Status: "cancelled",
		StartedAt: start, FinishedAt: time.Now(),
		InputTokens: 7000, OutputTokens: 1000,
	})

	msgs := m.Messages()
	if len(msgs) != 1 {
		t.Fatalf("messages = %d", len(msgs))
	}
	if len(msgs[0].LiveJobs) != 0 {
		t.Fatalf("LiveJobs should clear after freeze, got %#v", msgs[0].LiveJobs)
	}
	content := msgs[0].Content
	if !strings.HasPrefix(content, "✓ task explore") {
		t.Fatalf("frozen content = %q", content)
	}
	for _, want := range []string{"cancelled", "elapsed", "tok"} {
		if !strings.Contains(content, want) {
			t.Fatalf("frozen content missing %q: %q", want, content)
		}
	}
	if strings.Contains(content, "⊘") {
		t.Fatalf("frozen cancelled must use ✓, got %q", content)
	}

	m.AddMessage("assistant", "done explaining")
	plain := ansi.Strip(m.View(theme.CatppuccinMocha))
	if strings.LastIndex(plain, "64cfc885") > strings.Index(plain, "done explaining") {
		t.Fatalf("frozen status must not appear after assistant:\n%s", plain)
	}
	if m.SubagentLiveRunning() {
		t.Fatal("expected not running after freeze")
	}
	summary, entries, ok := m.MaybeSubagentBatchSummary()
	if !ok || !strings.Contains(summary, "0/1 sub-agents done") || len(entries) != 1 {
		t.Fatalf("summary=%q entries=%d ok=%v", summary, len(entries), ok)
	}
}

func TestChatModel_UpsertSubagentLive_SpinnerAndDone(t *testing.T) {
	m := chat.NewChatModel()
	m.SetSize(100, 20)
	m.AddMessage("tool", "▶ 2 sub-agents · implementer → /tasks")

	start := time.Now().Add(-5 * time.Second)
	m.UpsertSubagentLive(chat.SubagentLiveEntry{
		ID: "aaaaaaaa-1111", Agent: "implementer", Status: "running",
		Phase: "starting", StartedAt: start,
	})
	m.UpsertSubagentLive(chat.SubagentLiveEntry{
		ID: "bbbbbbbb-2222", Agent: "implementer", Status: "running",
		Phase: "writing", StartedAt: start,
	})
	m.TickSpinner("⠋")

	plain := ansi.Strip(m.View(theme.CatppuccinMocha))
	if !strings.Contains(plain, "running") || !strings.Contains(plain, "⠋") {
		t.Fatalf("expected running spinner rows, got %q", plain)
	}
	if !m.SubagentLiveRunning() {
		t.Fatal("expected live running")
	}

	m.UpsertSubagentLive(chat.SubagentLiveEntry{
		ID: "aaaaaaaa-1111", Agent: "implementer", Status: "done",
		StartedAt: start, FinishedAt: time.Now(),
	})
	m.UpsertSubagentLive(chat.SubagentLiveEntry{
		ID: "bbbbbbbb-2222", Agent: "implementer", Status: "done",
		StartedAt: start, FinishedAt: time.Now(),
	})
	if m.SubagentLiveRunning() {
		t.Fatal("expected no running rows")
	}
	msgs := m.Messages()
	if len(msgs) != 1 || len(msgs[0].LiveJobs) != 0 {
		t.Fatalf("expected frozen multi host, msgs=%d live=%d", len(msgs), len(msgs[0].LiveJobs))
	}
	if !strings.HasPrefix(msgs[0].Content, "✓ ") {
		t.Fatalf("frozen multi = %q", msgs[0].Content)
	}
	summary, entries, ok := m.MaybeSubagentBatchSummary()
	if !ok || !strings.Contains(summary, "2/2 sub-agents done") || len(entries) != 2 {
		t.Fatalf("summary=%q entries=%d ok=%v", summary, len(entries), ok)
	}
	if _, _, ok := m.MaybeSubagentBatchSummary(); ok {
		t.Fatal("summary should only emit once")
	}
}

func TestChatModel_BindSubagentJob_AttachesBeforeUpsert(t *testing.T) {
	m := chat.NewChatModel()
	m.SetSize(80, 20)
	m.AddMessage("tool", "⚒ task explore · probe (bg)")
	m.BindSubagentJob("job-bind-01")
	m.UpsertSubagentLive(chat.SubagentLiveEntry{
		ID: "job-bind-01", Agent: "explore", Status: "running",
		StartedAt: time.Now(),
	})
	msgs := m.Messages()
	if len(msgs) != 1 || len(msgs[0].LiveJobs) != 1 {
		t.Fatalf("want 1 host with 1 live job, got %#v", msgs)
	}
	if msgs[0].LiveJobs[0].ID != "job-bind-01" {
		t.Fatalf("bound job = %#v", msgs[0].LiveJobs[0])
	}
}

func TestFormatSubagentWaveNotify_IncludesResults(t *testing.T) {
	t.Parallel()
	got := chat.FormatSubagentWaveNotify([]chat.SubagentLiveEntry{
		{ID: "abc12345xx", Agent: "bash-runner", Status: "done", Result: "deleted a.txt"},
		{ID: "def67890yy", Agent: "bash-runner", Status: "failed", Error: "HTTP 429"},
	})
	for _, want := range []string{"deleted a.txt", "HTTP 429", "Answer the user from these results", "bash-runner (abc12345)"} {
		if !strings.Contains(got, want) {
			t.Fatalf("notify missing %q:\n%s", want, got)
		}
	}
}

func TestChatModel_UpsertSubagentLive_NewWaveClears(t *testing.T) {
	m := chat.NewChatModel()
	m.SetSize(100, 20)
	m.AddMessage("tool", "⚒ task explore · old (bg)")
	m.UpsertSubagentLive(chat.SubagentLiveEntry{
		ID: "oldjob01", Agent: "explore", Status: "done",
	})
	if _, _, ok := m.MaybeSubagentBatchSummary(); !ok {
		t.Fatal("expected first wave summary")
	}
	m.AddMessage("tool", "⚒ task implementer · new (bg)")
	m.UpsertSubagentLive(chat.SubagentLiveEntry{
		ID: "newjob02", Agent: "implementer", Status: "running",
	})
	plain := ansi.Strip(m.View(theme.CatppuccinMocha))
	if strings.Contains(plain, "oldjob01") {
		t.Fatalf("old wave live id should not remain active, got %q", plain)
	}
	if !strings.Contains(plain, "implementer") || !strings.Contains(plain, "newjob02") {
		t.Fatalf("new wave missing, got %q", plain)
	}
}

func TestIsTaskStatusMessage(t *testing.T) {
	t.Parallel()
	cases := []struct {
		in   string
		want bool
	}{
		{"⚒ task explore · x (bg)", true},
		{"▶ 2 sub-agents · explore → /tasks", true},
		{"✓ task explore · x (bg) · cancelled · elapsed 1s", true},
		{"⚠ task explore · x (bg) · failed · elapsed 1s", true},
		{"✓ 2 sub-agents · explore → /tasks", true},
		{"⚒ read foo.go", false},
		{"✓ bash: echo hi", false},
		{"✓ read: main.go\nbody", false},
	}
	for _, tc := range cases {
		if got := chat.IsTaskStatusMessage(tc.in); got != tc.want {
			t.Errorf("IsTaskStatusMessage(%q)=%v want %v", tc.in, got, tc.want)
		}
	}
}
