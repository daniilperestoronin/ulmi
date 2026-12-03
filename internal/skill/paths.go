package skill

import (
	"encoding/json"
)

// pathTools lists tools whose arguments may reference filesystem paths
// relevant for glob-based skill activation.
var pathTools = map[string]bool{
	"read":   true,
	"write":  true,
	"edit":   true,
	"delete": true,
	"grep":   true,
	"glob":   true,
	"list":   true,
	"patch":  true,
}

// ExtractToolPaths returns file paths referenced in a tool call's arguments.
func ExtractToolPaths(toolName string, params json.RawMessage) []string {
	if !pathTools[toolName] {
		return nil
	}

	var p map[string]json.RawMessage
	if err := json.Unmarshal(params, &p); err != nil {
		return nil
	}

	var paths []string
	if raw, ok := p["path"]; ok {
		if s := decodeString(raw); s != "" {
			paths = append(paths, s)
		}
	}
	if raw, ok := p["paths"]; ok {
		paths = append(paths, decodePathItems(raw)...)
	}
	if raw, ok := p["pattern"]; ok {
		if s := decodeString(raw); s != "" {
			paths = append(paths, s)
		}
	}
	return paths
}

func decodeString(raw json.RawMessage) string {
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return ""
	}
	return s
}

func decodePathItems(raw json.RawMessage) []string {
	var items []struct {
		Path string `json:"path"`
	}
	if err := json.Unmarshal(raw, &items); err != nil {
		return nil
	}
	paths := make([]string, 0, len(items))
	for _, it := range items {
		if it.Path != "" {
			paths = append(paths, it.Path)
		}
	}
	return paths
}
