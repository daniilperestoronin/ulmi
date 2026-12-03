package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

// SaveTheme persists name as tui.theme in the global config file
// (~/.config/ulmi/config.yaml).  The file is created when it does not yet
// exist.  All existing keys and comments are preserved; only the tui.theme
// scalar is added or updated.
func SaveTheme(name string) error {
	path, err := defaultGlobalConfigPath()
	if err != nil {
		return err
	}
	return patchGlobalTUITheme(path, name)
}

// SavePermissions persists the permissions block (edit, bash, tools, preset,
// rules) to the global config file. Existing unrelated keys are preserved; the
// permissions mapping is replaced.
func SavePermissions(perms PermissionsConfig) error {
	path, err := defaultGlobalConfigPath()
	if err != nil {
		return err
	}
	return patchGlobalPermissions(path, perms)
}

// patchGlobalPermissions replaces the top-level permissions mapping.
func patchGlobalPermissions(path string, perms PermissionsConfig) error {
	var doc yaml.Node
	data, err := os.ReadFile(path)
	switch {
	case err == nil:
		if err := yaml.Unmarshal(data, &doc); err != nil {
			return fmt.Errorf("unmarshal config: %w", err)
		}
	case errors.Is(err, os.ErrNotExist):
		doc = yaml.Node{
			Kind:    yaml.DocumentNode,
			Content: []*yaml.Node{{Kind: yaml.MappingNode, Tag: "!!map"}},
		}
	default:
		return err
	}

	if doc.Kind == 0 || len(doc.Content) == 0 {
		doc = yaml.Node{
			Kind:    yaml.DocumentNode,
			Content: []*yaml.Node{{Kind: yaml.MappingNode, Tag: "!!map"}},
		}
	}

	raw, err := yaml.Marshal(perms)
	if err != nil {
		return fmt.Errorf("marshal permissions: %w", err)
	}
	var permsNode yaml.Node
	if err := yaml.Unmarshal(raw, &permsNode); err != nil {
		return fmt.Errorf("unmarshal permissions node: %w", err)
	}
	// Unmarshal of a mapping yields Document → Mapping.
	val := &permsNode
	if permsNode.Kind == yaml.DocumentNode && len(permsNode.Content) > 0 {
		val = permsNode.Content[0]
	}

	root := doc.Content[0]
	setMappingValue(root, "permissions", val)

	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	out, err := yaml.Marshal(&doc)
	if err != nil {
		return fmt.Errorf("marshal config: %w", err)
	}
	return os.WriteFile(path, out, 0o600)
}

// setMappingValue sets key to value inside mapping node m, replacing any prior value.
func setMappingValue(m *yaml.Node, key string, value *yaml.Node) {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			m.Content[i+1] = value
			return
		}
	}
	m.Content = append(m.Content,
		&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key},
		value,
	)
}

// patchGlobalTUITheme reads path as a YAML document, sets tui.theme to name,
// and writes the result back.  It is extracted for testability.
func patchGlobalTUITheme(path, name string) error {
	// ── Read (or start from a blank document) ────────────────────────────────
	var doc yaml.Node
	data, err := os.ReadFile(path)
	switch {
	case err == nil:
		if err := yaml.Unmarshal(data, &doc); err != nil {
			return fmt.Errorf("unmarshal config: %w", err)
		}
	case errors.Is(err, os.ErrNotExist):
		// bootstrap an empty mapping document
		doc = yaml.Node{
			Kind:    yaml.DocumentNode,
			Content: []*yaml.Node{{Kind: yaml.MappingNode, Tag: "!!map"}},
		}
	default:
		return err
	}

	// yaml.Unmarshal of an empty file produces a null document node; normalise.
	if doc.Kind == 0 || len(doc.Content) == 0 {
		doc = yaml.Node{
			Kind:    yaml.DocumentNode,
			Content: []*yaml.Node{{Kind: yaml.MappingNode, Tag: "!!map"}},
		}
	}

	// ── Navigate / create  tui → theme ───────────────────────────────────────
	root := doc.Content[0] // top-level mapping
	tuiVal := mappingGetOrCreate(root, "tui", yaml.MappingNode, "!!map")
	setScalar(tuiVal, "theme", name)

	// ── Write back ────────────────────────────────────────────────────────────
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	out, err := yaml.Marshal(&doc)
	if err != nil {
		return fmt.Errorf("marshal config: %w", err)
	}
	return os.WriteFile(path, out, 0o600)
}

// mappingGetOrCreate returns the value node for key inside the YAML mapping
// node m.  When the key is absent a new key/value pair is appended with the
// given kind and tag.
func mappingGetOrCreate(m *yaml.Node, key string, kind yaml.Kind, tag string) *yaml.Node {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			return m.Content[i+1]
		}
	}
	// Not found — append key + value nodes.
	keyNode := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key}
	valNode := &yaml.Node{Kind: kind, Tag: tag}
	m.Content = append(m.Content, keyNode, valNode)
	return valNode
}

// setScalar sets the scalar value for key inside mapping node m.  When the
// key is absent it is appended.
func setScalar(m *yaml.Node, key, value string) {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			m.Content[i+1].Value = value
			m.Content[i+1].Kind = yaml.ScalarNode
			m.Content[i+1].Tag = "!!str"
			return
		}
	}
	m.Content = append(m.Content,
		&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key},
		&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: value},
	)
}
