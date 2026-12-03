package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"
)

func TestIsChatScrollKey(t *testing.T) {
	t.Helper()

	tests := []struct {
		name string
		msg  tea.KeyPressMsg
		want bool
	}{
		{"pgup code", tea.KeyPressMsg(tea.Key{Code: tea.KeyPgUp}), true},
		{"pgdown code", tea.KeyPressMsg(tea.Key{Code: tea.KeyPgDown}), true},
		{"up code", tea.KeyPressMsg(tea.Key{Code: tea.KeyUp}), true},
		{"down code", tea.KeyPressMsg(tea.Key{Code: tea.KeyDown}), true},
		{"pgup string", tea.KeyPressMsg(tea.Key{Text: "pgup"}), true},
		{"half page up", tea.KeyPressMsg(tea.Key{Text: "u"}), true},
		{"y confirm", tea.KeyPressMsg(tea.Key{Text: "y"}), false},
		{"enter", tea.KeyPressMsg(tea.Key{Code: tea.KeyEnter}), false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Helper()
			if got := isChatScrollKey(tt.msg); got != tt.want {
				t.Errorf("isChatScrollKey() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestIsPageScrollKey(t *testing.T) {
	tests := []struct {
		name string
		msg  tea.KeyPressMsg
		want bool
	}{
		{"pgup", tea.KeyPressMsg(tea.Key{Code: tea.KeyPgUp}), true},
		{"pgdown", tea.KeyPressMsg(tea.Key{Code: tea.KeyPgDown}), true},
		{"ctrl+u", tea.KeyPressMsg(tea.Key{Code: 'u', Mod: tea.ModCtrl}), true},
		{"up", tea.KeyPressMsg(tea.Key{Code: tea.KeyUp}), false},
		{"down", tea.KeyPressMsg(tea.Key{Code: tea.KeyDown}), false},
		{"space", tea.KeyPressMsg(tea.Key{Code: tea.KeySpace}), false},
		{"j", tea.KeyPressMsg(tea.Key{Text: "j"}), false},
		{"enter", tea.KeyPressMsg(tea.Key{Code: tea.KeyEnter}), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := isPageScrollKey(tt.msg); got != tt.want {
				t.Errorf("isPageScrollKey() = %v, want %v", got, tt.want)
			}
		})
	}
}
