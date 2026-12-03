package ops

import (
	"strings"
	"time"
)

// Shell session statuses matching the shellsessions engine strings.
const (
	ShellRunning   = "running"
	ShellDone      = "done"
	ShellFailed    = "failed"
	ShellCancelled = "cancelled"
)

// How the session was started (user "!" vs agent bash).
const (
	ShellSourceAgent = "agent"
	ShellSourceUser  = "user"
)

// ShellItem is the views projection of a bash / ! session for /ps.
type ShellItem struct {
	ID         string
	Command    string
	Shell      string
	PID        int
	Status     string
	Source     string
	StartedAt  time.Time
	FinishedAt time.Time
	ExitCode   int
	Output     string
	Error      string
}

// ShellSourceLabel is a short source tag for list columns ("!" or "bash").
func ShellSourceLabel(s ShellItem) string {
	if s.Source == ShellSourceUser {
		return "!"
	}
	return "bash"
}

// ShellTitle returns a human-readable session title.
func ShellTitle(s ShellItem, maxCmd int) string {
	label := ShellSourceLabel(s)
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

// ShellRecentOutputLines returns up to n trailing non-empty output lines.
func ShellRecentOutputLines(s ShellItem, n int) []string {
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

// EncodePtyKey maps a Bubble Tea key name to bytes for a PTY slave.
// It returns nil when the key should be ignored.
func EncodePtyKey(key string) []byte {
	switch key {
	case "ctrl+c":
		return []byte{0x03}
	case "ctrl+d":
		return []byte{0x04}
	case "ctrl+z":
		return []byte{0x1a}
	case "enter":
		return []byte{'\n'}
	case "tab":
		return []byte{'\t'}
	case "backspace":
		return []byte{0x7f}
	case "up":
		return []byte{0x1b, '[', 'A'}
	case "down":
		return []byte{0x1b, '[', 'B'}
	case "right":
		return []byte{0x1b, '[', 'C'}
	case "left":
		return []byte{0x1b, '[', 'D'}
	default:
		if len(key) == 1 {
			return []byte(key)
		}
		return nil
	}
}
