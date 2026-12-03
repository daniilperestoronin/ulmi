package perm

import (
	"fmt"

	"github.com/daniilperestoronin/ulmi/internal/permission"
)

// StatusFields are status-bar mode/preset strings.
func (p *State) StatusFields() (mode, preset string) {
	if p == nil {
		return "", ""
	}
	mode = string(p.Mode)
	if p.Preset != permission.PresetManual && p.Preset != "" {
		preset = string(p.Preset)
	}
	return mode, preset
}

// CycleNotice is the chat line after Shift+Tab cycles session mode.
func CycleNotice(mode permission.SessionMode) string {
	return fmt.Sprintf("✦ Mode: %s", mode)
}

// PlanIdleNotice is /plan with no prompt.
func PlanIdleNotice() string {
	return "✦ Mode: plan (read-only). Shift+Tab to cycle, /ask or /build to switch."
}

// AskIdleNotice is /ask with no prompt.
func AskIdleNotice() string {
	return "✦ Mode: ask (read-only). Shift+Tab to cycle, /plan or /build to switch."
}

// BuildNotice is /build confirmation.
func BuildNotice() string {
	return "✦ Mode: build"
}

// PersistNotice is the chat line after saving the permissions overlay.
func PersistNotice(err error) (notice, status string) {
	if err != nil {
		return fmt.Sprintf("⚠  save permissions: %v", err), "save failed"
	}
	return "✓ Permissions saved to global config", "saved"
}
