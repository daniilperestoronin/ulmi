package chat_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/daniilperestoronin/ulmi/internal/tui/syntax"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/chat"
)

// buildLongChat seeds a chat with a realistic mix of markdown replies and tool
// cards so benchmarks reflect the cost of a long-running session.
func buildLongChat(turns int) chat.ChatModel {
	syntax.ResetStyleCache()
	m := chat.NewChatModel()
	m.SetSize(100, 40)

	reply := "Here is the plan:\n\n" +
		"1. Parse the input\n2. Validate it\n3. Render the result\n\n" +
		"```go\nfunc handler(w http.ResponseWriter, r *http.Request) {\n\tio.WriteString(w, \"ok\")\n}\n```\n\n" +
		"That should cover the main flow."
	readBody := "1|package main\n2|\n3|import \"fmt\"\n4|\n5|func main() {\n6|\tfmt.Println(\"hi\")\n7|}"
	diff := "--- internal/foo.go\n+++ internal/foo.go\n@@ -1,2 +1,3 @@\n line\n+added line\n-removed line\n"

	for i := 0; i < turns; i++ {
		m.AddMessage("user", fmt.Sprintf("Question number %d about the codebase?", i))
		m.AddMessage("assistant", reply)
		m.AddMessage("tool", "⚒ read foo.go")
		m.AddMessage("tool", "✓ read: internal/foo.go\n"+readBody)
		m.AddMessage("tool", "✓ edit: internal/foo.go\n"+diff)
	}
	return m
}

// BenchmarkChatModel_StreamTokenLongHistory measures the per-token cost of
// appending to the last assistant message while a long history is present.
// This is the hot path that regresses in long sessions. The streaming message
// is reset to a fixed baseline each iteration so growth stays bounded and every
// op is comparable.
func BenchmarkChatModel_StreamTokenLongHistory(b *testing.B) {
	m := buildLongChat(60)
	m.AddMessage("assistant", "")
	baseline := strings.Repeat("lorem ipsum dolor sit amet ", 20)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		b.StopTimer()
		m.SetLastAssistantText(baseline)
		b.StartTimer()
		m.AppendToLast("token ")
	}
}

// BenchmarkChatModel_TickSpinnerLongHistory measures a spinner frame update
// with a long history and an active stream (previously re-rendered everything).
func BenchmarkChatModel_TickSpinnerLongHistory(b *testing.B) {
	m := buildLongChat(60)
	m.AddMessage("assistant", "Working on it…")
	m.SetSpinning(true)

	frames := []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		m.TickSpinner(frames[i%len(frames)])
	}
}

// BenchmarkChatModel_UpsertSubagentLive_LongHistory measures attaching live
// status to a task card while a long transcript is already cached.
func BenchmarkChatModel_UpsertSubagentLive_LongHistory(b *testing.B) {
	m := buildLongChat(40)
	m.AddMessage("tool", "⚒ task explore · audit (bg)")
	start := time.Now().Add(-10 * time.Second)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		m.UpsertSubagentLive(chat.SubagentLiveEntry{
			ID: "benchjob1", Agent: "explore", Status: "running",
			Step: "rg main", StartedAt: start, InputTokens: 1000 + i%100,
		})
	}
}

// BenchmarkChatModel_TickSpinner_LiveTask_LongHistory measures spinner ticks
// while one in-place live task row is active on a long history.
func BenchmarkChatModel_TickSpinner_LiveTask_LongHistory(b *testing.B) {
	m := buildLongChat(60)
	m.AddMessage("tool", "⚒ task explore · audit (bg)")
	m.UpsertSubagentLive(chat.SubagentLiveEntry{
		ID: "benchjob1", Agent: "explore", Status: "running",
		StartedAt: time.Now().Add(-5 * time.Second),
	})
	frames := []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		m.TickSpinner(frames[i%len(frames)])
	}
}
