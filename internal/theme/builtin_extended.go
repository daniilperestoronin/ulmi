package theme

// ── Extended built-in themes ──────────────────────────────────────────────────

// Helix is the official default theme from the Helix editor (theme.toml).
// It uses a deep violet/purple palette: midnight bg, lavender text, lilac accents.
var Helix = Theme{
	Name:          "helix",
	Description:   "Helix editor default — deep violet bg, lavender text",
	Background:    "#3b224c",
	StatusBarBg:   "#281733",
	Normal:        "#a4a0e8",
	Muted:         "#5a5977",
	Primary:       "#dbbfef",
	Success:       "#9ff28f",
	Warning:       "#e8dca0",
	Error:         "#f47868",
	Info:          "#697c81",
	Accent:        "#6f44f0",
	Border:        "#452859",
	BorderFocused: "#dbbfef",
}

// Monokai is the classic Sublime Text dark theme by Wimer Hazenberg (2006).
var Monokai = Theme{
	Name:          "monokai",
	Description:   "Classic Sublime Text dark theme by Wimer Hazenberg",
	Background:    "#272822",
	StatusBarBg:   "#3e3d32",
	Normal:        "#f8f8f2",
	Muted:         "#75715e",
	Primary:       "#66d9ef",
	Success:       "#a6e22e",
	Warning:       "#e6db74",
	Error:         "#f92672",
	Info:          "#66d9ef",
	Accent:        "#ae81ff",
	Border:        "#3e3d32",
	BorderFocused: "#66d9ef",
}

// RosePine is the main dark variant of the Rosé Pine theme.
var RosePine = Theme{
	Name:          "rose-pine",
	Description:   "Rosé Pine — soho vibes, dark",
	Background:    "#191724",
	StatusBarBg:   "#1f1d2e",
	Normal:        "#e0def4",
	Muted:         "#6e6a86",
	Primary:       "#31748f",
	Success:       "#9ccfd8",
	Warning:       "#f6c177",
	Error:         "#eb6f92",
	Info:          "#9ccfd8",
	Accent:        "#c4a7e7",
	Border:        "#26233a",
	BorderFocused: "#31748f",
}

// RosePineMoon is the moon variant of Rosé Pine — deeper midnight tone.
var RosePineMoon = Theme{
	Name:          "rose-pine-moon",
	Description:   "Rosé Pine Moon — midnight variant",
	Background:    "#232136",
	StatusBarBg:   "#2a273f",
	Normal:        "#e0def4",
	Muted:         "#6e6a86",
	Primary:       "#3e8fb0",
	Success:       "#9ccfd8",
	Warning:       "#f6c177",
	Error:         "#eb6f92",
	Info:          "#9ccfd8",
	Accent:        "#c4a7e7",
	Border:        "#2a273f",
	BorderFocused: "#3e8fb0",
}

// RosePineDawn is the warm light variant of Rosé Pine.
var RosePineDawn = Theme{
	Name:          "rose-pine-dawn",
	Description:   "Rosé Pine Dawn — warm light variant",
	Background:    "#faf4ed",
	StatusBarBg:   "#f2e9e1",
	Normal:        "#575279",
	Muted:         "#9893a5",
	Primary:       "#286983",
	Success:       "#56949f",
	Warning:       "#ea9d34",
	Error:         "#b4637a",
	Info:          "#56949f",
	Accent:        "#907aa9",
	Border:        "#f2e9e1",
	BorderFocused: "#286983",
}

// Everforest is the warm dark nature-inspired theme by sainnhe (medium contrast default).
var Everforest = Theme{
	Name:          "everforest",
	Description:   "Everforest dark — warm, nature-inspired",
	Background:    "#2d353b",
	StatusBarBg:   "#343f44",
	Normal:        "#d3c6aa",
	Muted:         "#859289",
	Primary:       "#7fbbb3",
	Success:       "#a7c080",
	Warning:       "#dbbc7f",
	Error:         "#e67e80",
	Info:          "#7fbbb3",
	Accent:        "#d699b6",
	Border:        "#343f44",
	BorderFocused: "#7fbbb3",
}

// EverforestLight is the warm light variant of Everforest by sainnhe.
var EverforestLight = Theme{
	Name:          "everforest-light",
	Description:   "Everforest light — warm, nature-inspired",
	Background:    "#fdf6e3",
	StatusBarBg:   "#f4f0d9",
	Normal:        "#5c6a72",
	Muted:         "#a6b0a0",
	Primary:       "#3a94a5",
	Success:       "#8da101",
	Warning:       "#dfa000",
	Error:         "#f85552",
	Info:          "#3a94a5",
	Accent:        "#df69ba",
	Border:        "#f4f0d9",
	BorderFocused: "#3a94a5",
}

// Kanagawa is the Japanese ink-inspired dark theme (rebelot/kanagawa.nvim, Wave variant).
var Kanagawa = Theme{
	Name:          "kanagawa",
	Description:   "Kanagawa Wave — Japanese ink, dark",
	Background:    "#1f1f28",
	StatusBarBg:   "#16161d",
	Normal:        "#dcd7ba",
	Muted:         "#54546d",
	Primary:       "#7e9cd8",
	Success:       "#98bb6c",
	Warning:       "#ff9e3b",
	Error:         "#e82424",
	Info:          "#7fb4ca",
	Accent:        "#957fb8",
	Border:        "#2a2a37",
	BorderFocused: "#7e9cd8",
}

// MaterialPalenight is the purple-toned dark variant of Material Theme (material-theme.com).
var MaterialPalenight = Theme{
	Name:          "material-palenight",
	Description:   "Material Palenight — purple-toned dark",
	Background:    "#292d3e",
	StatusBarBg:   "#34324a",
	Normal:        "#a6accd",
	Muted:         "#676e95",
	Primary:       "#82aaff",
	Success:       "#c3e88d",
	Warning:       "#ffcb6b",
	Error:         "#f07178",
	Info:          "#89ddff",
	Accent:        "#c792ea",
	Border:        "#34394f",
	BorderFocused: "#82aaff",
}

// AyuDark is the minimal dark variant of the Ayu theme (ayu-theme/ayu-colors).
var AyuDark = Theme{
	Name:          "ayu-dark",
	Description:   "Ayu dark — minimal, high-contrast",
	Background:    "#0d1017",
	StatusBarBg:   "#10141c",
	Normal:        "#bfbdb6",
	Muted:         "#6c7380",
	Primary:       "#59c2ff",
	Success:       "#aad94c",
	Warning:       "#ffb454",
	Error:         "#f26d78",
	Info:          "#95e6cb",
	Accent:        "#e6b450",
	Border:        "#10141c",
	BorderFocused: "#59c2ff",
}

// AyuLight is the minimal light variant of the Ayu theme (ayu-theme/ayu-colors).
var AyuLight = Theme{
	Name:          "ayu-light",
	Description:   "Ayu light — minimal, clean",
	Background:    "#fcfcfc",
	StatusBarBg:   "#f3f4f5",
	Normal:        "#575f66",
	Muted:         "#abb0b6",
	Primary:       "#399ee6",
	Success:       "#86b300",
	Warning:       "#f29718",
	Error:         "#f26d78",
	Info:          "#4cbf99",
	Accent:        "#e6b450",
	Border:        "#f3f4f5",
	BorderFocused: "#399ee6",
}

// Cobalt2 is the bold blue theme by Wes Bos.
var Cobalt2 = Theme{
	Name:          "cobalt2",
	Description:   "Cobalt2 — bold cobalt blue by Wes Bos",
	Background:    "#193549",
	StatusBarBg:   "#0d3a58",
	Normal:        "#ffffff",
	Muted:         "#6997b5",
	Primary:       "#ffc600",
	Success:       "#3ad900",
	Warning:       "#ffc600",
	Error:         "#ff2600",
	Info:          "#9effff",
	Accent:        "#ff9d00",
	Border:        "#0d3a58",
	BorderFocused: "#ffc600",
}

// Nightfox is the deep ocean dark theme from EdenEast/nightfox.nvim.
var Nightfox = Theme{
	Name:          "nightfox",
	Description:   "Nightfox — deep ocean dark",
	Background:    "#192330",
	StatusBarBg:   "#131a24",
	Normal:        "#cdcecf",
	Muted:         "#738091",
	Primary:       "#719cd6",
	Success:       "#81b29a",
	Warning:       "#dbc074",
	Error:         "#c94f6d",
	Info:          "#63cdcf",
	Accent:        "#9d79d6",
	Border:        "#212e3f",
	BorderFocused: "#719cd6",
}

// Moonfly is a terminal-first dark charcoal theme by bluz71 (bluz71/vim-moonfly-colors).
var Moonfly = Theme{
	Name:          "moonfly",
	Description:   "Moonfly — terminal-first dark charcoal",
	Background:    "#080808",
	StatusBarBg:   "#323437",
	Normal:        "#bdbdbd",
	Muted:         "#585858",
	Primary:       "#80a0ff",
	Success:       "#8cc85f",
	Warning:       "#e3c78a",
	Error:         "#ff5d5d",
	Info:          "#79dac8",
	Accent:        "#cf87e8",
	Border:        "#323437",
	BorderFocused: "#80a0ff",
}

// Oxocarbon is the IBM Carbon design-inspired dark theme (nyoom-engineering/oxocarbon.nvim).
var Oxocarbon = Theme{
	Name:          "oxocarbon",
	Description:   "Oxocarbon — IBM Carbon design dark",
	Background:    "#161616",
	StatusBarBg:   "#262626",
	Normal:        "#f4f4f4",
	Muted:         "#525252",
	Primary:       "#78a9ff",
	Success:       "#42be65",
	Warning:       "#f1c21b",
	Error:         "#ee5396",
	Info:          "#3ddbd9",
	Accent:        "#be95ff",
	Border:        "#262626",
	BorderFocused: "#78a9ff",
}

// TokyoNightStorm is the Storm variant of Tokyo Night (folke/tokyonight.nvim).
var TokyoNightStorm = Theme{
	Name:          "tokyo-night-storm",
	Description:   "Tokyo Night Storm — slightly lighter bg variant",
	Background:    "#24283b",
	StatusBarBg:   "#1f2335",
	Normal:        "#c0caf5",
	Muted:         "#545c7e",
	Primary:       "#7aa2f7",
	Success:       "#9ece6a",
	Warning:       "#e0af68",
	Error:         "#f7768e",
	Info:          "#7dcfff",
	Accent:        "#bb9af7",
	Border:        "#292e42",
	BorderFocused: "#7aa2f7",
}

// Poimandres is a deep space dark theme popular in the web/TS community.
var Poimandres = Theme{
	Name:          "poimandres",
	Description:   "Poimandres — deep space dark, web/TS community favourite",
	Background:    "#1b1e28",
	StatusBarBg:   "#252834",
	Normal:        "#e4f0fb",
	Muted:         "#6b6f8a",
	Primary:       "#add7ff",
	Success:       "#5de4c7",
	Warning:       "#fffac2",
	Error:         "#d0679d",
	Info:          "#89ddff",
	Accent:        "#f087bd",
	Border:        "#252834",
	BorderFocused: "#add7ff",
}

// Sonokai is a vibrant dark theme by sainnhe (Shusia variant, sainnhe/sonokai).
var Sonokai = Theme{
	Name:          "sonokai",
	Description:   "Sonokai Shusia — vibrant dark by sainnhe",
	Background:    "#2d2a2e",
	StatusBarBg:   "#3b383e",
	Normal:        "#e3e1e4",
	Muted:         "#848089",
	Primary:       "#7accd7",
	Success:       "#9ecd6f",
	Warning:       "#e5c463",
	Error:         "#f85e84",
	Info:          "#7accd7",
	Accent:        "#ab9df2",
	Border:        "#3b383e",
	BorderFocused: "#7accd7",
}

// CatppuccinMacchiato is the mid-tone Macchiato variant of Catppuccin (catppuccin/catppuccin).
var CatppuccinMacchiato = Theme{
	Name:          "catppuccin-macchiato",
	Description:   "Catppuccin Macchiato — mid-tone between Latte and Mocha",
	Background:    "#24273a",
	StatusBarBg:   "#1e2030",
	Normal:        "#cad3f5",
	Muted:         "#6e738d",
	Primary:       "#8aadf4",
	Success:       "#a6da95",
	Warning:       "#eed49f",
	Error:         "#ed8796",
	Info:          "#91d7e3",
	Accent:        "#c6a0f6",
	Border:        "#363a4f",
	BorderFocused: "#8aadf4",
}
