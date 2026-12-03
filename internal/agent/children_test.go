package agent_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/daniilperestoronin/ulmi/internal/agent"
	"github.com/daniilperestoronin/ulmi/internal/llm"
	"github.com/daniilperestoronin/ulmi/internal/taskmgr"
	"github.com/daniilperestoronin/ulmi/internal/tool"
	"github.com/daniilperestoronin/ulmi/internal/tool/tools/task"
)

func TestRuntime_Children_MaterializesNestedTree(t *testing.T) {
	provider := &okProvider{}
	rt := agent.NewRuntime(agent.RuntimeConfig{
		Provider: provider,
		Model:    "mock/m",
		AllTools: tool.NewRegistry(),
		Catalog:  agent.NewSubagentCatalog(nil),
	})
	mgr := taskmgr.New(rt.TaskManagerRunner())
	rt.SetTaskManager(mgr)

	_, err := rt.Run(context.Background(), agent.TaskRequest{
		Prompt:      "read README",
		Description: "Explore README.md",
		Agent:       "explore",
		Background:  true,
		Depth:       0,
		Children: []agent.TaskRequest{
			{
				Prompt:      "read README",
				Description: "Implementer reading README.md",
				Agent:       "implementer",
				Background:  true,
				Children: []agent.TaskRequest{{
					Prompt:      "read README",
					Description: "Verifier reading README.md",
					Agent:       "verifier",
					Background:  true,
				}},
			},
		},
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	deadline := time.Now().Add(2 * time.Second)
	var jobs []taskmgr.Job
	for time.Now().Before(deadline) {
		jobs = mgr.List()
		if len(jobs) >= 3 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if len(jobs) < 3 {
		t.Fatalf("jobs = %d, want >= 3", len(jobs))
	}

	tree := taskmgr.BuildTree(jobs)
	if len(tree) < 3 {
		t.Fatalf("tree len = %d: %+v", len(tree), tree)
	}
	if tree[0].Job.Agent != "explore" || tree[0].Descendants < 2 {
		t.Fatalf("root = %+v", tree[0])
	}
	if tree[1].Level != 1 || tree[1].Job.Agent != "implementer" {
		t.Fatalf("child = %+v", tree[1])
	}
	if tree[2].Level != 2 || tree[2].Job.Agent != "verifier" {
		t.Fatalf("grandchild = %+v", tree[2])
	}
	if tree[1].Job.ParentJobID != tree[0].Job.ID {
		t.Errorf("implementer ParentJobID = %q, want %q", tree[1].Job.ParentJobID, tree[0].Job.ID)
	}
	if tree[2].Job.ParentJobID != tree[1].Job.ID {
		t.Errorf("verifier ParentJobID = %q, want %q", tree[2].Job.ParentJobID, tree[1].Job.ID)
	}
	if tree[1].Job.Depth != 1 || tree[2].Job.Depth != 2 {
		t.Errorf("depths = %d, %d", tree[1].Job.Depth, tree[2].Job.Depth)
	}
}

func TestTaskTool_ChildrenJSON_RoundTrip(t *testing.T) {
	var got agent.TaskRequest
	rt := agent.NewRuntime(agent.RuntimeConfig{
		Provider: &okProvider{},
		Model:    "mock/m",
		Catalog:  agent.NewSubagentCatalog(nil),
	})
	// Capture via custom path: use executor that records request.
	tool := task.New(task.RuntimeExecutor{
		RunFunc: func(_ context.Context, depth int, req task.Request) (string, error) {
			got = agent.TaskRequest{
				Agent:      req.Agent,
				Depth:      depth,
				Background: req.Background,
			}
			if len(req.Children) != 1 || req.Children[0].Agent != "implementer" {
				t.Fatalf("children = %+v", req.Children)
			}
			if len(req.Children[0].Children) != 1 || req.Children[0].Children[0].Agent != "verifier" {
				t.Fatalf("grandchildren = %+v", req.Children[0].Children)
			}
			return "ok", nil
		},
	}).WithMaxDepth(3)

	raw, _ := json.Marshal(map[string]any{
		"prompt":     "root",
		"agent":      "explore",
		"background": true,
		"children": []map[string]any{
			{
				"prompt":     "mid",
				"agent":      "implementer",
				"background": true,
				"children": []map[string]any{
					{"prompt": "leaf", "agent": "verifier", "background": true},
				},
			},
		},
	})
	if _, err := tool.Run(context.Background(), raw); err != nil {
		t.Fatalf("Run: %v", err)
	}
	_ = rt
	if got.Agent != "explore" {
		t.Errorf("agent = %q", got.Agent)
	}
}

func TestBuildTaskToolDescription_MentionsChildrenNesting(t *testing.T) {
	desc := agent.BuildTaskToolDescription(agent.NewSubagentCatalog(nil))
	if !strings.Contains(desc, "children") {
		t.Fatalf("description should explain children nesting: %q", desc)
	}
	if !strings.Contains(desc, "siblings") {
		t.Fatalf("description should warn about sibling calls: %q", desc)
	}
}

type okProvider struct{}

func (p *okProvider) ID() string          { return "ok" }
func (p *okProvider) SupportsTools() bool { return true }
func (p *okProvider) Stream(context.Context, *llm.Request) (llm.StreamIterator, error) {
	return nil, nil
}
func (p *okProvider) Send(context.Context, *llm.Request) (*llm.Response, error) {
	return &llm.Response{Content: "ok"}, nil
}
