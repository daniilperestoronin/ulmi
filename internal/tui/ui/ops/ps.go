package ops

import (
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/daniilperestoronin/ulmi/internal/theme"
)

// PsClosedMsg is emitted when the /ps overlay is dismissed.
type PsClosedMsg struct{}

// PsKillMsg requests cancellation of a running shell session.
type PsKillMsg struct{ ID string }

// PsRefreshMsg requests a refresh of the session list.
type PsRefreshMsg struct{}

// PsInputMsg forwards keyboard bytes to an attached shell session's PTY.
type PsInputMsg struct {
	ID   string
	Data []byte
}

// PsModel is the /ps overlay for listing and attaching to shell sessions.
// List rendering lives in ps_list.go; attach/peek in ps_attach.go.
type PsModel struct {
	sessions    []ShellItem
	cursor      int
	width       int
	height      int
	mode        psViewMode
	attachDraft string // local echo of the current stdin line while attached
}

type psViewMode int

const (
	psModeList psViewMode = iota
	psModePeek
	psModeAttach
)

// NewPsModel creates the shells overlay from current sessions.
func NewPsModel(sessions []ShellItem) PsModel {
	return PsModel{sessions: sessions, mode: psModeList}
}

// SetSize updates overlay dimensions.
func (m *PsModel) SetSize(w, h int) {
	m.width = w
	m.height = h
}

// SetSessions replaces the session list.
func (m *PsModel) SetSessions(sessions []ShellItem) {
	m.sessions = sessions
	if m.cursor >= len(m.sessions) {
		m.cursor = psMax(0, len(m.sessions)-1)
	}
	// Drop local echo once PTY output has caught up (avoids wipe on Enter).
	if m.mode == psModeAttach && m.attachDraft != "" {
		if s := m.selected(); s != nil && attachDraftCaughtUp(s.Output, m.attachDraft) {
			m.attachDraft = ""
		}
	}
}

// Init satisfies tea.Model.
func (m PsModel) Init() tea.Cmd { return nil }

// Update handles navigation and attach stdin forwarding.
func (m PsModel) Update(msg tea.Msg) (PsModel, tea.Cmd) {
	kp, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return m, nil
	}
	switch m.mode {
	case psModeAttach:
		return m.updateAttach(kp)
	case psModePeek:
		return m.updatePeek(kp)
	default:
		return m.updateList(kp)
	}
}

func (m PsModel) selected() *ShellItem {
	if m.cursor >= 0 && m.cursor < len(m.sessions) {
		s := m.sessions[m.cursor]
		return &s
	}
	return nil
}

// View renders the /ps overlay.
func (m PsModel) View(th theme.Theme) string {
	switch m.mode {
	case psModeAttach:
		return m.viewAttach(th)
	case psModePeek:
		return m.viewPeek(th)
	default:
		return m.viewList(th)
	}
}

func psStatusColor(th theme.Theme, status string) string {
	t := th
	switch status {
	case ShellRunning:
		return t.Info
	case ShellDone:
		return t.Success
	case ShellFailed, ShellCancelled:
		return t.Error
	default:
		return t.Muted
	}
}

func psElapsed(s ShellItem) string {
	end := time.Now()
	if !s.FinishedAt.IsZero() {
		end = s.FinishedAt
	}
	if s.StartedAt.IsZero() {
		return ""
	}
	d := end.Sub(s.StartedAt).Round(time.Second)
	if d < time.Second {
		return "0s"
	}
	return d.String()
}

func psMax(a, b int) int {
	if a > b {
		return a
	}
	return b
}
