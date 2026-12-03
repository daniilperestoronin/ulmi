package taskmgr

import (
	"fmt"
	"strings"
)

// TreeEntry is a job positioned in a parent/child tree for dashboard display.
type TreeEntry struct {
	Job         Job
	Level       int  // indent level (0 = top-level under main)
	Descendants int  // count of nested jobs under this node
	LastSibling bool // true when this node is the last child of its parent
}

// BuildTree returns jobs in pre-order tree walk. Orphans (missing parent) become roots.
// Sibling order follows the input slice order (creation order from Manager.List).
func BuildTree(jobs []Job) []TreeEntry {
	if len(jobs) == 0 {
		return nil
	}

	byID := make(map[string]Job, len(jobs))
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

	var out []TreeEntry
	var walk func(id string, level int, last bool)
	walk = func(id string, level int, last bool) {
		kids := children[id]
		out = append(out, TreeEntry{
			Job:         byID[id],
			Level:       level,
			Descendants: countDescendants(id, children),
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

func countDescendants(id string, children map[string][]string) int {
	n := 0
	for _, cid := range children[id] {
		n++
		n += countDescendants(cid, children)
	}
	return n
}

// Breadcrumb returns a path like "main › explore › verifier" for the job chain.
func Breadcrumb(jobs []Job, id string) string {
	if id == "" {
		return "main"
	}
	byID := make(map[string]Job, len(jobs))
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
	// agents is leaf→root; reverse to root→leaf.
	for i, j := 0, len(agents)-1; i < j; i, j = i+1, j-1 {
		agents[i], agents[j] = agents[j], agents[i]
	}
	if len(agents) == 0 {
		return "main"
	}
	return "main › " + strings.Join(agents, " › ")
}

// FormatProgressLine returns a depth-aware progress string, e.g.
// "depth-2 · verifying · round 1/2". When not running / no phase, returns
// "depth-N" alone.
func FormatProgressLine(j Job) string {
	var parts []string
	parts = append(parts, fmt.Sprintf("depth-%d", j.Depth))
	if j.ProgressPhase != "" {
		parts = append(parts, j.ProgressPhase)
		if j.ProgressDetail != "" {
			parts = append(parts, j.ProgressDetail)
		}
	}
	return strings.Join(parts, " · ")
}

// TreePrefix returns the indent prefix for a tree row.
// level 0 is empty; deeper levels use "│ " guides and "├─ "/"└─ " branches.
func TreePrefix(level int, lastSibling bool) string {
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
