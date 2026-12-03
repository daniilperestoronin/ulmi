package chrome_test

import (
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/daniilperestoronin/ulmi/internal/tui/chrome"
)

func TestState_HandleStripKey_ComposerIgnored(t *testing.T) {
	t.Parallel()
	c := chrome.New()
	_, consumed, swallow := c.HandleStripKey(tea.KeyPressMsg{}, "j")
	if consumed || swallow {
		t.Fatal("composer focus must not consume strip keys")
	}
}

func TestState_HandleStripKey_SwallowsUnknownOnQueue(t *testing.T) {
	t.Parallel()
	c := chrome.New()
	c.Focus = chrome.FocusQueue
	_, consumed, swallow := c.HandleStripKey(tea.KeyPressMsg{}, "a")
	if consumed || !swallow {
		t.Fatal("queue focus must swallow keys the strip does not handle")
	}
}
