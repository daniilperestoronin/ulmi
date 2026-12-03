package permission

import "strings"

// SessionMode is the product-level capability mode for a chat session.
// It is orthogonal to agent profiles and permission presets.
type SessionMode string

const (
	// ModeBuild is the default full-capability coding mode.
	ModeBuild SessionMode = "build"
	// ModePlan is read-only research that produces an actionable plan.
	ModePlan SessionMode = "plan"
	// ModeAsk is read-only Q&A without the plan ritual.
	ModeAsk SessionMode = "ask"
)

// ModeAgent is a deprecated alias for ModeBuild (legacy config / APIs).
const ModeAgent = ModeBuild

// ParseSessionMode converts a string to SessionMode. Unknown values become ModeBuild.
// "agent" is accepted as a legacy alias for "build".
func ParseSessionMode(s string) SessionMode {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "plan":
		return ModePlan
	case "ask":
		return ModeAsk
	case "build", "agent", "":
		return ModeBuild
	default:
		return ModeBuild
	}
}

// CycleSessionMode returns the next mode in build → plan → ask → build.
func CycleSessionMode(m SessionMode) SessionMode {
	switch m {
	case ModeBuild:
		return ModePlan
	case ModePlan:
		return ModeAsk
	default:
		return ModeBuild
	}
}

// IsReadonly reports whether the mode hard-blocks mutating tools.
func (m SessionMode) IsReadonly() bool {
	return m == ModePlan || m == ModeAsk
}

// Preset is a session-level approval baseline layered under rules/agent overrides.
type Preset string

const (
	// PresetManual keeps the classic ask-before-risky-actions behaviour.
	PresetManual Preset = "manual"
	// PresetAcceptEdits auto-allows file mutations (edit category); bash still follows policy.
	PresetAcceptEdits Preset = "accept_edits"
	// PresetDontAsk turns Ask into Deny (CI / locked-down).
	PresetDontAsk Preset = "dont_ask"
)

// ParsePreset converts a string to Preset. Unknown values become PresetManual.
func ParsePreset(s string) Preset {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "accept_edits", "acceptedits", "accept-edits":
		return PresetAcceptEdits
	case "dont_ask", "dontask", "dont-ask":
		return PresetDontAsk
	default:
		return PresetManual
	}
}

// CyclePreset returns the next preset in manual → accept_edits → dont_ask → manual.
func CyclePreset(p Preset) Preset {
	switch p {
	case PresetManual:
		return PresetAcceptEdits
	case PresetAcceptEdits:
		return PresetDontAsk
	default:
		return PresetManual
	}
}

// ReadonlyTools lists tools allowed when SessionMode is plan or ask.
var ReadonlyTools = []string{
	"read", "glob", "grep", "list",
	"webfetch", "websearch", "question",
}

// IsMutatingTool reports whether toolName can change files or run arbitrary commands.
func IsMutatingTool(toolName string) bool {
	switch toolName {
	case "write", "edit", "delete", "patch", "bash", "task":
		return true
	default:
		return false
	}
}

// IsEditTool reports whether toolName is a filesystem mutation (not bash).
func IsEditTool(toolName string) bool {
	switch toolName {
	case "write", "edit", "delete", "patch":
		return true
	default:
		return false
	}
}

// ModeSystemPreamble returns an extra system-prompt block for plan/ask modes.
// Empty for ModeBuild.
func ModeSystemPreamble(mode SessionMode) string {
	switch mode {
	case ModePlan:
		return strings.TrimSpace(`
You are currently in **plan** mode (read-only).

Rules:
- Explore the codebase with read-only tools only (including webfetch/websearch when needed).
- Use the question tool to clarify ambiguous requirements.
- Produce a clear, actionable plan describing what you would change.
- Do NOT modify files, run shell commands, or spawn sub-agents.
- If asked to implement now, outline the plan and ask the user to switch to build mode (Shift+Tab or /build).
`)
	case ModeAsk:
		return strings.TrimSpace(`
You are currently in **ask** mode (read-only).

Rules:
- Answer questions using read-only tools only (including webfetch/websearch when needed).
- Use the question tool when you need a decision from the user.
- Do NOT modify files, run shell commands, spawn sub-agents, or produce a formal implementation plan ritual.
- Prefer concise, direct answers grounded in the codebase.
`)
	default:
		return ""
	}
}
