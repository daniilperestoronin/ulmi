package config

import (
	"fmt"
	"os"

	"gopkg.in/yaml.v3"
)

// UpdateMCPServer reads ulmi.yaml, updates the named MCP server config,
// and writes it back. The cfgPath is typically "ulmi.yaml" in the cwd.
func UpdateMCPServer(cfgPath, serverName string, serverCfg MCPServerConfig) error {
	data, err := os.ReadFile(cfgPath)
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("read %s: %w", cfgPath, err)
	}

	var cfg Config
	if len(data) > 0 {
		if err := yaml.Unmarshal(data, &cfg); err != nil {
			return fmt.Errorf("parse %s: %w", cfgPath, err)
		}
	}

	if cfg.MCP == nil {
		cfg.MCP = make(map[string]MCPServerConfig)
	}
	cfg.MCP[serverName] = serverCfg

	out, err := yaml.Marshal(&cfg)
	if err != nil {
		return fmt.Errorf("marshal config: %w", err)
	}
	if err := os.WriteFile(cfgPath, out, 0o644); err != nil {
		return fmt.Errorf("write %s: %w", cfgPath, err)
	}
	return nil
}
