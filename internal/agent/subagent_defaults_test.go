package agent

import (
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/llm"
	"github.com/daniilperestoronin/ulmi/internal/taskmgr"
)

func TestApplyTaskDefaults_GradeUsesBackground(t *testing.T) {
	req := TaskRequest{Grade: true}
	applyTaskDefaults(&req)
	if !req.Background {
		t.Fatal("grade should default to background")
	}
}

func TestApplyTaskDefaults_WorktreeUsesBackground(t *testing.T) {
	req := TaskRequest{Worktree: true}
	applyTaskDefaults(&req)
	if !req.Background {
		t.Fatal("worktree should default to background")
	}
}

func TestApplyTaskDefaults_BackgroundByDefault(t *testing.T) {
	req := TaskRequest{Agent: "explore"}
	applyTaskDefaults(&req)
	if !req.Background {
		t.Fatal("explore should default to background")
	}
}

func TestApplyTaskDefaults_WaitForcesForeground(t *testing.T) {
	req := TaskRequest{Agent: "explore", Wait: true}
	applyTaskDefaults(&req)
	if req.Background {
		t.Fatal("wait:true should force foreground")
	}
}

func TestRuntime_applyTaskDefaults_AgentBackground(t *testing.T) {
	rt := NewRuntime(RuntimeConfig{
		Catalog: NewSubagentCatalog([]Def{{
			Name:       "async-bot",
			Subagent:   true,
			Background: true,
		}}),
	})
	req := TaskRequest{Agent: "async-bot"}
	rt.applyTaskDefaults(&req)
	if !req.Background {
		t.Fatal("agent with background:true should default to background")
	}
}

func TestRuntime_toRunRequest_PreservesDepthGradeWorktree(t *testing.T) {
	rt := NewRuntime(RuntimeConfig{Model: "mock/m"})
	got := rt.toRunRequest(TaskRequest{
		Prompt:     "do it",
		Agent:      "implementer",
		Depth:      2,
		Grade:      true,
		Worktree:   true,
		Background: true,
	})
	if got.Depth != 2 {
		t.Errorf("Depth = %d, want 2", got.Depth)
	}
	if !got.Grade {
		t.Error("Grade should be true")
	}
	if !got.Worktree {
		t.Error("Worktree should be true")
	}
	if got.WorktreePath != "" {
		t.Errorf("WorktreePath should be empty until execute creates it, got %q", got.WorktreePath)
	}
}

func TestRuntime_toRunRequest_IncludesResumeHistory(t *testing.T) {
	rt := NewRuntime(RuntimeConfig{Model: "mock/m"})
	raw, err := taskmgr.EncodeHistory([]llm.Message{{Role: llm.RoleUser, Content: "hi"}})
	if err != nil {
		t.Fatal(err)
	}
	got := rt.toRunRequest(TaskRequest{
		Prompt:        "continue",
		Agent:         "explore",
		Resume:        "abc",
		resumeHistory: raw,
		Wait:          true,
	})
	if got.HistoryJSON != raw {
		t.Fatalf("HistoryJSON = %q, want %q", got.HistoryJSON, raw)
	}
	if got.ResumeFrom != "abc" {
		t.Fatalf("ResumeFrom = %q", got.ResumeFrom)
	}
}
