package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"sync/atomic"

	"github.com/daniilperestoronin/ulmi/internal/agent"
	"github.com/daniilperestoronin/ulmi/internal/config"
	"github.com/daniilperestoronin/ulmi/internal/llm"
	"github.com/daniilperestoronin/ulmi/internal/permission"
	"github.com/daniilperestoronin/ulmi/internal/session"
	"github.com/daniilperestoronin/ulmi/internal/tool"
	patchtool "github.com/daniilperestoronin/ulmi/internal/tool/tools/patch"
)

type headlessRun struct {
	engine    *agent.Engine
	session   *session.Session
	modelInfo llm.ModelInfo
	workspace string
	toolCalls atomic.Int64
}

func prepareRun(ctx context.Context, cfg *config.Config, sess *session.Session, opts runOptions) (*headlessRun, error) {
	def, err := resolveRunAgent(ctx, cfg, sess, opts.agent)
	if err != nil {
		return nil, err
	}
	reg := buildRegistry(cfg)
	model, err := resolveRunModel(cfg, sess, opts, def, reg)
	if err != nil {
		return nil, err
	}
	provider, err := reg.ProviderFor(model)
	if err != nil {
		return nil, err
	}
	cwd, err := os.Getwd()
	if err != nil {
		return nil, fmt.Errorf("working directory: %w", err)
	}
	info, _ := reg.ModelInfo(model)
	run := &headlessRun{session: sess, modelInfo: info, workspace: cwd}
	tools := run.tools(cfg, def)
	// Regenerate the system prompt for the selected profile and current workspace.
	// Persisted TUI system messages may contain stale modes or dynamic context.
	history := make([]llm.Message, 0, len(sess.Messages))
	for _, msg := range sess.Messages {
		if msg.Role != llm.RoleSystem {
			history = append(history, msg)
		}
	}
	run.engine = agent.NewEngine(provider, model).
		WithHistory(history).
		WithSystemPrompt(agent.BuildSystemPromptForWorkspace(def, tools, cwd)).
		WithTools(tools).
		WithModelLimits(info.MaxOutput, info.ContextWindow).
		WithCache(llm.CacheFromConfig(cfg.ResolveCache(provider.ID(), def.Name)))
	sess.Model, sess.Agent = model, def.Name
	return run, nil
}

func resolveRunAgent(ctx context.Context, cfg *config.Config, sess *session.Session, name string) (agent.Def, error) {
	if name == "" {
		name = sess.Agent
	}
	if name == "" {
		name = "build"
	}
	def, ok := buildAgentRegistry(ctx).Lookup(name)
	if !ok {
		def, ok = agent.Lookup(name)
	}
	if !ok {
		return agent.Def{}, fmt.Errorf("unknown agent %q", name)
	}
	if ac, ok := cfg.Agents.Get(name); ok && ac.SystemPromptFile != "" {
		content, err := os.ReadFile(ac.SystemPromptFile)
		if err != nil {
			return agent.Def{}, fmt.Errorf("read agent system prompt: %w", err)
		}
		def.SystemPrompt = string(content)
	}
	return def, nil
}

func resolveRunModel(cfg *config.Config, sess *session.Session, opts runOptions, def agent.Def, reg *llm.Registry) (string, error) {
	model := cfg.Model
	if def.ModelGroup != "" {
		model = def.ModelGroup
	}
	if def.Model != "" {
		model = def.Model
	}
	if ac, ok := cfg.Agents.Get(def.Name); ok {
		if ac.ModelGroup != "" {
			model = ac.ModelGroup
		}
		if ac.Model != "" {
			model = ac.Model
		}
	}
	if sess.Model != "" && opts.agent == "" {
		model = sess.Model
	}
	if opts.model != "" {
		model = opts.model
	}
	if model == "" {
		return "", fmt.Errorf("no model specified; use --model or set 'model' in config")
	}
	if reg.IsGroup(model) {
		resolved, ok := reg.ResolveModel(model)
		if !ok || resolved == "" {
			return "", fmt.Errorf("model_group %q has no models configured", model)
		}
		model = resolved
	}
	return model, nil
}

func (r *headlessRun) tools(cfg *config.Config, def agent.Def) *tool.Registry {
	policy := def.PermPolicy
	// Built-in build's Ask is a default, not an override of explicit user policy.
	if def.Source == "builtin" && def.Mode == agent.ModeBuild {
		policy = config.PermissionsConfig{}
	}
	ac, _ := cfg.Agents.Get(def.Name)
	eval := permission.MergePermPolicyWithTools(cfg.Permissions, policy, ac.Tools)
	mode := permission.ParseSessionMode(cfg.Permissions.DefaultMode)
	if def.Readonly || def.Mode == agent.ModePlan || def.Mode == agent.ModeAsk {
		mode = permission.ModePlan
	}
	eval.SetMode(mode)
	tools := agent.BuildTools(def, buildToolRegistry(cfg))
	if mode.IsReadonly() {
		tools = agent.BuildToolsIntersect(def, tools, permission.ReadonlyTools)
	}
	tools.SetPermissionChecker(func(_ context.Context, name string, params json.RawMessage) bool {
		r.toolCalls.Add(1)
		return allowRunTool(eval, name, params)
	})
	return tools
}

// A multi-file read must satisfy policy for every file, not a joined label.
func allowRunTool(eval *permission.Evaluator, name string, params json.RawMessage) bool {
	if name == "write" || name == "edit" {
		params = tool.NormalizeArgs(params, map[string][]string{
			"path": {"filename", "file", "file_path"},
		})
	}
	if name == "patch" {
		return allowRunPatch(eval, params)
	}
	if name == "read" {
		var args struct {
			Paths []struct {
				Path string `json:"path"`
			} `json:"paths"`
		}
		if err := json.Unmarshal(params, &args); err != nil {
			return false
		}
		if len(args.Paths) > 0 {
			for _, item := range args.Paths {
				if eval.Evaluate(name, item.Path) != permission.Allow {
					return false
				}
			}
			return true
		}
	}
	return eval.Evaluate(name, permission.ExtractSubject(name, params)) == permission.Allow
}

func allowRunPatch(eval *permission.Evaluator, raw json.RawMessage) bool {
	var args struct {
		Path  string `json:"path"`
		Patch string `json:"patch"`
	}
	if err := json.Unmarshal(raw, &args); err != nil {
		return false
	}
	if args.Path != "" {
		return eval.Evaluate("patch", args.Path) == permission.Allow
	}
	patches, err := patchtool.Parse(args.Patch)
	if err != nil || len(patches) == 0 {
		return false
	}
	// Check every destination before applying any part of a multi-file patch.
	for _, patch := range patches {
		if eval.Evaluate("patch", patch.TargetPath()) != permission.Allow {
			return false
		}
	}
	return true
}
