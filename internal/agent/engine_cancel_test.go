package agent_test

import (
	"context"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/agent"
	"github.com/daniilperestoronin/ulmi/internal/llm"
	"github.com/daniilperestoronin/ulmi/internal/taskmgr"
	"github.com/daniilperestoronin/ulmi/internal/tool"
)

func TestEngine_Send_WrapUpDisablesTools(t *testing.T) {
	var sawTools bool
	prov := &toolSpyProvider{onSend: func(req *llm.Request) *llm.Response {
		if len(req.Tools) > 0 {
			sawTools = true
		}
		return &llm.Response{Content: "summary done"}
	}}
	et := &echoTool{toolName: "echo"}
	reg := tool.NewRegistry()
	reg.Register(et)
	e := agent.NewEngine(prov, "mock").WithTools(reg)
	got, err := e.Send(context.Background(), taskmgr.FormatCancelFrame("stop"))
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	if got != "summary done" {
		t.Fatalf("got %q", got)
	}
	if sawTools {
		t.Fatal("wrap-up Send must not advertise tools")
	}
}

type toolSpyProvider struct {
	onSend func(*llm.Request) *llm.Response
}

func (p *toolSpyProvider) ID() string          { return "spy" }
func (p *toolSpyProvider) SupportsTools() bool { return true }
func (p *toolSpyProvider) Stream(context.Context, *llm.Request) (llm.StreamIterator, error) {
	return nil, nil
}
func (p *toolSpyProvider) Send(_ context.Context, req *llm.Request) (*llm.Response, error) {
	return p.onSend(req), nil
}
