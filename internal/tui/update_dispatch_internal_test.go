package tui

import (
	"reflect"
	"runtime"
	"strings"
	"testing"
)

func TestUpdateDispatchers_ArePackageFuncs(t *testing.T) {
	t.Parallel()

	want := []string{
		"updateWindowInput",
		"updatePickerClose",
		"updatePanelDialogs",
		"updateChromeQueue",
		"updateStreamChain",
		"updateBashPs",
		"updateStreamEnd",
		"updateThemeEditor",
		"updateMCPPerms",
		"updateTaskControls",
		"updateTaskEvents",
		"updateSessionResults",
	}
	if len(updateDispatchers) != len(want) {
		t.Fatalf("updateDispatchers length = %d, want %d", len(updateDispatchers), len(want))
	}
	for i, d := range updateDispatchers {
		name := runtime.FuncForPC(reflect.ValueOf(d).Pointer()).Name()
		if strings.Contains(name, ".App.") {
			t.Errorf("updateDispatchers[%d] = %q; want package func, not App method value", i, name)
		}
		if !strings.Contains(name, want[i]) {
			t.Errorf("updateDispatchers[%d] = %q, want %s", i, name, want[i])
		}
	}
}
