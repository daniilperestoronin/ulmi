package taskmgr

import (
	"context"
	"fmt"
	"strings"
	"time"
)

// WaitAll blocks until every job ID reaches a terminal status or ctx is done.
func (m *Manager) WaitAll(ctx context.Context, ids []string) error {
	if m == nil || len(ids) == 0 {
		return nil
	}
	var err error
	ctx, err = m.bindCtx(ctx)
	if err != nil {
		return err
	}
	for {
		allDone := true
		for _, id := range ids {
			j, ok := m.Get(id)
			if !ok {
				continue
			}
			switch j.Status {
			case StatusDone, StatusFailed, StatusCancelled:
			default:
				allDone = false
			}
		}
		if allDone {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(25 * time.Millisecond):
		}
	}
}

// FormatChildrenSummary consolidates child job results for the parent tool return.
func FormatChildrenSummary(jobs []Job, parentID string) string {
	var children []Job
	for _, j := range jobs {
		if j.ParentJobID == parentID {
			children = append(children, j)
		}
	}
	if len(children) == 0 {
		return ""
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Batch results (%d workers):\n", len(children))
	for _, j := range children {
		label := j.Description
		if label == "" {
			label = j.Agent
		}
		id := j.ID
		if len(id) > 8 {
			id = id[:8]
		}
		fmt.Fprintf(&b, "- [%s] %s · %s", id, label, j.Status)
		switch j.Status {
		case StatusDone:
			if j.Result != "" {
				fmt.Fprintf(&b, ": %s", truncateBatchResult(j.Result, 240))
			}
		case StatusFailed, StatusCancelled:
			if j.Error != "" {
				fmt.Fprintf(&b, ": %s", truncateBatchResult(j.Error, 160))
			}
		}
		b.WriteByte('\n')
	}
	return strings.TrimRight(b.String(), "\n")
}

func truncateBatchResult(s string, limit int) string {
	s = strings.TrimSpace(s)
	s = strings.ReplaceAll(s, "\n", " ")
	if len(s) <= limit {
		return s
	}
	return s[:limit] + "…"
}
