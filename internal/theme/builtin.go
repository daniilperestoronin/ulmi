package theme

// builtinThemes returns the canonical ordered list of all 28 built-in themes.
// It is a function (not a var) so that the slice is never mutated accidentally.
func builtinThemes() []Theme {
	return []Theme{
		// Original 9
		CatppuccinMocha,
		CatppuccinLatte,
		Dracula,
		Nord,
		Gruvbox,
		SolarizedDark,
		SolarizedLight,
		TokyoNight,
		OneDark,
		// Extended set — 19 additional popular themes
		Helix,
		Monokai,
		RosePine,
		RosePineMoon,
		RosePineDawn,
		Everforest,
		EverforestLight,
		Kanagawa,
		MaterialPalenight,
		AyuDark,
		AyuLight,
		Cobalt2,
		Nightfox,
		Moonfly,
		Oxocarbon,
		TokyoNightStorm,
		Poimandres,
		Sonokai,
		CatppuccinMacchiato,
	}
}

// CatppuccinMocha is a warm dark theme with soft pastel accents.
// This is the default theme; its palette matches the hard-coded defaults from
// the original views.
var CatppuccinMocha = Theme{
	Name:          "catppuccin-mocha",
	Description:   "Warm dark theme with soft pastel accents (default)",
	Background:    "#1e1e2e",
	StatusBarBg:   "#313244",
	Normal:        "#cdd6f4",
	Muted:         "#6c7086",
	Primary:       "#89b4fa",
	Success:       "#a6e3a1",
	Warning:       "#f9e2af",
	Error:         "#f38ba8",
	Info:          "#89dceb",
	Accent:        "#cba6f7",
	Border:        "#585b70",
	BorderFocused: "#89b4fa",
}

// CatppuccinLatte is the light variant of Catppuccin.
var CatppuccinLatte = Theme{
	Name:          "catppuccin-latte",
	Description:   "Warm light theme — the light sister of Mocha",
	Background:    "#eff1f5",
	StatusBarBg:   "#e6e9ef",
	Normal:        "#4c4f69",
	Muted:         "#8c8fa1",
	Primary:       "#1e66f5",
	Success:       "#40a02b",
	Warning:       "#df8e1d",
	Error:         "#d20f39",
	Info:          "#04a5e5",
	Accent:        "#8839ef",
	Border:        "#acb0be",
	BorderFocused: "#1e66f5",
}

// Dracula is a dark purple-toned theme inspired by the Dracula color scheme.
var Dracula = Theme{
	Name:          "dracula",
	Description:   "Dark purple-toned theme",
	Background:    "#282a36",
	StatusBarBg:   "#44475a",
	Normal:        "#f8f8f2",
	Muted:         "#6272a4",
	Primary:       "#bd93f9",
	Success:       "#50fa7b",
	Warning:       "#f1fa8c",
	Error:         "#ff5555",
	Info:          "#8be9fd",
	Accent:        "#ff79c6",
	Border:        "#44475a",
	BorderFocused: "#bd93f9",
}

// Nord is a cool arctic blue-toned theme.
var Nord = Theme{
	Name:          "nord",
	Description:   "Arctic, bluish color palette",
	Background:    "#2e3440",
	StatusBarBg:   "#3b4252",
	Normal:        "#d8dee9",
	Muted:         "#4c566a",
	Primary:       "#5e81ac",
	Success:       "#a3be8c",
	Warning:       "#ebcb8b",
	Error:         "#bf616a",
	Info:          "#88c0d0",
	Accent:        "#b48ead",
	Border:        "#3b4252",
	BorderFocused: "#5e81ac",
}

// Gruvbox is a retro-groove dark theme with warm earth tones.
var Gruvbox = Theme{
	Name:          "gruvbox",
	Description:   "Retro groove — warm, earthy, dark",
	Background:    "#282828",
	StatusBarBg:   "#3c3836",
	Normal:        "#ebdbb2",
	Muted:         "#928374",
	Primary:       "#458588",
	Success:       "#b8bb26",
	Warning:       "#fabd2f",
	Error:         "#fb4934",
	Info:          "#83a598",
	Accent:        "#d3869b",
	Border:        "#3c3836",
	BorderFocused: "#458588",
}

// SolarizedDark is the classic Solarized dark theme.
var SolarizedDark = Theme{
	Name:          "solarized-dark",
	Description:   "Classic Solarized dark",
	Background:    "#002b36",
	StatusBarBg:   "#073642",
	Normal:        "#839496",
	Muted:         "#586e75",
	Primary:       "#268bd2",
	Success:       "#859900",
	Warning:       "#b58900",
	Error:         "#dc322f",
	Info:          "#2aa198",
	Accent:        "#6c71c4",
	Border:        "#073642",
	BorderFocused: "#268bd2",
}

// SolarizedLight is the classic Solarized light theme.
var SolarizedLight = Theme{
	Name:          "solarized-light",
	Description:   "Classic Solarized light",
	Background:    "#fdf6e3",
	StatusBarBg:   "#eee8d5",
	Normal:        "#657b83",
	Muted:         "#93a1a1",
	Primary:       "#268bd2",
	Success:       "#859900",
	Warning:       "#b58900",
	Error:         "#dc322f",
	Info:          "#2aa198",
	Accent:        "#6c71c4",
	Border:        "#eee8d5",
	BorderFocused: "#268bd2",
}

// TokyoNight is a dark theme inspired by Tokyo's night city lights.
var TokyoNight = Theme{
	Name:          "tokyo-night",
	Description:   "Dark neon, inspired by Tokyo at night",
	Background:    "#1a1b26",
	StatusBarBg:   "#292e42",
	Normal:        "#a9b1d6",
	Muted:         "#565f89",
	Primary:       "#7aa2f7",
	Success:       "#9ece6a",
	Warning:       "#e0af68",
	Error:         "#f7768e",
	Info:          "#7dcfff",
	Accent:        "#bb9af7",
	Border:        "#292e42",
	BorderFocused: "#7aa2f7",
}

// OneDark is based on the Atom One Dark color scheme.
var OneDark = Theme{
	Name:          "one-dark",
	Description:   "Based on Atom One Dark",
	Background:    "#282c34",
	StatusBarBg:   "#3e4451",
	Normal:        "#abb2bf",
	Muted:         "#5c6370",
	Primary:       "#61afef",
	Success:       "#98c379",
	Warning:       "#e5c07b",
	Error:         "#e06c75",
	Info:          "#56b6c2",
	Accent:        "#c678dd",
	Border:        "#3e4451",
	BorderFocused: "#61afef",
}
