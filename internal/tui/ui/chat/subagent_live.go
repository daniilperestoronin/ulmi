package chat

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/daniilperestoronin/ulmi/internal/theme"
)

// Live status strings match views.TaskStatus / taskmgr.Status.
const (
	livePending   = "pending"
	liveRunning   = "running"
	liveDone      = "done"
	liveFailed    = "failed"
	liveCancelled = "cancelled"
)

// SubagentLiveEntry is one live status row for a sub-agent job in chat.
type SubagentLiveEntry struct {
	ID           string
	Agent        string
	Status       string // pending/running/done/failed/cancelled
	Phase        string
	Detail       string
	Step         string // current tool/progress step (e.g. `rg "func"`)
	Error        string
	Result       string
	Description  string
	InputTokens  int
	OutputTokens int
	TokenBudget  int // 0 = unknown/unlimited
	StartedAt    time.Time
	FinishedAt   time.Time
}

// UpsertSubagentLive inserts or updates a live status row on the task tool
// message that spawned the job. Terminal jobs are frozen into that message's
// Content so the status stays next to the invoke and no longer trails the
// transcript. Starting a new wave after a batch summary clears previous wave
// tracking so MaybeSubagentBatchSummary stays scoped.
func (m *ChatModel) UpsertSubagentLive(entry SubagentLiveEntry) {
	if entry.ID == "" {
		return
	}
	if entry.Agent == "" {
		entry.Agent = "subagent"
	}
	if m.subagentLiveSummarized {
		m.subagentLive = nil
		m.subagentLiveSummarized = false
	}

	merged := entry
	foundWave := false
	for i := range m.subagentLive {
		if m.subagentLive[i].ID == entry.ID {
			merged = mergeSubagentLive(m.subagentLive[i], entry)
			m.subagentLive[i] = merged
			foundWave = true
			break
		}
	}
	if !foundWave {
		m.subagentLive = append(m.subagentLive, merged)
	}

	msgIdx := m.ensureLiveHost(merged.ID)
	if msgIdx < 0 {
		m.refreshContentFollowBottom()
		return
	}

	m.messages[msgIdx].LiveJobs = upsertLiveJob(m.messages[msgIdx].LiveJobs, merged)
	if liveJobsAllTerminal(m.messages[msgIdx].LiveJobs) {
		m.freezeTaskHost(msgIdx)
	} else {
		m.invalidateBlock(msgIdx)
	}
	m.refreshContentFollowBottom()
}

// BindSubagentJob associates a background job ID with the most recent unbound
// task-host message (⚒ task / ▶ N sub-agents). Safe to call before the first
// UpsertSubagentLive for that job.
func (m *ChatModel) BindSubagentJob(jobID string) {
	if jobID == "" {
		return
	}
	if _, ok := m.liveByJob[jobID]; ok {
		return
	}
	idx := m.findTaskHost(-1)
	if idx < 0 {
		return
	}
	m.ensureLiveIndex()
	m.liveByJob[jobID] = idx
}

// SubagentLiveRunning reports whether any live row is still in progress.
func (m ChatModel) SubagentLiveRunning() bool {
	for _, e := range m.subagentLive {
		if e.Status == liveRunning || e.Status == livePending {
			return true
		}
	}
	return false
}

// MaybeSubagentBatchSummary returns a summary line when every live row is
// terminal and the wave has not been summarized yet. entries is the finished
// wave snapshot (for parent-agent resume payloads).
func (m *ChatModel) MaybeSubagentBatchSummary() (summary string, entries []SubagentLiveEntry, ok bool) {
	if m.subagentLiveSummarized || len(m.subagentLive) == 0 {
		return "", nil, false
	}
	for _, e := range m.subagentLive {
		if e.Status == liveRunning || e.Status == livePending {
			return "", nil, false
		}
	}
	m.subagentLiveSummarized = true
	entries = slices.Clone(m.subagentLive)
	return FormatSubagentBatchSummary(entries), entries, true
}

func (m *ChatModel) renderMessageLiveJobs(msg ChatMsg, th theme.Theme) string {
	if len(msg.LiveJobs) == 0 {
		return ""
	}
	now := time.Now()
	var lines []string
	for _, e := range msg.LiveJobs {
		plain := FormatSubagentLiveLine(e, m.spinnerFrame, now)
		lines = append(lines, styleSubagentLiveLine(th, e.Status, plain))
	}
	return strings.Join(lines, "\n")
}

func (m *ChatModel) ensureLiveHost(jobID string) int {
	if idx, ok := m.liveByJob[jobID]; ok && idx >= 0 && idx < len(m.messages) {
		return idx
	}
	idx := m.findTaskHost(-1)
	if idx < 0 {
		// No invoke card yet (event raced ahead): synthesize a host so status
		// still anchors in-place rather than at the transcript end.
		agent := "subagent"
		for _, e := range m.subagentLive {
			if e.ID == jobID && e.Agent != "" {
				agent = e.Agent
				break
			}
		}
		m.messages = append(m.messages, ChatMsg{
			Role:    "tool",
			Content: fmt.Sprintf("⚒ task %s", agent),
		})
		idx = len(m.messages) - 1
	}
	m.ensureLiveIndex()
	m.liveByJob[jobID] = idx
	return idx
}

func (m *ChatModel) findTaskHost(preferIdx int) int {
	if preferIdx >= 0 && preferIdx < len(m.messages) && isTaskHostMessage(m.messages[preferIdx]) {
		return preferIdx
	}
	for i := len(m.messages) - 1; i >= 0; i-- {
		if isTaskHostMessage(m.messages[i]) {
			return i
		}
	}
	return -1
}

func isTaskHostMessage(msg ChatMsg) bool {
	if msg.Role != "tool" {
		return false
	}
	c := msg.Content
	return strings.HasPrefix(c, "⚒ task") || strings.HasPrefix(c, "▶ ")
}

// IsTaskStatusMessage reports whether text is a task invoke or frozen task
// status line (not a generic ✓ tool result card).
func IsTaskStatusMessage(text string) bool {
	switch {
	case strings.HasPrefix(text, "⚒ task"), strings.HasPrefix(text, "▶ "):
		return true
	case strings.HasPrefix(text, "✓ task "), strings.HasPrefix(text, "⚠ task "):
		return true
	case strings.HasPrefix(text, "✓ ") && strings.Contains(text, " sub-agents "):
		return true
	case strings.HasPrefix(text, "⚠ ") && strings.Contains(text, " sub-agents "):
		return true
	default:
		return false
	}
}

func (m *ChatModel) freezeTaskHost(msgIdx int) {
	if msgIdx < 0 || msgIdx >= len(m.messages) {
		return
	}
	msg := &m.messages[msgIdx]
	jobs := msg.LiveJobs
	if len(jobs) == 0 {
		return
	}
	now := time.Now()
	msg.Content = formatFrozenTaskContent(msg.Content, jobs, now)
	for _, e := range jobs {
		delete(m.liveByJob, e.ID)
	}
	msg.LiveJobs = nil
	m.invalidateBlock(msgIdx)
}

func upsertLiveJob(jobs []SubagentLiveEntry, entry SubagentLiveEntry) []SubagentLiveEntry {
	for i := range jobs {
		if jobs[i].ID == entry.ID {
			jobs[i] = mergeSubagentLive(jobs[i], entry)
			return jobs
		}
	}
	return append(jobs, entry)
}

func liveJobsAllTerminal(jobs []SubagentLiveEntry) bool {
	if len(jobs) == 0 {
		return false
	}
	for _, e := range jobs {
		if e.Status == liveRunning || e.Status == livePending {
			return false
		}
	}
	return true
}

func (m *ChatModel) ensureLiveIndex() {
	if m.liveByJob == nil {
		m.liveByJob = make(map[string]int)
	}
}

func (m *ChatModel) reindexLiveByJob() {
	m.liveByJob = make(map[string]int)
	for i, msg := range m.messages {
		for _, e := range msg.LiveJobs {
			if e.ID != "" {
				m.liveByJob[e.ID] = i
			}
		}
	}
}

func (m *ChatModel) clearLiveState() {
	m.liveByJob = nil
	m.subagentLive = nil
	m.subagentLiveSummarized = false
}

func mergeSubagentLive(prev, next SubagentLiveEntry) SubagentLiveEntry {
	out := prev
	out.Status = next.Status
	if next.Agent != "" {
		out.Agent = next.Agent
	}
	if next.Phase != "" {
		out.Phase = next.Phase
	}
	if next.Detail != "" {
		out.Detail = next.Detail
	}
	if next.Step != "" {
		out.Step = next.Step
	}
	if next.Error != "" {
		out.Error = next.Error
	}
	if next.Result != "" {
		out.Result = next.Result
	}
	if next.Description != "" {
		out.Description = next.Description
	}
	if next.InputTokens > 0 {
		out.InputTokens = next.InputTokens
	}
	if next.OutputTokens > 0 {
		out.OutputTokens = next.OutputTokens
	}
	if next.TokenBudget > 0 {
		out.TokenBudget = next.TokenBudget
	}
	if !next.StartedAt.IsZero() {
		out.StartedAt = next.StartedAt
	}
	if !next.FinishedAt.IsZero() {
		out.FinishedAt = next.FinishedAt
	}
	// Progress-less running updates keep the previous phase/detail (above).
	return out
}
