package taskmgr

import (
	"slices"

	"github.com/daniilperestoronin/ulmi/internal/session"
)

func jobToSubtask(j *Job) *session.Subtask {
	st := &session.Subtask{
		ID:           j.ID,
		Description:  j.Description,
		Agent:        j.Agent,
		Model:        j.Model,
		Prompt:       j.Prompt,
		Status:       string(j.Status),
		Background:   j.Background,
		StartedAt:    j.StartedAt,
		FinishedAt:   j.FinishedAt,
		Result:       j.Result,
		Error:        j.Error,
		SessionID:    j.SessionID,
		WorktreePath: j.WorktreePath,
		ParentID:     j.ParentID,
		ParentJobID:  j.ParentJobID,
		Depth:        j.Depth,
		InputTokens:  j.InputTokens,
		OutputTokens: j.OutputTokens,
		HistoryJSON:  j.HistoryJSON,
	}
	if len(j.Transcript) > 0 {
		tr := &Transcript{entries: slices.Clone(j.Transcript)}
		if raw, err := tr.ToJSON(); err == nil {
			st.MessagesJSON = raw
		}
	}
	return st
}

func subtaskToJob(st *session.Subtask) Job {
	if st == nil {
		return Job{}
	}
	status := Status(st.Status)
	errText := st.Error
	if status == StatusRunning || status == StatusPending {
		switch {
		case errText != "":
			// Terminal error was recorded but status was not flushed (e.g. canceled persist).
			status = StatusFailed
		default:
			status = StatusCancelled
			errText = "interrupted (session ended before completion)"
		}
	}
	job := Job{
		ID:           st.ID,
		Description:  st.Description,
		Agent:        st.Agent,
		Model:        st.Model,
		Prompt:       st.Prompt,
		Status:       status,
		Background:   st.Background,
		StartedAt:    st.StartedAt,
		FinishedAt:   st.FinishedAt,
		Result:       st.Result,
		Error:        errText,
		SessionID:    st.SessionID,
		WorktreePath: st.WorktreePath,
		ParentID:     st.ParentID,
		ParentJobID:  st.ParentJobID,
		Depth:        st.Depth,
		InputTokens:  st.InputTokens,
		OutputTokens: st.OutputTokens,
		HistoryJSON:  st.HistoryJSON,
	}
	if tr, err := FromJSON(st.MessagesJSON); err == nil {
		job.Transcript = tr.Entries()
	}
	return job
}

// JobFromSubtask converts a persisted subtask into an in-memory Job.
func JobFromSubtask(st *session.Subtask) Job { return subtaskToJob(st) }

// JobToSubtask converts a Job into a Subtask for export/persistence helpers.
func JobToSubtask(j Job) *session.Subtask { return jobToSubtask(&j) }
