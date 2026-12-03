package perm

import (
	"fmt"

	"github.com/daniilperestoronin/ulmi/internal/config"
	"github.com/daniilperestoronin/ulmi/internal/permission"
	"github.com/daniilperestoronin/ulmi/internal/tool"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/strip"
)

// CurrentSubject returns the tool name and subject for the active confirm.
func (p *State) CurrentSubject() (toolName, subject string) {
	if p == nil {
		return "", ""
	}
	if p.PendingSubAsk != nil {
		return p.PendingSubAsk.ToolName, p.PendingSubAsk.Subject
	}
	if p.Pending != nil && p.Pending.Idx < len(p.Pending.ToAsk) {
		item := p.Pending.ToAsk[p.Pending.Idx]
		return item.Call.Name, item.Subject
	}
	return "", ""
}

// DecisionInput is the confirm choice and tool subject ApplyDecision records.
type DecisionInput struct {
	Decision    strip.ConfirmDecision
	ToolName    string
	Subject     string
	Pattern     string
	AgentPolicy config.PermissionsConfig
	MCP         map[string]config.MCPServerConfig
}

// ApplyDecision records a session or persist allow for the current confirm.
func (p *State) ApplyDecision(in DecisionInput) Outcome {
	if in.Decision != strip.ConfirmSession && in.Decision != strip.ConfirmPersist {
		return Outcome{}
	}
	if in.Pattern == "" {
		sug := permission.SuggestAllowPattern(in.ToolName, in.Subject)
		in.Pattern = sug.Pattern
	}
	if in.Pattern == "" || in.ToolName == "" {
		return Outcome{}
	}
	if p.Grants == nil {
		p.Grants = permission.NewSessionGrants()
	}
	p.Grants.Add(in.ToolName, in.Pattern)
	if p.Eval != nil {
		p.Eval.SetSessionGrants(p.Grants)
	}
	if in.Decision != strip.ConfirmPersist {
		return Outcome{}
	}
	return p.persistAllow(in.ToolName, in.Pattern, in.AgentPolicy, in.MCP)
}

func (p *State) persistAllow(
	toolName, pattern string,
	agentPolicy config.PermissionsConfig,
	mcp map[string]config.MCPServerConfig,
) Outcome {
	rule := permission.NewAllowRule(toolName, pattern)
	p.Base.Rules = append([]config.PermissionRule{rule}, p.Base.Rules...)
	p.RebuildEval(agentPolicy, mcp)
	if err := config.SavePermissions(p.Base); err != nil {
		return Outcome{Notices: []string{fmt.Sprintf("⚠  save allow rule: %v", err)}}
	}
	return Outcome{Notices: []string{
		fmt.Sprintf("✓ Saved rule: %s → %s allow (global config)", pattern, toolName),
	}}
}

// BeginConfirm starts a confirm queue and returns chrome to show the first item.
func (p *State) BeginConfirm(state *Pending) Outcome {
	p.Pending = state
	first := state.ToAsk[0]
	return Outcome{
		Show: &Confirm{
			ToolName: first.Call.Name,
			Subject:  first.Subject,
			Queue:    len(state.ToAsk) - 1,
		},
		Relayout: true,
	}
}

// DenyCurrent records a user deny for the current item and advances the queue.
func (p *State) DenyCurrent() Outcome {
	if p.PendingSubAsk != nil {
		return Outcome{CloseConfirm: true, Relayout: true, ListenAsk: true}
	}
	state := p.Pending
	if state == nil {
		return Outcome{CloseConfirm: true}
	}
	current := state.ToAsk[state.Idx]
	state.Results = append(state.Results, tool.Result{
		CallID:   current.Call.ID,
		ToolName: current.Call.Name,
		Output:   "permission denied by user",
		IsError:  true,
	})
	state.Idx++
	out := p.advance()
	out.Notices = append([]string{
		fmt.Sprintf("⊘ %s: permission denied by user", current.Call.Name),
	}, out.Notices...)
	return out
}

func (p *State) advance() Outcome {
	notices := p.skipResolved()
	state := p.Pending
	if state == nil {
		return Outcome{Notices: notices, CloseConfirm: true}
	}
	if state.Idx >= len(state.ToAsk) {
		approved := state.Approved
		results := state.Results
		p.Pending = nil
		return Outcome{
			Notices:      notices,
			CloseConfirm: true,
			Relayout:     true,
			StartExecute: true,
			Approved:     approved,
			Results:      results,
		}
	}
	next := state.ToAsk[state.Idx]
	return Outcome{
		Notices: notices,
		Replace: &Confirm{
			ToolName: next.Call.Name,
			Subject:  next.Subject,
			Queue:    len(state.ToAsk) - state.Idx - 1,
		},
		Relayout: true,
	}
}

func (p *State) skipResolved() []string {
	state := p.Pending
	if state == nil {
		return nil
	}
	var notices []string
	for state.Idx < len(state.ToAsk) {
		item := state.ToAsk[state.Idx]
		lvl, _ := p.Evaluate(item.Call)
		switch lvl {
		case permission.Allow:
			state.Approved = append(state.Approved, item.Call)
			state.Idx++
		case permission.Deny:
			notices = append(notices, fmt.Sprintf("⊘ %s: permission denied", item.Call.Name))
			state.Results = append(state.Results, tool.Result{
				CallID:   item.Call.ID,
				ToolName: item.Call.Name,
				Output:   "permission denied",
				IsError:  true,
			})
			state.Idx++
		default:
			return notices
		}
	}
	return notices
}

// ApproveCurrent records an allow for the current item and advances the queue.
func (p *State) ApproveCurrent() Outcome {
	state := p.Pending
	if state == nil {
		return Outcome{CloseConfirm: true}
	}
	current := state.ToAsk[state.Idx]
	state.Approved = append(state.Approved, current.Call)
	state.Idx++
	return p.advance()
}

// NewConfirm builds a confirm dialog with the suggested allow pattern.
func NewConfirm(toolName, subject string, queue, width int) strip.ConfirmModel {
	m := strip.NewConfirmModel(toolName, subject, queue, width)
	sug := permission.SuggestAllowPattern(toolName, subject)
	return m.WithAllowPattern(sug.Pattern, sug.PersistOK)
}

// NewConfirmForAgent builds a confirm dialog labeled with the sub-agent name.
func NewConfirmForAgent(agent, toolName, subject string, queue, width int) strip.ConfirmModel {
	m := strip.NewConfirmModelForAgent(agent, toolName, subject, queue, width)
	sug := permission.SuggestAllowPattern(toolName, subject)
	return m.WithAllowPattern(sug.Pattern, sug.PersistOK)
}
