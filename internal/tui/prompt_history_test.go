package tui

import (
	"context"
	"errors"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/daniilperestoronin/ulmi/internal/config"
	"github.com/daniilperestoronin/ulmi/internal/logger"
	"github.com/daniilperestoronin/ulmi/internal/logger/logtest"
	"github.com/daniilperestoronin/ulmi/internal/prompthistory"
)

func TestNew_AllocatesPromptHist(t *testing.T) {
	app := New(subagentAskMockProvider{}, "mock/model", nil)
	if app.promptHist == nil {
		t.Fatal("New must allocate promptHist")
	}
}

func TestWithPromptHistory_WritesPromptHist(t *testing.T) {
	app := New(subagentAskMockProvider{}, "mock/model", nil)
	orig := app.promptHist
	app = applyOpt(app, WithPromptHistory(nil, config.PromptHistoryConfig{}))
	if app.promptHist != orig {
		t.Fatal("WithPromptHistory must mutate promptHist, not replace the pointer")
	}
	if app.promptHist.Nav == nil {
		t.Fatal("enabled history must store a navigator on promptHist")
	}
}

func TestApp_Update_AliasesPromptHist(t *testing.T) {
	app := New(subagentAskMockProvider{}, "mock/model", nil,
		WithPromptHistory(nil, config.PromptHistoryConfig{}),
	)
	orig := app.promptHist
	m, _ := app.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	next, ok := m.(App)
	if !ok {
		t.Fatal("Update must return App")
	}
	if next.promptHist != orig {
		t.Fatal("Update must alias promptHist, not replace the pointer")
	}
}

func historyApp(t *testing.T, entries []string) App {
	t.Helper()
	app := New(subagentAskMockProvider{}, "mock/model", nil)
	app = applyOpt(app, WithPromptHistory(nil, config.PromptHistoryConfig{}))
	nav := app.input.HistoryNavigator()
	if nav == nil {
		t.Fatal("expected prompt-history navigator")
	}
	nav.SetEntries(entries)
	m, _ := app.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	return m.(App)
}

func pressKey(t *testing.T, app App, msg tea.KeyPressMsg) App {
	t.Helper()
	m, _ := app.Update(msg)
	return m.(App)
}

func TestApp_HistoryUpPastSlashCommand_DoesNotOpenPicker(t *testing.T) {
	app := historyApp(t, []string{"/model", "older prompt"})

	app = pressKey(t, app, tea.KeyPressMsg{Code: tea.KeyUp, Text: "up"})
	if app.input.Value() != "/model" {
		t.Fatalf("first up: got %q, want /model", app.input.Value())
	}
	if app.overlay.ShowSlashPicker {
		t.Fatal("slash picker must stay closed while recalling /model")
	}

	app = pressKey(t, app, tea.KeyPressMsg{Code: tea.KeyUp, Text: "up"})
	if app.input.Value() != "older prompt" {
		t.Fatalf("second up trapped in picker: got %q, want older prompt", app.input.Value())
	}
	if app.overlay.ShowSlashPicker {
		t.Fatal("slash picker must stay closed while browsing history")
	}

	app = pressKey(t, app, tea.KeyPressMsg{Code: tea.KeyDown, Text: "down"})
	if app.input.Value() != "/model" {
		t.Fatalf("down: got %q, want /model", app.input.Value())
	}
	if app.overlay.ShowSlashPicker {
		t.Fatal("slash picker must stay closed after down to /model")
	}
}

func TestApp_TypingSlash_StillOpensPicker(t *testing.T) {
	app := historyApp(t, []string{"/model"})

	app = pressKey(t, app, tea.KeyPressMsg{Code: '/', Text: "/"})
	if app.input.Value() != "/" {
		t.Fatalf("input = %q, want /", app.input.Value())
	}
	if !app.overlay.ShowSlashPicker {
		t.Fatal("typing / must still open the slash picker")
	}

	app = pressKey(t, app, tea.KeyPressMsg{Code: tea.KeyUp, Text: "up"})
	if app.input.Value() != "/" {
		t.Fatalf("up while picker open must not recall history, got %q", app.input.Value())
	}
	if !app.overlay.ShowSlashPicker {
		t.Fatal("typed-/ picker must keep capturing arrows")
	}
}

func TestApp_EditRecalledSlash_ReopensPicker(t *testing.T) {
	app := historyApp(t, []string{"/model"})

	app = pressKey(t, app, tea.KeyPressMsg{Code: tea.KeyUp, Text: "up"})
	if app.overlay.ShowSlashPicker {
		t.Fatal("picker must be closed while browsing")
	}

	app = pressKey(t, app, tea.KeyPressMsg{Code: tea.KeyBackspace, Text: "backspace"})
	if app.input.Value() != "/mode" {
		t.Fatalf("after edit: got %q, want /mode", app.input.Value())
	}
	if !app.overlay.ShowSlashPicker {
		t.Fatal("editing a recalled slash command should reopen the picker")
	}
}

type failPromptStore struct{ err error }

func (s failPromptStore) Append(context.Context, *prompthistory.Entry) error { return s.err }
func (s failPromptStore) List(context.Context, prompthistory.ListOptions) ([]prompthistory.Entry, error) {
	return nil, s.err
}
func (s failPromptStore) Trim(context.Context, int) error { return s.err }
func (s failPromptStore) Close() error                    { return nil }

func TestReloadPromptHistory_LogsWarnContext(t *testing.T) {
	buf := logtest.Capture(t)
	app := New(subagentAskMockProvider{}, "mock/model", nil)
	app.sess.ID = "sess-hist"
	app = applyOpt(app, WithPromptHistory(failPromptStore{err: errors.New("boom")}, config.PromptHistoryConfig{}))
	if app.promptHist.Store == nil {
		t.Fatal("store must be attached")
	}
	rec := logtest.Find(t, logtest.Records(t, buf), "prompt history list failed")
	if rec["err"] != "boom" {
		t.Errorf("err = %v, want boom", rec["err"])
	}
	if rec[logger.AttrSessionID] != "sess-hist" {
		t.Errorf("session_id = %v, want sess-hist", rec[logger.AttrSessionID])
	}
}
