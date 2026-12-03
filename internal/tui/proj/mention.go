package proj

import (
	"fmt"
	"strings"

	"github.com/daniilperestoronin/ulmi/internal/mention/index"
	"github.com/daniilperestoronin/ulmi/internal/taskmgr"
)

// MatchRunningAgents returns @-mention entries for running/pending sub-agents.
func MatchRunningAgents(jobs []taskmgr.Job, query string, limit int) []index.Entry {
	if limit <= 0 {
		limit = 5
	}
	q := strings.ToLower(query)
	var out []index.Entry
	for _, j := range jobs {
		if j.Status != taskmgr.StatusRunning && j.Status != taskmgr.StatusPending {
			continue
		}
		short := j.ID
		if len(short) > 8 {
			short = short[:8]
		}
		label := fmt.Sprintf("agent:%s:%s", j.Agent, short)
		hay := strings.ToLower(j.Agent + " " + short + " " + j.Description)
		if q != "" && !strings.Contains(hay, q) && !strings.HasPrefix(strings.ToLower(j.Agent), q) {
			continue
		}
		out = append(out, index.Entry{Path: label, IsDir: false})
		if len(out) >= limit {
			break
		}
	}
	return out
}

// MergeAtMatches concatenates agent mentions then file matches up to limit.
func MergeAtMatches(agents, files []index.Entry, limit int) []index.Entry {
	if limit <= 0 {
		limit = 10
	}
	out := append([]index.Entry{}, agents...)
	for _, f := range files {
		if len(out) >= limit {
			break
		}
		out = append(out, f)
	}
	return out
}
