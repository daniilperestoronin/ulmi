package chat

// Sub-agent live-status formatters and frozen-task text.

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/daniilperestoronin/ulmi/internal/theme"

	"charm.land/lipgloss/v2"
)

// FormatSubagentBatchSummary builds the wave-complete chat line.
func FormatSubagentBatchSummary(entries []SubagentLiveEntry) string {
	total := len(entries)
	var done, failed, cancelled int
	for _, e := range entries {
		switch e.Status {
		case liveDone:
			done++
		case liveFailed:
			failed++
		case liveCancelled:
			cancelled++
		}
	}
	parts := []string{fmt.Sprintf("%d/%d sub-agents done", done, total)}
	if failed > 0 {
		parts = append(parts, fmt.Sprintf("%d failed", failed))
	}
	if cancelled > 0 {
		parts = append(parts, fmt.Sprintf("%d cancelled", cancelled))
	}
	prefix := "✓"
	if failed > 0 {
		prefix = "⚠"
	}
	return fmt.Sprintf("%s %s · /tasks", prefix, strings.Join(parts, " · "))
}

const (
	subagentNotifyResultLimit = 800
	subagentNotifyTotalLimit  = 6000
)

// FormatSubagentWaveNotify builds the LLM-facing notification that wakes the
// parent agent after a background wave finishes.
func FormatSubagentWaveNotify(entries []SubagentLiveEntry) string {
	if len(entries) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString(FormatSubagentBatchSummary(entries))
	b.WriteString("\n\nBackground sub-agent results:\n")
	for i, e := range entries {
		agent := e.Agent
		if agent == "" {
			agent = "subagent"
		}
		label := e.Description
		if label == "" {
			label = agent
		}
		fmt.Fprintf(&b, "\n%d. %s (%s) %s\n", i+1, agent, shortJobID(e.ID), liveStatusLabel(e.Status))
		if label != agent {
			fmt.Fprintf(&b, "   task: %s\n", compactToast(label, 120))
		}
		body := strings.TrimSpace(e.Result)
		if e.Status == liveFailed || e.Status == liveCancelled {
			if e.Error != "" {
				body = e.Error
			}
		}
		if body == "" {
			body = "(no output)"
		}
		body = truncateNotifyBody(body, subagentNotifyResultLimit)
		for _, line := range strings.Split(body, "\n") {
			b.WriteString("   ")
			b.WriteString(line)
			b.WriteByte('\n')
		}
		if b.Len() >= subagentNotifyTotalLimit {
			b.WriteString("\n… (truncated)\n")
			break
		}
	}
	b.WriteString("\nAnswer the user from these results. Only spawn another sub-agent if a " +
		"result failed and you still lack the facts needed to answer; do not re-run " +
		"successful research.")
	return b.String()
}
func truncateNotifyBody(s string, n int) string {
	s = strings.TrimSpace(s)
	if len(s) <= n {
		return s
	}
	return s[:n-1] + "…"
}

// FormatSubagentLiveLine renders one status row (plain text, no ANSI).
func FormatSubagentLiveLine(e SubagentLiveEntry, spinnerFrame string, now time.Time) string {
	short := shortJobID(e.ID)
	agent := e.Agent
	if agent == "" {
		agent = "subagent"
	}
	status := liveStatusLabel(e.Status)
	glyph := liveStatusGlyph(e.Status, spinnerFrame)

	var parts []string
	parts = append(parts, fmt.Sprintf("%s %s (%s)  %s", glyph, agent, short, status))
	if step := liveStep(e); step != "" {
		parts = append(parts, "step: "+step)
	} else if progress := liveProgress(e); progress != "" {
		parts = append(parts, progress)
	}
	if e.Status == liveFailed && e.Error != "" {
		parts = append(parts, compactToast(e.Error, 40))
	}
	if elapsed := liveElapsed(e, now); elapsed != "" {
		parts = append(parts, "elapsed "+elapsed)
	}
	if tok := liveTokens(e); tok != "" {
		parts = append(parts, tok)
	}
	return strings.Join(parts, "  ·  ")
}

// FormatSubagentFrozenMeta builds the trailing meta for a frozen task line
// (status · elapsed · tokens), without a leading glyph.
func FormatSubagentFrozenMeta(e SubagentLiveEntry, now time.Time) string {
	var parts []string
	parts = append(parts, liveStatusLabel(e.Status))
	if e.Status == liveFailed && e.Error != "" {
		parts = append(parts, compactToast(e.Error, 40))
	}
	if elapsed := liveElapsed(e, now); elapsed != "" {
		parts = append(parts, "elapsed "+elapsed)
	}
	if tok := liveTokens(e); tok != "" {
		parts = append(parts, tok)
	}
	return strings.Join(parts, " · ")
}
func styleSubagentLiveLine(th theme.Theme, status string, plain string) string {
	t := th
	style := lipgloss.NewStyle().Foreground(lipgloss.Color(t.Muted)).PaddingLeft(chatContentIndent)
	switch status {
	case liveRunning, livePending:
		style = chatSpinnerStyle(th)
	case liveDone, liveCancelled:
		style = chatToolResultStyle(th)
	case liveFailed:
		style = chatToolErrorStyle(th)
	}
	return style.Render(plain)
}
func formatFrozenTaskContent(header string, jobs []SubagentLiveEntry, now time.Time) string {
	glyph := "✓"
	for _, e := range jobs {
		if e.Status == liveFailed {
			glyph = "⚠"
			break
		}
	}

	base := header
	switch {
	case strings.HasPrefix(base, "⚒ "):
		base = strings.TrimPrefix(base, "⚒ ")
	case strings.HasPrefix(base, "▶ "):
		base = strings.TrimPrefix(base, "▶ ")
	case strings.HasPrefix(base, "✓ "):
		base = strings.TrimPrefix(base, "✓ ")
	case strings.HasPrefix(base, "⚠ "):
		base = strings.TrimPrefix(base, "⚠ ")
	}

	if len(jobs) == 1 {
		meta := FormatSubagentFrozenMeta(jobs[0], now)
		if meta == "" {
			return glyph + " " + base
		}
		return fmt.Sprintf("%s %s · %s", glyph, base, meta)
	}

	var b strings.Builder
	fmt.Fprintf(&b, "%s %s", glyph, base)
	for _, e := range jobs {
		b.WriteByte('\n')
		b.WriteString("  ")
		b.WriteString(FormatSubagentLiveLine(e, "", now))
	}
	return b.String()
}
func liveStatusLabel(status string) string {
	switch status {
	case livePending:
		return "pending"
	case liveRunning:
		return "running"
	case liveDone:
		return "done"
	case liveFailed:
		return "failed"
	case liveCancelled:
		return "cancelled"
	default:
		if status == "" {
			return "running"
		}
		return status
	}
}
func liveStatusGlyph(status string, spinnerFrame string) string {
	switch status {
	case liveDone, liveCancelled:
		return "✓"
	case liveFailed:
		return "⚠"
	default:
		if spinnerFrame != "" {
			return spinnerFrame
		}
		return "⠋"
	}
}
func liveProgress(e SubagentLiveEntry) string {
	if e.Status != liveRunning && e.Status != livePending {
		return ""
	}
	switch {
	case e.Phase != "" && e.Detail != "":
		return e.Phase + " · " + e.Detail
	case e.Phase != "":
		return e.Phase
	case e.Detail != "":
		return e.Detail
	default:
		return ""
	}
}
func liveStep(e SubagentLiveEntry) string {
	if e.Status != liveRunning && e.Status != livePending {
		return ""
	}
	step := strings.TrimSpace(e.Step)
	if step == "" {
		return ""
	}
	return compactToast(step, 48)
}
func liveTokens(e SubagentLiveEntry) string {
	used := e.InputTokens + e.OutputTokens
	if used <= 0 && e.TokenBudget <= 0 {
		return ""
	}
	if e.TokenBudget > 0 {
		return fmt.Sprintf("tok %s/%s", formatLiveTokens(used), formatLiveTokens(e.TokenBudget))
	}
	if used <= 0 {
		return ""
	}
	return "tok " + formatLiveTokens(used)
}
func formatLiveTokens(n int) string {
	if n >= 1_000_000 {
		return fmt.Sprintf("%.1fM", float64(n)/1_000_000)
	}
	if n >= 1000 {
		return fmt.Sprintf("%.0fk", float64(n)/1000)
	}
	return strconv.Itoa(n)
}
func liveElapsed(e SubagentLiveEntry, now time.Time) string {
	start := e.StartedAt
	if start.IsZero() {
		return ""
	}
	end := now
	if !e.FinishedAt.IsZero() {
		end = e.FinishedAt
	}
	d := end.Sub(start)
	if d < 0 {
		d = 0
	}
	if d < time.Second {
		return "0s"
	}
	return d.Round(time.Second).String()
}
func compactToast(s string, n int) string {
	s = strings.TrimSpace(strings.ReplaceAll(s, "\n", " "))
	if len(s) <= n {
		return s
	}
	return s[:n-1] + "…"
}
func shortJobID(id string) string {
	if len(id) > 8 {
		return id[:8]
	}
	return id
}
