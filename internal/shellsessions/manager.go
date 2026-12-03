// Package shellsessions tracks interactive bash / ! shell sessions for /ps.
package shellsessions

import (
	"sort"
	"strings"
	"sync"
	"time"
)

// Status is the lifecycle state of a shell session.
type Status string

// Shell session lifecycle states.
const (
	StatusRunning   Status = "running"
	StatusDone      Status = "done"
	StatusFailed    Status = "failed"
	StatusCancelled Status = "cancelled"
)

// Source identifies how the session was started.
type Source string

// How the shell session was started.
const (
	SourceAgent Source = "agent"
	SourceUser  Source = "user"
)

const (
	maxSessions    = 100
	maxOutputBytes = 256 * 1024
	peekTailLines  = 40
)

// Session describes one bash / ! shell invocation.
type Session struct {
	ID         string
	Command    string
	Shell      string
	PID        int
	Status     Status
	Source     Source
	StartedAt  time.Time
	FinishedAt time.Time
	ExitCode   int
	Output     string
	Error      string
}

// Manager is a process registry for shell sessions shown in /ps.
type Manager struct {
	mu       sync.RWMutex
	sessions map[string]*Session
	order    []string
}

// New creates an empty session manager.
func New() *Manager {
	return &Manager{sessions: make(map[string]*Session)}
}

// Start registers a new running session. ID should be the tool call ID.
func (m *Manager) Start(id, shell, command string, source Source) Session {
	m.mu.Lock()
	defer m.mu.Unlock()

	s := &Session{
		ID:        id,
		Command:   command,
		Shell:     shell,
		Status:    StatusRunning,
		Source:    source,
		StartedAt: time.Now(),
	}
	m.sessions[id] = s
	m.order = append(m.order, id)
	m.trimLocked()
	return *s
}

// SetPID records the OS process ID after spawn.
func (m *Manager) SetPID(id string, pid int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if s := m.sessions[id]; s != nil {
		s.PID = pid
	}
}

// AppendOutput appends a live output chunk, truncating from the front if needed.
func (m *Manager) AppendOutput(id, chunk string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s := m.sessions[id]
	if s == nil {
		return
	}
	s.Output += chunk
	if len(s.Output) > maxOutputBytes {
		s.Output = s.Output[len(s.Output)-maxOutputBytes:]
	}
}

// Finish marks a session completed.
func (m *Manager) Finish(id string, exitCode int, failed bool, errMsg string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s := m.sessions[id]
	if s == nil {
		return
	}
	s.FinishedAt = time.Now()
	s.ExitCode = exitCode
	s.Error = errMsg
	switch {
	case errMsg == "aborted by user" || exitCode == 130:
		s.Status = StatusCancelled
	case failed || exitCode != 0:
		s.Status = StatusFailed
	default:
		s.Status = StatusDone
	}
}

// Cancel marks a running session as cancelled (UI feedback before process exit).
func (m *Manager) Cancel(id string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s := m.sessions[id]
	if s == nil || s.Status != StatusRunning {
		return
	}
	s.Status = StatusCancelled
	s.FinishedAt = time.Now()
	s.ExitCode = 130
	s.Error = "aborted by user"
}

// Get returns a copy of the session, or false if missing.
func (m *Manager) Get(id string) (Session, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	s := m.sessions[id]
	if s == nil {
		return Session{}, false
	}
	return *s, true
}

// List returns sessions for /ps: running first, then newest finished.
func (m *Manager) List() []Session {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]Session, 0, len(m.order))
	for _, id := range m.order {
		if s := m.sessions[id]; s != nil {
			out = append(out, *s)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		ri := out[i].Status == StatusRunning
		rj := out[j].Status == StatusRunning
		if ri != rj {
			return ri
		}
		return out[i].StartedAt.After(out[j].StartedAt)
	})
	return out
}

// RunningCount returns the number of running sessions.
func (m *Manager) RunningCount() int {
	m.mu.RLock()
	defer m.mu.RUnlock()
	n := 0
	for _, s := range m.sessions {
		if s.Status == StatusRunning {
			n++
		}
	}
	return n
}

// Clear removes all sessions (e.g. on /new).
func (m *Manager) Clear() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sessions = make(map[string]*Session)
	m.order = nil
}

// peekOutput returns the last lines of session output for the peek view.
func peekOutput(s Session, maxLines int) string {
	if maxLines <= 0 {
		maxLines = peekTailLines
	}
	out := strings.TrimRight(s.Output, "\n")
	if out == "" {
		return ""
	}
	lines := strings.Split(out, "\n")
	if len(lines) > maxLines {
		lines = lines[len(lines)-maxLines:]
	}
	return strings.Join(lines, "\n")
}

// shortID returns a short display form of a session ID.
// Prefixed IDs like "user-shell-<uuid>" use the UUID suffix, not the prefix.
func shortID(id string) string {
	id = strings.TrimPrefix(id, "user-shell-")
	if len(id) <= 8 {
		return id
	}
	return id[:8]
}

// sourceLabel is a short source tag for list columns ("!" or "bash").
func sourceLabel(s Session) string {
	if s.Source == SourceUser {
		return "!"
	}
	return "bash"
}

// title returns a human-readable session title.
// Examples: "! zsh · sleep 60", "bash · go test ./...".
// maxCmd limits the command fragment (0 = no limit).
func title(s Session, maxCmd int) string {
	label := sourceLabel(s)
	shell := strings.TrimSpace(s.Shell)
	cmd := strings.Join(strings.Fields(s.Command), " ")
	if maxCmd > 0 && cmd != "" {
		r := []rune(cmd)
		if len(r) > maxCmd {
			cmd = string(r[:maxCmd-1]) + "…"
		}
	}
	switch {
	case shell != "" && cmd != "":
		return label + " " + shell + " · " + cmd
	case cmd != "":
		return label + " " + cmd
	case shell != "":
		return label + " " + shell
	default:
		return label
	}
}

// recentOutputLines returns up to n trailing non-empty output lines (Codex /ps style).
func recentOutputLines(s Session, n int) []string {
	if n <= 0 || strings.TrimSpace(s.Output) == "" {
		return nil
	}
	raw := strings.ReplaceAll(s.Output, "\r\n", "\n")
	raw = strings.ReplaceAll(raw, "\r", "\n")
	var lines []string
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimRight(line, " \t")
		if strings.TrimSpace(line) == "" {
			continue
		}
		lines = append(lines, line)
	}
	if len(lines) == 0 {
		return nil
	}
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return lines
}

func (m *Manager) trimLocked() {
	for len(m.order) > maxSessions {
		oldest := m.order[0]
		if s := m.sessions[oldest]; s != nil && s.Status == StatusRunning {
			// Keep running sessions; drop the oldest finished instead.
			dropIdx := -1
			for i, id := range m.order {
				if s := m.sessions[id]; s != nil && s.Status != StatusRunning {
					dropIdx = i
					break
				}
			}
			if dropIdx < 0 {
				return
			}
			dropID := m.order[dropIdx]
			delete(m.sessions, dropID)
			m.order = append(m.order[:dropIdx], m.order[dropIdx+1:]...)
			continue
		}
		delete(m.sessions, oldest)
		m.order = m.order[1:]
	}
}
