// Package theme defines the visual palette for the ulmi TUI.
//
// Color values are CSS hex strings (e.g. "#89b4fa"). Each App holds a Theme
// (New / WithTheme / /themes). View(th) takes that palette. Active() / Set()
// remain for tests that prove paint ignores the process global; production
// TUI paint does not call them.
// cli loads custom YAML here before tui.New, so this package must not import tui.
package theme

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"gopkg.in/yaml.v3"
)

// Theme defines the complete visual palette for the ulmi TUI.
// Every field is a hex color string so the struct round-trips cleanly through
// YAML for user-defined themes.
type Theme struct {
	// Name is the unique identifier used in configuration and /themes picker.
	Name string `yaml:"name"`
	// Description is a short human-readable label shown in the picker.
	Description string `yaml:"description,omitempty"`

	// Background is the main application background color.
	Background string `yaml:"background"`
	// StatusBarBg is the background of the top status bar.
	StatusBarBg string `yaml:"status_bar_bg"`
	// Normal is the default foreground text color.
	Normal string `yaml:"normal"`
	// Muted is used for secondary labels and dim text.
	Muted string `yaml:"muted"`
	// Primary is used for the user label, focused borders, and model names.
	Primary string `yaml:"primary"`
	// Success is used for the assistant label and positive outcomes.
	Success string `yaml:"success"`
	// Warning is used for token counts and advisory messages.
	Warning string `yaml:"warning"`
	// Error is used for error messages and tool failures.
	Error string `yaml:"error"`
	// Info is used for the spinner and informational highlights.
	Info string `yaml:"info"`
	// Accent is used for tool-call lines and decorative elements.
	Accent string `yaml:"accent"`
	// Border is the unfocused border color.
	Border string `yaml:"border"`
	// BorderFocused is the focused border color.
	BorderFocused string `yaml:"border_focused"`
}

// validate checks that a theme has the minimum required fields.
func (t Theme) validate() error {
	if strings.TrimSpace(t.Name) == "" {
		return fmt.Errorf("name is required")
	}
	// A minimal theme must at least define a primary color.
	if t.Primary == "" {
		return fmt.Errorf("primary color is required")
	}
	return nil
}

// ── Global active theme ───────────────────────────────────────────────────────

var (
	mu     sync.RWMutex
	active = CatppuccinMocha
)

// Active returns the process-global theme.
// Production TUI paint uses View(th); tests use Active/Set to prove that.
func Active() Theme {
	mu.RLock()
	defer mu.RUnlock()
	return active
}

// Set replaces the process-global theme. Production TUI paint does not call
// this; keep it for tests that assert View(th) ignores Active().
func Set(t Theme) {
	mu.Lock()
	defer mu.Unlock()
	active = t
}

// SetByName sets the active theme by name (case-insensitive).
// Returns an error when no theme with that name is registered.
func SetByName(name string) error {
	t, ok := Load(name)
	if !ok {
		return fmt.Errorf("theme %q not found", name)
	}
	Set(t)
	return nil
}

// LoadOrDefault returns the named theme, or CatppuccinMocha when name is
// empty or unknown.
func LoadOrDefault(name string) Theme {
	if strings.TrimSpace(name) == "" {
		return CatppuccinMocha
	}
	if t, ok := Load(name); ok {
		return t
	}
	return CatppuccinMocha
}

// ── Registry ──────────────────────────────────────────────────────────────────

// custom holds any extra themes loaded from disk at startup.
var custom []Theme

// RegisterCustom replaces the process-global extra themes used by All.
// Production TUI injects a Catalog via tui.WithThemes instead.
func RegisterCustom(themes []Theme) {
	mu.Lock()
	defer mu.Unlock()
	custom = append(custom[:0], themes...)
}

// Catalog returns the built-in themes followed by custom. It does not
// mutate the process-global list used by RegisterCustom / All.
func Catalog(custom []Theme) []Theme {
	builtins := builtinThemes()
	if len(custom) == 0 {
		return builtins
	}
	out := make([]Theme, len(builtins)+len(custom))
	copy(out, builtins)
	copy(out[len(builtins):], custom)
	return out
}

// Lookup finds a theme by name (case-insensitive) in themes.
func Lookup(themes []Theme, name string) (Theme, bool) {
	n := strings.ToLower(strings.TrimSpace(name))
	if n == "" {
		return Theme{}, false
	}
	for _, t := range themes {
		if strings.ToLower(t.Name) == n {
			return t, true
		}
	}
	return Theme{}, false
}

// LoadOrDefaultFrom looks up name in themes, then in All(), then Mocha.
func LoadOrDefaultFrom(themes []Theme, name string) Theme {
	if t, ok := Lookup(themes, name); ok {
		return t
	}
	return LoadOrDefault(name)
}

// All returns all available themes: the 9 built-in themes followed by any
// user-defined themes registered via RegisterCustom.
func All() []Theme {
	mu.RLock()
	defer mu.RUnlock()
	return Catalog(custom)
}

// Load returns a theme by name from all registered themes.
// Matching is case-insensitive.
func Load(name string) (Theme, bool) {
	return Lookup(All(), name)
}

// ── YAML loading ──────────────────────────────────────────────────────────────

// LoadFromFile reads a single theme from a YAML file.
func LoadFromFile(path string) (Theme, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Theme{}, fmt.Errorf("load theme: %w", err)
	}
	var t Theme
	if err := yaml.Unmarshal(data, &t); err != nil {
		return Theme{}, fmt.Errorf("parse theme %s: %w", path, err)
	}
	if err := t.validate(); err != nil {
		return Theme{}, fmt.Errorf("invalid theme %s: %w", path, err)
	}
	return t, nil
}

// LoadCustomThemes reads all *.yaml / *.yml theme files from dir.
// Files that cannot be parsed are silently skipped.
func LoadCustomThemes(dir string) ([]Theme, error) {
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("load custom themes: %w", err)
	}

	var themes []Theme
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if !strings.HasSuffix(name, ".yaml") && !strings.HasSuffix(name, ".yml") {
			continue
		}
		t, err := LoadFromFile(filepath.Join(dir, name))
		if err != nil {
			continue // skip invalid themes
		}
		themes = append(themes, t)
	}
	return themes, nil
}

// DefaultThemesDir returns the platform-appropriate directory for user themes.
// (~/.config/ulmi/themes/)
func DefaultThemesDir() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".config", "ulmi", "themes")
}
