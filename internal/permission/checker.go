package permission

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/daniilperestoronin/ulmi/internal/config"
)

// JobMetaKey is the context key for sub-agent job metadata used during Ask routing.
type jobMetaKey struct{}

// JobMeta identifies the running sub-agent for permission prompts.
type JobMeta struct {
	JobID string
	Agent string
}

// WithJobMeta stores job identity on ctx for permission Ask routing.
func WithJobMeta(ctx context.Context, jobID, agent string) context.Context {
	if jobID == "" && agent == "" {
		return ctx
	}
	return context.WithValue(ctx, jobMetaKey{}, JobMeta{JobID: jobID, Agent: agent})
}

// JobMetaFromContext returns job metadata when present.
func JobMetaFromContext(ctx context.Context) (JobMeta, bool) {
	if ctx == nil {
		return JobMeta{}, false
	}
	m, ok := ctx.Value(jobMetaKey{}).(JobMeta)
	return m, ok
}

// CheckerConfig wires an Evaluator + optional AskBridge into a tool permission hook.
type CheckerConfig struct {
	Eval   *Evaluator
	Bridge *AskBridge
}

// NewSubagentChecker returns a permission hook for sub-agent tool registries.
// Deny → false; Allow → true; Ask → blocks via Bridge (deny if Bridge is nil).
func NewSubagentChecker(cfg CheckerConfig) func(ctx context.Context, toolName string, params json.RawMessage) bool {
	return func(ctx context.Context, toolName string, params json.RawMessage) bool {
		if cfg.Eval == nil {
			return true
		}
		subject := ExtractSubject(toolName, params)
		level := cfg.Eval.Evaluate(toolName, subject)
		switch level {
		case Allow:
			return true
		case Ask:
			if cfg.Bridge == nil {
				return false
			}
			meta, _ := JobMetaFromContext(ctx)
			agent := meta.Agent
			if agent == "" {
				agent = "subagent"
			}
			return cfg.Bridge.Ask(ctx, meta.JobID, agent, toolName, subject)
		case Deny:
			return false
		default:
			return false
		}
	}
}

// MergePermPolicy builds an Evaluator from global config overlaid with a
// sub-agent Def.PermPolicy (agent bash/edit/tools overrides win when non-empty).
func MergePermPolicy(global config.PermissionsConfig, agentPolicy config.PermissionsConfig) *Evaluator {
	return MergePermPolicyWithTools(global, agentPolicy, nil)
}

// MergePermPolicyWithTools is MergePermPolicy plus per-tool overrides from
// agents.<name>.tools (tool name → allow|ask|deny).
func MergePermPolicyWithTools(
	global config.PermissionsConfig,
	agentPolicy config.PermissionsConfig,
	agentTools map[string]string,
) *Evaluator {
	merged := global
	merged.Tools = cloneToolsMap(global.Tools)
	if agentPolicy.Bash != "" {
		merged.Bash = agentPolicy.Bash
	}
	if agentPolicy.Edit != "" {
		merged.Edit = agentPolicy.Edit
	}
	if len(agentPolicy.Tools) > 0 {
		if merged.Tools == nil {
			merged.Tools = make(map[string]string, len(agentPolicy.Tools))
		}
		for k, v := range agentPolicy.Tools {
			merged.Tools[k] = v
		}
	}
	if len(agentPolicy.Rules) > 0 {
		merged.Rules = append(cloneRules(agentPolicy.Rules), cloneRules(merged.Rules)...)
	}
	return New(merged, agentTools)
}

// ExtractSubject picks the primary string acted on by a tool call.
func ExtractSubject(toolName string, params json.RawMessage) string {
	var p map[string]json.RawMessage
	if err := json.Unmarshal(params, &p); err != nil {
		return ""
	}
	key := "path"
	switch toolName {
	case "bash":
		key = "command"
	case "webfetch":
		key = "url"
	case "websearch":
		key = "query"
	}
	if raw, ok := p[key]; ok {
		var s string
		if err := json.Unmarshal(raw, &s); err == nil {
			return s
		}
	}
	if raw, ok := p["paths"]; ok {
		var items []struct {
			Path string `json:"path"`
		}
		if err := json.Unmarshal(raw, &items); err == nil && len(items) > 0 {
			parts := make([]string, 0, len(items))
			for _, it := range items {
				if it.Path != "" {
					parts = append(parts, it.Path)
				}
			}
			return strings.Join(parts, ", ")
		}
	}
	return ""
}
