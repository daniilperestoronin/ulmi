package tui

import (
	"reflect"
	"runtime"
	"strings"
	"testing"
)

func TestKeyRouters_PriorityOrder(t *testing.T) {
	t.Parallel()

	want := []string{
		"handleModalKey",
		"handleSlashPickerKey",
		"handleMentionPickerKey",
		"handleLeaderKey",
		"handleDirectBindingKey",
		"handleChromeFocusKey",
	}
	if len(keyRouters) != len(want) {
		t.Fatalf("keyRouters length = %d, want %d (overlay vs slash/@/$ order)", len(keyRouters), len(want))
	}
	for i, r := range keyRouters {
		name := runtime.FuncForPC(reflect.ValueOf(r).Pointer()).Name()
		if strings.Contains(name, ".App.") {
			t.Errorf("keyRouters[%d] = %q; want package func, not App method value", i, name)
		}
		if !strings.Contains(name, want[i]) {
			t.Errorf("keyRouters[%d] = %q, want %s", i, name, want[i])
		}
	}
}
