// Package builtin composes the registry of built-in Ulmi tools.
package builtin

import (
	"github.com/daniilperestoronin/ulmi/internal/config"
	"github.com/daniilperestoronin/ulmi/internal/tool"
	"github.com/daniilperestoronin/ulmi/internal/tool/tools/bash"
	"github.com/daniilperestoronin/ulmi/internal/tool/tools/delete"
	"github.com/daniilperestoronin/ulmi/internal/tool/tools/edit"
	"github.com/daniilperestoronin/ulmi/internal/tool/tools/glob"
	"github.com/daniilperestoronin/ulmi/internal/tool/tools/grep"
	"github.com/daniilperestoronin/ulmi/internal/tool/tools/list"
	patchtool "github.com/daniilperestoronin/ulmi/internal/tool/tools/patch"
	"github.com/daniilperestoronin/ulmi/internal/tool/tools/read"
	"github.com/daniilperestoronin/ulmi/internal/tool/tools/todo"
	"github.com/daniilperestoronin/ulmi/internal/tool/tools/webfetch"
	"github.com/daniilperestoronin/ulmi/internal/tool/tools/websearch"
	"github.com/daniilperestoronin/ulmi/internal/tool/tools/write"
)

// NewRegistry creates a registry containing every statically configured
// built-in tool. Runtime-dependent tools are registered by the composition root.
func NewRegistry(cfg *config.Config) *tool.Registry {
	reg := tool.NewRegistry()
	reg.Register(read.New())
	reg.Register(write.New())
	reg.Register(edit.New())
	reg.Register(delete.New())
	reg.Register(glob.New())
	reg.Register(grep.New())
	reg.Register(list.New())
	reg.Register(bash.New())

	todoRead, todoWrite := todo.NewPair()
	reg.Register(todoRead)
	reg.Register(todoWrite)
	reg.Register(patchtool.New())

	var fetchCfg config.WebFetchConfig
	var searchCfg config.WebSearchConfig
	if cfg != nil {
		fetchCfg = cfg.Web.Fetch
		searchCfg = cfg.Web.Search
	}
	reg.Register(webfetch.NewFromConfig(fetchCfg))
	if searchCfg.WebSearchEnabled() {
		reg.Register(websearch.NewFromConfig(searchCfg))
	}

	return reg
}
