package focus

import (
	"strings"
	"time"

	"github.com/daniilperestoronin/ulmi/internal/tui/ui/ops"
)

// FormatBar builds the status breadcrumb for a focused job.
func FormatBar(jobs []ops.TaskItem, job ops.TaskItem) string {
	crumb := ops.TaskBreadcrumb(jobs, job.ID)
	elapsed := formatElapsed(job)
	parts := []string{crumb, string(job.Status)}
	if elapsed != "" {
		parts = append(parts, elapsed)
	}
	if job.ProgressPhase != "" {
		step := job.ProgressPhase
		if job.ProgressDetail != "" {
			step += " · " + job.ProgressDetail
		}
		parts = append(parts, step)
	}
	return strings.Join(parts, " · ")
}

func formatElapsed(j ops.TaskItem) string {
	if j.StartedAt.IsZero() {
		return ""
	}
	end := j.FinishedAt
	if end.IsZero() {
		end = time.Now()
	}
	d := end.Sub(j.StartedAt).Round(time.Second)
	if d < time.Second {
		d = time.Second
	}
	return d.String()
}
