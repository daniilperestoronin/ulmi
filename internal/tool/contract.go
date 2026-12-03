package tool

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

var descriptionPlaceholder = regexp.MustCompile(`\{\{([A-Za-z][A-Za-z0-9_]*)\}\}`)

// RenderDescription replaces {{name}} placeholders with runtime values.
// Every placeholder must have a value; unused values are allowed so callers
// can share a common runtime-facts map across related templates.
func RenderDescription(template string, values map[string]string) (string, error) {
	var renderErr error
	rendered := descriptionPlaceholder.ReplaceAllStringFunc(template, func(match string) string {
		name := descriptionPlaceholder.FindStringSubmatch(match)[1]
		value, ok := values[name]
		if !ok {
			renderErr = fmt.Errorf("description placeholder %q has no value", name)
			return match
		}
		return value
	})
	if renderErr != nil {
		return "", renderErr
	}
	if strings.Contains(rendered, "{{") || strings.Contains(rendered, "}}") {
		return "", fmt.Errorf("description contains malformed placeholder")
	}
	return rendered, nil
}

// MustRenderDescription is like RenderDescription but panics if rendering
// fails. Use it only for constructors that embed a static description.md
// compiled into the binary: a failure is a programmer error in the template
// or its placeholder map, analogous to regexp.MustCompile.
func MustRenderDescription(template string, values map[string]string) string {
	rendered, err := RenderDescription(template, values)
	if err != nil {
		panic("tool: render description: " + err.Error())
	}
	return rendered
}

// requiredDescriptionSections are the standard model-visible description blocks.
var requiredDescriptionSections = []string{
	"When to use:",
	"When not to use:",
	"Behavior and limits:",
}

// ValidateDefinition checks the model-visible parts of a tool definition.
func ValidateDefinition(t Tool) error {
	if t == nil {
		return fmt.Errorf("tool is nil")
	}
	if strings.TrimSpace(t.Name()) == "" {
		return fmt.Errorf("tool name is empty")
	}
	desc := t.Description()
	if strings.TrimSpace(desc) == "" {
		return fmt.Errorf("tool %q description is empty", t.Name())
	}
	for _, section := range requiredDescriptionSections {
		if !strings.Contains(desc, section) {
			return fmt.Errorf("tool %q description missing %q section", t.Name(), section)
		}
	}

	decoder := json.NewDecoder(bytes.NewReader(t.Schema()))
	decoder.UseNumber()
	var schema map[string]any
	if err := decoder.Decode(&schema); err != nil {
		return fmt.Errorf("tool %q schema: %w", t.Name(), err)
	}
	if schema["type"] != "object" {
		return fmt.Errorf("tool %q schema root type must be object", t.Name())
	}
	// Anthropic (and some other providers) reject oneOf/allOf/anyOf at the
	// schema root. Encode exclusivity in descriptions and enforce it in Run.
	for _, key := range []string{"oneOf", "allOf", "anyOf"} {
		if _, ok := schema[key]; ok {
			return fmt.Errorf("tool %q schema must not use top-level %s", t.Name(), key)
		}
	}
	if err := validateSchemaObject(schema, t.Name()); err != nil {
		return fmt.Errorf("tool %q schema: %w", t.Name(), err)
	}
	return nil
}

func validateSchemaObject(schema map[string]any, path string) error {
	properties, _ := schema["properties"].(map[string]any)
	required, _ := schema["required"].([]any)
	for _, rawName := range required {
		name, ok := rawName.(string)
		if !ok {
			return fmt.Errorf("%s required entries must be strings", path)
		}
		if _, ok := properties[name]; !ok {
			return fmt.Errorf("%s requires undefined property %q", path, name)
		}
	}

	for name, rawProperty := range properties {
		property, ok := rawProperty.(map[string]any)
		if !ok {
			return fmt.Errorf("%s.%s must be an object", path, name)
		}
		desc, _ := property["description"].(string)
		if strings.TrimSpace(desc) == "" {
			return fmt.Errorf("%s.%s property description is empty", path, name)
		}
		if err := validateSchemaNode(property, path+"."+name); err != nil {
			return err
		}
	}
	return nil
}

func validateSchemaNode(schema map[string]any, path string) error {
	if defaultValue, ok := schema["default"]; ok {
		if enum, hasEnum := schema["enum"].([]any); hasEnum && !containsJSONValue(enum, defaultValue) {
			return fmt.Errorf("%s default is not present in enum", path)
		}
	}
	switch schema["type"] {
	case "object":
		return validateSchemaObject(schema, path)
	case "array":
		items, ok := schema["items"].(map[string]any)
		if !ok {
			return fmt.Errorf("%s array items must be an object schema", path)
		}
		return validateSchemaNode(items, path+"[]")
	default:
		return nil
	}
}

func containsJSONValue(values []any, target any) bool {
	want, err := json.Marshal(target)
	if err != nil {
		return false
	}
	for _, value := range values {
		got, err := json.Marshal(value)
		if err != nil {
			continue
		}
		if bytes.Equal(got, want) {
			return true
		}
	}
	return false
}
