package perm

import (
	"sort"
	"strings"

	"github.com/daniilperestoronin/ulmi/internal/config"
	"github.com/daniilperestoronin/ulmi/internal/permission"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/ops"
)

// NewPermissionsOverlay builds the permissions editor from a config snapshot.
func NewPermissionsOverlay(cfg config.PermissionsConfig, preset permission.Preset) ops.PermissionsModel {
	names := OverlayToolNames(cfg)
	filled := FillToolLevels(cfg, names)
	p := string(preset)
	if p == "" {
		p = string(permission.ParsePreset(cfg.Preset))
	}
	return ops.NewPermissionsModel(filled, p, names)
}

// OverlayToolNames lists builtin tools then extra non-MCP tools from cfg.
func OverlayToolNames(cfg config.PermissionsConfig) []string {
	seen := make(map[string]struct{}, len(permission.BuiltinTools)+len(cfg.Tools))
	names := make([]string, 0, len(permission.BuiltinTools)+len(cfg.Tools))
	for _, name := range permission.BuiltinTools {
		if _, ok := seen[name]; ok {
			continue
		}
		seen[name] = struct{}{}
		names = append(names, name)
	}
	var extras []string
	for name := range cfg.Tools {
		if _, ok := seen[name]; ok {
			continue
		}
		if strings.HasPrefix(name, "mcp__") {
			continue
		}
		seen[name] = struct{}{}
		extras = append(extras, name)
	}
	sort.Strings(extras)
	return append(names, extras...)
}

// FillToolLevels copies cfg and fills empty tool levels from engine defaults.
func FillToolLevels(cfg config.PermissionsConfig, names []string) config.PermissionsConfig {
	out := clone(cfg)
	if out.Tools == nil {
		out.Tools = make(map[string]string, len(names))
	}
	for _, name := range names {
		if strings.TrimSpace(out.Tools[name]) != "" {
			continue
		}
		out.Tools[name] = permission.EffectiveToolLevel(cfg, name)
	}
	return out
}
