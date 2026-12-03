package permission

import "sync"

// SessionGrants holds in-memory allow patterns for the current TUI session.
// Grants only suppress Ask, after config rules and the session-mode hard-gate.
type SessionGrants struct {
	mu     sync.RWMutex
	byTool map[string][]string // tool → patterns
}

// NewSessionGrants creates an empty grant store.
func NewSessionGrants() *SessionGrants {
	return &SessionGrants{byTool: make(map[string][]string)}
}

// Add records an allow pattern for tool. Empty tool or pattern is ignored.
// Duplicate patterns for the same tool are skipped.
func (g *SessionGrants) Add(tool, pattern string) {
	if g == nil || tool == "" || pattern == "" {
		return
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	for _, p := range g.byTool[tool] {
		if p == pattern {
			return
		}
	}
	g.byTool[tool] = append(g.byTool[tool], pattern)
}

// Allows reports whether any grant for tool matches subject.
func (g *SessionGrants) Allows(tool, subject string) bool {
	if g == nil || tool == "" || subject == "" {
		return false
	}
	g.mu.RLock()
	defer g.mu.RUnlock()
	for _, pattern := range g.byTool[tool] {
		if tool == "bash" {
			if simpleBashCommand(subject) && matchBashPattern(pattern, subject) {
				return true
			}
			continue
		}
		if matchPattern(pattern, subject) {
			return true
		}
	}
	return false
}
