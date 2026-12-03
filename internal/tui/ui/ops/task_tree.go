package ops

import (
	"fmt"
	"strings"
)

// TaskTreeEntry is a TaskItem positioned in a parent/child tree for display.
type TaskTreeEntry struct {
	Job         TaskItem
	Level       int  // indent level (0 = top-level under main)
	Descendants int  // count of nested jobs under this node
	LastSibling bool // true when this node is the last child of its parent
}

// BuildTaskTree returns jobs in pre-order tree walk. Orphans (missing parent)
// become roots. Sibling order follows the input slice order.
func BuildTaskTree(jobs []TaskItem) []TaskTreeEntry {
	if len(jobs) == 0 {
		return nil
	}

	byID := make(map[string]TaskItem, len(jobs))
	order := make([]string, 0, len(jobs))
	for _, j := range jobs {
		byID[j.ID] = j
		order = append(order, j.ID)
	}

	children := make(map[string][]string, len(jobs))
	var roots []string
	for _, id := range order {
		j := byID[id]
		if j.ParentJobID != "" {
			if _, ok := byID[j.ParentJobID]; ok {
				children[j.ParentJobID] = append(children[j.ParentJobID], id)
				continue
			}
		}
		roots = append(roots, id)
	}

	var out []TaskTreeEntry
	var walk func(id string, level int, last bool)
	walk = func(id string, level int, last bool) {
		kids := children[id]
		out = append(out, TaskTreeEntry{
			Job:         byID[id],
			Level:       level,
			Descendants: countTaskDescendants(id, children),
			LastSibling: last,
		})
		for i, cid := range kids {
			walk(cid, level+1, i == len(kids)-1)
		}
	}
	for i, id := range roots {
		walk(id, 0, i == len(roots)-1)
	}
	return out
}

func countTaskDescendants(id string, children map[string][]string) int {
	n := 0
	for _, cid := range children[id] {
		n++
		n += countTaskDescendants(cid, children)
	}
	return n
}

// TaskBreadcrumb returns a path like "main › explore › verifier" for the job chain.
func TaskBreadcrumb(jobs []TaskItem, id string) string {
	if id == "" {
		return "main"
	}
	byID := make(map[string]TaskItem, len(jobs))
	for _, j := range jobs {
		byID[j.ID] = j
	}
	var agents []string
	seen := make(map[string]bool)
	for cur := id; cur != ""; {
		if seen[cur] {
			break
		}
		seen[cur] = true
		j, ok := byID[cur]
		if !ok {
			break
		}
		name := j.Agent
		if name == "" {
			name = "task"
		}
		agents = append(agents, name)
		cur = j.ParentJobID
	}
	for i, j := 0, len(agents)-1; i < j; i, j = i+1, j-1 {
		agents[i], agents[j] = agents[j], agents[i]
	}
	if len(agents) == 0 {
		return "main"
	}
	return "main › " + strings.Join(agents, " › ")
}

// FormatTaskProgressLine returns a depth-aware progress string, e.g.
// "depth-2 · verifying · round 1/2". When not running / no phase, returns
// "depth-N" alone.
func FormatTaskProgressLine(j TaskItem) string {
	parts := []string{fmt.Sprintf("depth-%d", j.Depth)}
	if j.ProgressPhase != "" {
		parts = append(parts, j.ProgressPhase)
		if j.ProgressDetail != "" {
			parts = append(parts, j.ProgressDetail)
		}
	}
	return strings.Join(parts, " · ")
}

// TaskTreePrefix returns the indent prefix for a tree row.
func TaskTreePrefix(level int, lastSibling bool) string {
	if level <= 0 {
		return ""
	}
	var b strings.Builder
	for i := 1; i < level; i++ {
		b.WriteString("│ ")
	}
	if lastSibling {
		b.WriteString("└─ ")
	} else {
		b.WriteString("├─ ")
	}
	return b.String()
}
