package agent_test

import (
	"context"
	"strings"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/agent"
	"github.com/daniilperestoronin/ulmi/internal/llm"
	"github.com/daniilperestoronin/ulmi/internal/taskmgr"
	"github.com/daniilperestoronin/ulmi/internal/tool"
)

// capturingProvider records the Messages length of each Send call.
type capturingProvider struct {
	msgLens []int
}

func (p *capturingProvider) ID() string          { return "cap" }
func (p *capturingProvider) SupportsTools() bool { return true }
func (p *capturingProvider) Stream(context.Context, *llm.Request) (llm.StreamIterator, error) {
	return nil, nil
}
func (p *capturingProvider) Send(_ context.Context, req *llm.Request) (*llm.Response, error) {
	if req != nil {
		p.msgLens = append(p.msgLens, len(req.Messages))
	}
	return &llm.Response{Content: "continued"}, nil
}

func TestRuntime_Resume_RestoresHistoryAndRunsForeground(t *testing.T) {
	finisher := &capturingProvider{}
	rt := agent.NewRuntime(agent.RuntimeConfig{
		Provider: finisher,
		Model:    "mock/m",
		AllTools: tool.NewRegistry(),
		Catalog:  agent.NewSubagentCatalog(nil),
	})
	mgr := taskmgr.New(rt.TaskManagerRunner())
	rt.SetTaskManager(mgr)

	result, err := rt.Run(context.Background(), agent.TaskRequest{
		Prompt: "start",
		Agent:  "explore",
		Wait:   true,
	})
	if err != nil {
		t.Fatalf("initial run: %v", err)
	}
	if result != "continued" {
		t.Fatalf("result = %q", result)
	}
	jobs := mgr.List()
	if len(jobs) != 1 {
		t.Fatalf("jobs = %d", len(jobs))
	}
	src := jobs[0]
	if src.HistoryJSON == "" || src.HistoryJSON == "[]" {
		t.Fatalf("expected history after first run, got %q", src.HistoryJSON)
	}

	beforeCalls := len(finisher.msgLens)
	got, err := rt.Run(context.Background(), agent.TaskRequest{
		Prompt: "now finish it",
		Resume: src.ID,
	})
	if err != nil {
		t.Fatalf("resume: %v", err)
	}
	if got != "continued" {
		t.Fatalf("resume result = %q", got)
	}
	if len(finisher.msgLens) <= beforeCalls {
		t.Fatal("expected additional Send after resume")
	}
	lastLen := finisher.msgLens[len(finisher.msgLens)-1]
	// Restored history (≥2) + system prompt + new user message.
	if lastLen < 3 {
		t.Fatalf("resume Send message count = %d, want >= 3 (history restored)", lastLen)
	}

	jobs = mgr.List()
	if len(jobs) < 2 {
		t.Fatalf("expected resumed job, got %d", len(jobs))
	}
	var resumed *taskmgr.Job
	for i := range jobs {
		if jobs[i].ID != src.ID {
			resumed = &jobs[i]
			break
		}
	}
	if resumed == nil {
		t.Fatal("resume job missing")
	}
	if !strings.Contains(resumed.Description, "resume") {
		t.Fatalf("description = %q", resumed.Description)
	}
	if resumed.Status != taskmgr.StatusDone {
		t.Fatalf("resume status = %s", resumed.Status)
	}
}

func TestRuntime_Resume_RejectsRunningJob(t *testing.T) {
	rt := agent.NewRuntime(agent.RuntimeConfig{
		Provider: &okProvider{},
		Model:    "mock/m",
		AllTools: tool.NewRegistry(),
		Catalog:  agent.NewSubagentCatalog(nil),
	})
	started := make(chan struct{})
	mgr := taskmgr.New(gateRunner{started: started})
	rt.SetTaskManager(mgr)

	job, err := mgr.Enqueue(context.Background(), taskmgr.RunRequest{
		ID:         "run-1",
		Agent:      "explore",
		Prompt:     "hang",
		Background: true,
	})
	if err != nil {
		t.Fatalf("enqueue: %v", err)
	}
	defer mgr.Abort(context.Background(), job.ID)
	<-started

	_, err = rt.Run(context.Background(), agent.TaskRequest{
		Prompt: "continue",
		Resume: job.ID,
	})
	if err == nil {
		t.Fatal("expected error resuming running job")
	}
	if !strings.Contains(err.Error(), "cannot resume") {
		t.Fatalf("error = %v", err)
	}
}

// gateRunner signals when Run starts, then parks until cancelled.
type gateRunner struct{ started chan struct{} }

func (g gateRunner) Run(ctx context.Context, _ taskmgr.RunRequest) (string, error) {
	select {
	case <-g.started:
	default:
		close(g.started)
	}
	<-ctx.Done()
	return "", ctx.Err()
}
