package agent

import "github.com/daniilperestoronin/ulmi/internal/config"

// TaskPolicy evaluates whether a parent agent may invoke a sub-agent.
type TaskPolicy struct {
	rules []config.TaskPermissionRule
}

// NewTaskPolicy builds a policy from config rules.
func NewTaskPolicy(cfg config.TaskPermissionsConfig) *TaskPolicy {
	return &TaskPolicy{rules: cfg.Rules}
}

// Allow reports whether agentName may be invoked via the task tool.
// When no rules are configured, all sub-agents are allowed.
// Rules are evaluated in declaration order; the first match wins.
func (p *TaskPolicy) Allow(agentName string) bool {
	if p == nil || len(p.rules) == 0 {
		return true
	}
	for _, rule := range p.rules {
		if matchTaskPattern(rule.Pattern, agentName) {
			return rule.Allow
		}
	}
	return true
}

// TaskPermissionsFromConfig extracts task permissions from the global config.
func TaskPermissionsFromConfig(cfg *config.Config) config.TaskPermissionsConfig {
	if cfg == nil {
		return config.TaskPermissionsConfig{}
	}
	return cfg.TaskPermissions
}
