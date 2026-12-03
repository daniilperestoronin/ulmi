package ops

import (
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/daniilperestoronin/ulmi/internal/tui/ui/status"
)

const (
	taskPeekLines    = 8
	taskAttachInputH = 2
)

// TasksClosedMsg is emitted when the tasks overlay is dismissed.
type TasksClosedMsg struct{}

// TaskStopMsg requests a hard abort of a background sub-agent job (legacy).
type TaskStopMsg struct{ ID string }

// TaskAbortMsg hard-kills a running sub-agent job.
type TaskAbortMsg struct{ ID string }

// TaskCancelMsg requests a graceful cancel with an optional reason.
type TaskCancelMsg struct {
	ID     string
	Reason string
}

// TaskRefreshMsg requests a refresh of the tasks list.
type TaskRefreshMsg struct{}

// TaskSteerMsg sends a follow-up message to a running sub-agent.
type TaskSteerMsg struct {
	ID   string
	Text string
}

// TaskResumeMsg continues a terminal sub-agent job with a new prompt and
// preserved LLM history (background enqueue + Session view).
type TaskResumeMsg struct {
	ID     string
	Prompt string
}

// TaskEventMsg delivers a sub-agent lifecycle event from the task manager.
type TaskEventMsg struct {
	Event TaskEvent
}

// TasksModel is a full-screen overlay for monitoring sub-agent jobs.
type TasksModel struct {
	jobs         []TaskItem
	cursor       int
	width        int
	height       int
	mode         tasksViewMode
	attachScroll int
	steerDraft   string
	global       bool // true for /agents cross-session board
}

type tasksViewMode int

const (
	tasksModeList tasksViewMode = iota
	tasksModeDetail
	tasksModePeek
	tasksModeAttach
)

// NewTasksModel creates the tasks overlay from current jobs.
func NewTasksModel(jobs []TaskItem) TasksModel {
	return TasksModel{jobs: jobs, mode: tasksModeList}
}

// SetSize updates overlay dimensions.
func (m *TasksModel) SetSize(w, h int) {
	m.width = w
	m.height = h
}

// SetJobs replaces the job list.
func (m *TasksModel) SetJobs(jobs []TaskItem) {
	m.jobs = jobs
	tree := BuildTaskTree(m.jobs)
	if m.cursor >= len(tree) {
		m.cursor = max(0, len(tree)-1)
	}
}

// SetGlobal marks the overlay as the cross-session /agents board.
func (m *TasksModel) SetGlobal(v bool) { m.global = v }

// OpenAttach selects job id and switches to attach mode. Returns false if missing.
func (m *TasksModel) OpenAttach(id string) bool {
	tree := BuildTaskTree(m.jobs)
	for i, n := range tree {
		if n.Job.ID == id {
			m.cursor = i
			m.mode = tasksModeAttach
			m.attachScroll = 0
			m.steerDraft = ""
			return true
		}
	}
	return false
}

// Init satisfies tea.Model.
func (m TasksModel) Init() tea.Cmd { return nil }

// Update handles navigation and actions.
func (m TasksModel) Update(msg tea.Msg) (TasksModel, tea.Cmd) {
	if ev, ok := msg.(TaskEventMsg); ok {
		m.applyEvent(ev.Event)
		return m, nil
	}

	kp, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return m, nil
	}

	switch m.mode {
	case tasksModeAttach:
		return m.updateAttach(kp)
	case tasksModePeek:
		return m.updatePeek(kp)
	case tasksModeDetail:
		return m.updateDetail(kp)
	default:
		return m.updateList(kp)
	}
}

func (m TasksModel) updateList(kp tea.KeyPressMsg) (TasksModel, tea.Cmd) {
	tree := BuildTaskTree(m.jobs)
	switch kp.String() {
	case "esc", "q", "ctrl+c":
		return m, func() tea.Msg { return TasksClosedMsg{} }
	case "up", "k":
		if m.cursor > 0 {
			m.cursor--
		}
	case "down", "j":
		if m.cursor < len(tree)-1 {
			m.cursor++
		}
	case "enter", "l":
		if j := m.selectedJob(); j != nil {
			id := j.ID
			return m, func() tea.Msg { return status.TaskOpenSessionMsg{ID: id} }
		}
	case " ", "space":
		if len(tree) > 0 {
			m.mode = tasksModePeek
		}
	case "i":
		if len(tree) > 0 {
			m.mode = tasksModeDetail
		}
	case "x":
		if j := m.selectedJob(); j != nil && j.Status == TaskRunning {
			id := j.ID
			return m, func() tea.Msg { return TaskStopMsg{ID: id} }
		}
	case "r":
		return m, func() tea.Msg { return TaskRefreshMsg{} }
	case "R":
		if j := m.selectedJob(); j != nil {
			switch j.Status {
			case TaskDone, TaskFailed, TaskCancelled:
				id := j.ID
				return m, func() tea.Msg { return status.TaskOpenSessionMsg{ID: id} }
			}
		}
	}
	return m, nil
}

func (m TasksModel) updatePeek(kp tea.KeyPressMsg) (TasksModel, tea.Cmd) {
	switch kp.String() {
	case "esc", "q", "h", " ", "space":
		m.mode = tasksModeList
		return m, nil
	case "enter", "l":
		if j := m.selectedJob(); j != nil {
			id := j.ID
			return m, func() tea.Msg { return status.TaskOpenSessionMsg{ID: id} }
		}
		return m, nil
	case "x":
		if j := m.selectedJob(); j != nil && j.Status == TaskRunning {
			id := j.ID
			return m, func() tea.Msg { return TaskStopMsg{ID: id} }
		}
	}
	return m, nil
}

func (m TasksModel) updateAttach(kp tea.KeyPressMsg) (TasksModel, tea.Cmd) { //nolint:cyclop // attach-mode key dispatch
	j := m.selectedJob()
	switch kp.String() {
	case "esc", "q", "h":
		m.mode = tasksModeList
		m.steerDraft = ""
		return m, nil
	case " ", "space":
		m.mode = tasksModePeek
		m.steerDraft = ""
		return m, nil
	case "up", "k":
		if m.attachScroll > 0 {
			m.attachScroll--
		}
	case "down", "j":
		maxScroll := m.maxAttachScroll()
		if m.attachScroll < maxScroll {
			m.attachScroll++
		}
	case "x":
		if m.steerDraft == "" {
			if j != nil && j.Status == TaskRunning {
				id := j.ID
				return m, func() tea.Msg { return TaskStopMsg{ID: id} }
			}
			break
		}
		m.steerDraft += "x"
	case "backspace", "ctrl+h":
		if len(m.steerDraft) > 0 {
			m.steerDraft = m.steerDraft[:len(m.steerDraft)-1]
		}
	case "enter":
		if j == nil {
			return m, nil
		}
		text := strings.TrimSpace(m.steerDraft)
		if text == "" {
			return m, nil
		}
		id := j.ID
		m.steerDraft = ""
		switch j.Status {
		case TaskDone, TaskFailed, TaskCancelled:
			return m, func() tea.Msg { return TaskResumeMsg{ID: id, Prompt: text} }
		default:
			return m, func() tea.Msg { return TaskSteerMsg{ID: id, Text: text} }
		}
	default:
		if kp.Text != "" && len(kp.Text) == 1 {
			m.steerDraft += kp.Text
		}
	}
	return m, nil
}

func (m TasksModel) updateDetail(kp tea.KeyPressMsg) (TasksModel, tea.Cmd) {
	switch kp.String() {
	case "esc", "q", "h":
		m.mode = tasksModeList
		return m, nil
	case "enter", "l":
		if j := m.selectedJob(); j != nil {
			id := j.ID
			return m, func() tea.Msg { return status.TaskOpenSessionMsg{ID: id} }
		}
		return m, nil
	case "x":
		if j := m.selectedJob(); j != nil && j.Status == TaskRunning {
			id := j.ID
			return m, func() tea.Msg { return TaskStopMsg{ID: id} }
		}
	}
	return m, nil
}

func (m *TasksModel) applyEvent(ev TaskEvent) {
	followBottom := false
	if m.mode == tasksModeAttach {
		followBottom = m.attachScroll >= m.maxAttachScroll()
	}
	found := false
	for i, j := range m.jobs {
		if j.ID == ev.Job.ID {
			updated := ev.Job
			if ev.Kind == "progress" {
				updated.ProgressPhase = ev.Phase
				updated.ProgressDetail = ev.Detail
			}
			if ev.Kind == "live" {
				updated.Transcript = ev.Job.Transcript
			}
			m.jobs[i] = updated
			found = true
			break
		}
	}
	if !found {
		m.jobs = append(m.jobs, ev.Job)
	}
	if followBottom {
		m.attachScroll = m.maxAttachScroll()
	}
}

func (m TasksModel) selectedJob() *TaskItem {
	tree := BuildTaskTree(m.jobs)
	if m.cursor >= 0 && m.cursor < len(tree) {
		j := tree[m.cursor].Job
		return &j
	}
	return nil
}
