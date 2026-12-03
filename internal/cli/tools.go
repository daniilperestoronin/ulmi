package cli

import (
	"github.com/daniilperestoronin/ulmi/internal/config"
	"github.com/daniilperestoronin/ulmi/internal/skill"
	"github.com/daniilperestoronin/ulmi/internal/tool"
	"github.com/daniilperestoronin/ulmi/internal/tool/builtin"
	skilltool "github.com/daniilperestoronin/ulmi/internal/tool/tools/skill"
)

// buildToolRegistry creates a tool registry with all built-in tools.
// The task and question tools are added separately after TUI/sub-agent wiring.
func buildToolRegistry(cfg *config.Config) *tool.Registry {
	return builtin.NewRegistry(cfg)
}

// registerSkillTool exposes the skill tool to the LLM only when skills exist.
// An empty catalog still supports TUI $ /skills UX via the catalog itself.
func registerSkillTool(reg *tool.Registry, catalog *skill.Catalog) {
	if reg == nil || catalog == nil || len(catalog.All()) == 0 {
		return
	}
	reg.Register(skilltool.New(catalog))
}
