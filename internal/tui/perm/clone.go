package perm

import (
	"maps"

	"github.com/daniilperestoronin/ulmi/internal/config"
)

func clone(cfg config.PermissionsConfig) config.PermissionsConfig {
	out := cfg
	out.Tools = cloneStringMap(cfg.Tools)
	if cfg.Rules != nil {
		out.Rules = make([]config.PermissionRule, len(cfg.Rules))
		for i, r := range cfg.Rules {
			out.Rules[i] = r
			out.Rules[i].Tools = cloneStringMap(r.Tools)
		}
	}
	return out
}

func cloneStringMap(m map[string]string) map[string]string {
	return maps.Clone(m)
}
