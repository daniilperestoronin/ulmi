package tui

import (
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/daniilperestoronin/ulmi/internal/permission"
	"github.com/daniilperestoronin/ulmi/internal/taskmgr"
	tuichrome "github.com/daniilperestoronin/ulmi/internal/tui/chrome"
	tuifocus "github.com/daniilperestoronin/ulmi/internal/tui/focus"
	tuioverlay "github.com/daniilperestoronin/ulmi/internal/tui/overlay"
	tuiperm "github.com/daniilperestoronin/ulmi/internal/tui/perm"
	"github.com/daniilperestoronin/ulmi/internal/tui/proj"
	tuisess "github.com/daniilperestoronin/ulmi/internal/tui/sess"
	tuiops "github.com/daniilperestoronin/ulmi/internal/tui/ui/ops"
)

// updateTaskControls handles sub-agent task lifecycle actions from the overlay.
func updateTaskControls(a App, msg tea.Msg) (tea.Model, tea.Cmd, bool) {
	switch msg := msg.(type) {
	case tuiops.TasksClosedMsg:
		a.overlay.CloseTasks()
		a.chrome.TasksGlobal = false
		if a.chrome.ShowTaskPanel {
			refreshTaskPanel(a)
		}
		a = a.relayout()
		return a, nil, true
	case tuiops.TaskStopMsg:
		if a.deps.taskMgr != nil {
			a.deps.taskMgr.Abort(a.Context(), msg.ID)
		}
		return a, nil, true
	case tuiops.TaskAbortMsg:
		if a.deps.taskMgr != nil {
			a.deps.taskMgr.Abort(a.Context(), msg.ID)
		}
		return a, nil, true
	case tuiops.TaskCancelMsg:
		a = handleTaskCancel(a, msg)
		return a, nil, true
	case tuiops.TaskRefreshMsg:
		return handled(refreshTasksOverlay(a))
	case tuiops.TaskSteerMsg:
		a = handleTaskSteer(a, msg)
		return a, nil, true
	case tuiops.TaskResumeMsg:
		return handled(handleTaskResume(a, msg))
	}
	return a, nil, false
}

// handleTaskCancel requests cancellation of a background job and notes it in the
// focused session when applicable.
var handleTaskCancel = func(a App, msg tuiops.TaskCancelMsg) App {
	if a.deps.taskMgr == nil {
		return a
	}
	if err := a.deps.taskMgr.Cancel(a.Context(), msg.ID, msg.Reason); err != nil {
		a.chat.AddMessage("tool", proj.CancelFailed(msg.ID, err))
		return a
	}
	if a.focus.Active() && a.focus.JobID == msg.ID {
		a.focus.Chat.AddMessage("tool", proj.CancelRequested)
	}
	return a
}

// handleTaskSteer forwards a steer message to a background job.
var handleTaskSteer = func(a App, msg tuiops.TaskSteerMsg) App {
	if a.deps.taskMgr == nil {
		return a
	}
	if err := a.deps.taskMgr.Steer(a.Context(), msg.ID, msg.Text); err != nil {
		a.focus.NoticeChat(msg.ID, &a.chat).AddMessage("tool", proj.SteerFailed(msg.ID, err))
		return a
	}
	if a.focus.Active() && a.focus.JobID == msg.ID {
		a.focus.Chat.AddMessage("user", msg.Text)
	}
	return a
}

// updateTaskEvents handles background task events and tool-progress notices.
func updateTaskEvents(a App, msg tea.Msg) (tea.Model, tea.Cmd, bool) {
	switch msg := msg.(type) {
	case tuiops.TaskEventMsg:
		return handled(handleTaskEvent(a, msg))

	case toolProgressMsg:
		if a.turn.Stream.ToolRunning {
			a.chat.SetToolRunning(true, proj.ToolProgress(msg.Phase, msg.Detail))
		}
		return a, a.turn.ToolListenCmd(), true

	case toolSoftTimeoutMsg:
		if a.turn.Stream.ToolRunning && !a.turn.Stream.ToolRunningSoft {
			a.turn.Stream.ToolRunningSoft = true
			a.chat.AddMessage("tool", tuichrome.SoftTimeoutNotice(a.bash.Terminal != nil && a.bash.Terminal.IsRunning()))
		}
		return a, nil, true

	case batchDoneMsg:
		a.chat.AddMessage("tool", proj.BatchCompletePrefix+msg.Summary)
		return a, nil, true
	}
	return a, nil, false
}

// handleTaskEvent applies a background task event: refreshing the overlay and
// focused session, updating the status bar, and scheduling follow-up commands.
var handleTaskEvent = func(a App, msg tuiops.TaskEventMsg) (tea.Model, tea.Cmd) {
	var cmds []tea.Cmd
	if cmd := a.overlay.ForwardIfShowing(tuioverlay.Tasks, msg); cmd != nil {
		cmds = append(cmds, cmd)
	}
	a = applyTaskEventNotify(a, msg.Event)
	if a.focus.Active() && msg.Event.Job.ID == a.focus.JobID {
		a = refreshFocusedSession(a)
		a = a.relayout()
	}
	a = updateSubagentStatusBar(a)
	cmds = append(cmds, taskListenCmd(a.chrome.TaskEvents))
	cmds = append(cmds, a.chrome.FollowupCmds()...)
	if resumed, cmd, ok := tryDeliverSubagentResume(a); ok {
		a = resumed
		if cmd != nil {
			cmds = append(cmds, cmd)
		}
	}
	return a, tea.Batch(cmds...)
}

// WithAskBridge attaches the permission ask bridge for background sub-agents.
func WithAskBridge(b *permission.AskBridge) Option {
	return func(a *App) { a.perm.AskBridge = b }
}

var applySubagentAsk = func(a App, msg subagentAskMsg) App {
	a.perm.PendingSubAsk = &msg.Req
	a.overlay.OpenConfirm(newConfirmViewForAgent(a,
		msg.Req.Agent, msg.Req.ToolName, msg.Req.Subject, 0,
	))
	return a.relayout()
}

var replyPendingSubAsk = func(a App, allow bool) App {
	if a.perm.PendingSubAsk == nil {
		return a
	}
	a.perm.PendingSubAsk.Reply(allow)
	a.perm.PendingSubAsk = nil
	return a
}

var handleTaskPanelToggle = func(a App) (tea.Model, tea.Cmd) {
	if a.chrome.ShowTaskPanel {
		restore := a.chrome.CloseTaskPanel(a.turn.Queue.Len())
		var cmd tea.Cmd
		if restore {
			a, cmd = setChromeFocus(a, tuichrome.FocusComposer)
		}
		return a.relayout(), cmd
	}
	refreshTaskPanel(a)
	if len(a.chrome.TaskPanel.Jobs()) == 0 {
		return overlayCmds.Tasks(a)
	}
	a.chrome.ShowTaskPanel = true
	a.chrome.SyncPanelFocus(a.turn.Queue.Len())
	return a.relayout(), nil
}

var refreshTaskPanel = func(a App) {
	a.chrome.SetTaskJobs(proj.TaskPanelJobs(a.deps.taskMgr), a.width, a.turn.Queue.Len())
}

var applyTaskEventNotify = func(a App, ev tuiops.TaskEvent) App {
	out := a.chrome.ApplyTaskEvent(&a.chat, ev, tuichrome.TaskEventApply{
		ShortID: proj.ShortID(ev.Job.ID), Width: a.width, QueueLen: a.turn.Queue.Len(),
		Jobs: proj.TaskPanelJobs(a.deps.taskMgr), Budget: proj.TokenBudget(a.deps.taskMgr),
	})
	if out.Relayout {
		a = a.relayout()
	}
	if out.Rollup {
		a = rollupSubagentUsage(a, ev.Job)
	}
	if len(out.Wave) > 0 {
		a = applySubagentWaveComplete(a, out.Wave)
	}
	return a
}

var ensureAskListen = func(a App) tea.Cmd {
	if a.perm.AskBridge == nil {
		return nil
	}
	return tuiperm.AskListenCmd(a.perm.AskBridge.Requests())
}

// openSessionFocus enters the full-screen Session view for job id.
// The main chat/composer stay intact underneath; Esc restores them.
var openSessionFocus = func(a App, id string) (App, tea.Cmd) {
	job, ok := lookupFocusJob(a, id)
	if !ok {
		return a.applyFocusOutcome(tuifocus.NotFound(fmt.Sprintf("⚠  Job %s not found", proj.ShortID(id))))
	}
	a.overlay.CloseTasks()
	a.chrome.TasksGlobal = false
	a.focus.Enter(job, a.status.Dir, a.chat.ToolOutputCompact())
	a.focus.Input.SetHistoryNavigator(a.promptHist.Nav)
	a = syncFocusedSession(a, job)
	a, _ = setChromeFocus(a, tuichrome.FocusComposer)
	a, _ = a.applyFocusOutcome(tuifocus.NeedRelayout())
	var cmds []tea.Cmd
	if cmd := a.focus.Input.Focus(); cmd != nil {
		cmds = append(cmds, cmd)
	}
	return a, tea.Batch(cmds...)
}

// closeSessionFocus returns to the main session layout.
var closeSessionFocus = func(a App) (App, tea.Cmd) {
	a.focus.Reset()
	return a.applyFocusOutcome(tuifocus.Closed())
}

var syncFocusedSession = func(a App, job tuiops.TaskItem) App {
	a.focus.SyncChat(job)
	a, _ = a.applyFocusOutcome(tuifocus.Breadcrumb(tuifocus.FormatBar(focusJobList(a), job)))
	return a
}

var refreshFocusedSession = func(a App) App {
	if !a.focus.Active() {
		return a
	}
	job, ok := lookupFocusJob(a, a.focus.JobID)
	if !ok {
		return a
	}
	return syncFocusedSession(a, job)
}

var lookupFocusJob = func(a App, id string) (tuiops.TaskItem, bool) {
	return proj.LookupFocusJob(a.Context(), id, a.deps.taskMgr, a.sess.Store, a.chrome.TaskItems())
}

var focusJobList = func(a App) []tuiops.TaskItem {
	return proj.FocusJobList(a.deps.taskMgr, a.chrome.TaskItems())
}

var handleSessionFocusSend = func(a App, text string) (tea.Model, tea.Cmd) {
	job, ok := lookupFocusJob(a, a.focus.JobID)
	cmd, notice := a.focus.Send(text, tuifocus.JobRunning(job, ok), tuifocus.JobResumable(job, ok))
	if notice != "" {
		a.focus.Chat.AddMessage("tool", notice)
	}
	return a, cmd
}

// applyFocusOutcome is the named chrome-apply point for focus.Outcome.
// Focus never takes App; notices, breadcrumb, and layout stay here.
func (a App) applyFocusOutcome(out FocusOutcome) (App, tea.Cmd) {
	if out.ParentNotice != "" {
		a.chat.AddMessage("tool", out.ParentNotice)
	}
	if out.ClearBreadcrumb {
		a.status.FocusBreadcrumb = ""
	}
	if out.StatusBreadcrumb != "" {
		a.status.FocusBreadcrumb = out.StatusBreadcrumb
	}
	if out.Relayout {
		a = a.relayout()
	}
	var cmd tea.Cmd
	if out.RestoreComposer {
		cmd = a.input.Focus()
	}
	if out.Cmd != nil {
		cmd = tea.Batch(cmd, out.Cmd)
	}
	return a, cmd
}

var refreshTasksOverlay = func(a App) (tea.Model, tea.Cmd) {
	if a.chrome.TasksGlobal {
		return refreshAgentsDispatcher(a)
	}
	if a.deps.taskMgr != nil {
		a.overlay.TasksView.SetJobs(proj.TaskItemsFromJobs(a.deps.taskMgr.List()))
	}
	return a, nil
}

var handleBatchSlash = func(a App, text string) (tea.Model, tea.Cmd) {
	if a.deps.taskMgr == nil {
		a.chat.AddMessage("tool", proj.ManagerUnavailable)
		return a, nil
	}
	args := proj.ParseBatchArgs(text)
	if args.Agent == "" || args.Prompt == "" {
		a.chat.AddMessage("tool", proj.BatchUsageError)
		return a, nil
	}
	ctx := tuisess.Or(a.turn.Stream.Ctx, a.Context())
	notice, cmd, err := proj.StartBatch(ctx, a.deps.taskMgr, a.sess.ID, args)
	if err != nil {
		a.chat.AddMessage("tool", fmt.Sprintf("⚠  %v", err))
		return a, nil
	}
	a.chat.AddMessage("tool", notice)
	return a, cmd
}

var handleTaskResume = func(a App, msg tuiops.TaskResumeMsg) (tea.Model, tea.Cmd) {
	if a.deps.taskMgr == nil {
		a.chat.AddMessage("tool", proj.ManagerUnavailable)
		return a, nil
	}
	src, ok := lookupFocusJob(a, msg.ID)
	if !ok {
		a.chat.AddMessage("tool", proj.JobNotFound(msg.ID))
		return a, nil
	}
	if !proj.CanResume(src.Status) {
		a.focus.NoticeAny(&a.chat).AddMessage("tool", proj.CannotResume(src.ID, string(src.Status)))
		return a, nil
	}
	job, err := proj.ResumeEnqueue(tuisess.Or(a.turn.Stream.Ctx, a.Context()), a.deps.taskMgr, src, msg.Prompt, a.sess.ID)
	if err != nil {
		a.focus.NoticeAny(&a.chat).AddMessage("tool", proj.ResumeFailed(err))
		return a, nil
	}
	a.chat.AddMessage("tool", proj.Resumed(src.ID, job.ID))
	return openSessionFocus(a, job.ID)
}

func taskListenCmd(events <-chan tea.Msg) tea.Cmd {
	return tuichrome.TaskListenCmd(events)
}

var openAgentsDispatcher = func(a App) App {
	a.overlay.OpenGlobalTasks(proj.TaskItemsFromJobs(collectGlobalJobs(a)), a.width, a.height)
	a.chrome.TasksGlobal = true
	return a
}

var refreshAgentsDispatcher = func(a App) (tea.Model, tea.Cmd) {
	a.overlay.TasksView.SetJobs(proj.TaskItemsFromJobs(collectGlobalJobs(a)))
	a.overlay.TasksView.SetGlobal(true)
	return a, nil
}

var collectGlobalJobs = func(a App) []taskmgr.Job {
	return proj.CollectGlobalJobs(a.Context(), a.sess.Store, proj.LiveJobs(a.deps.taskMgr))
}

var handleAttachSlash = func(a App, text string) (App, tea.Cmd) {
	_, args, _ := slashRegistry(a).ParseWithArgs(text)
	id := strings.TrimSpace(args)
	if id == "" {
		a.chat.AddMessage("tool", proj.AttachUsage)
		return a, nil
	}
	job, err := resolveJobAnywhere(a, id)
	if err != nil {
		a.chat.AddMessage("tool", fmt.Sprintf("⚠  %v", err))
		return a, nil
	}
	return openSessionFocus(a, job.ID)
}

var resolveJobAnywhere = func(a App, prefix string) (taskmgr.Job, error) {
	return proj.ResolveJob(a.Context(), a.deps.taskMgr, a.sess.Store, prefix)
}

var handleExportSubtaskSlash = func(a App, text string) App {
	_, args, _ := slashRegistry(a).ParseWithArgs(text)
	id := strings.TrimSpace(args)
	if id == "" {
		a.chat.AddMessage("tool", proj.ExportSubtaskUsage)
		return a
	}
	job, err := resolveJobAnywhere(a, id)
	if err != nil {
		a.chat.AddMessage("tool", fmt.Sprintf("⚠  %v", err))
		return a
	}
	path, err := proj.WriteSubtaskExport(job, time.Now())
	if err != nil {
		a.chat.AddMessage("tool", fmt.Sprintf("⚠  export: %v", err))
		return a
	}
	a.chat.AddMessage("tool", proj.ExportedSubtask(path))
	return a
}
