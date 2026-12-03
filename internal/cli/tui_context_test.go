package cli

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/daniilperestoronin/ulmi/internal/config"
	"github.com/daniilperestoronin/ulmi/internal/llm"
	"github.com/daniilperestoronin/ulmi/internal/logger"
	"github.com/daniilperestoronin/ulmi/internal/logger/logtest"
	"github.com/daniilperestoronin/ulmi/internal/session"
	"github.com/daniilperestoronin/ulmi/internal/tui"
)

// resumeMockProvider is a no-op LLM used to construct a TUI App in tests.
type resumeMockProvider struct{}

func (resumeMockProvider) ID() string          { return "mock" }
func (resumeMockProvider) SupportsTools() bool { return false }
func (resumeMockProvider) Send(context.Context, *llm.Request) (*llm.Response, error) {
	return &llm.Response{Content: "ok"}, nil
}
func (resumeMockProvider) Stream(context.Context, *llm.Request) (llm.StreamIterator, error) {
	return nil, errors.New("not used")
}

func TestLaunchTUI_WiresContextThemesAndGetwd(t *testing.T) {
	t.Parallel()
	data, err := os.ReadFile("tui.go")
	if err != nil {
		t.Fatalf("read tui.go: %v", err)
	}
	src := string(data)
	for _, want := range []string{
		"tea.WithContext(ctx)",
		"context.WithTimeout(context.WithoutCancel(ctx)",
		"tui.WithParentContext(ctx)",
		"tui.WithThemes(customThemes)",
		`working directory: %w`,
	} {
		if !strings.Contains(src, want) {
			t.Errorf("tui.go must contain %q", want)
		}
	}
	if strings.Contains(src, "theme.RegisterCustom") {
		t.Error("launchTUI must not RegisterCustom; picker reads WithThemes catalog")
	}
}

func TestApplyTUIOptions_AppliesConstructorOptions(t *testing.T) {
	app := tui.New(resumeMockProvider{}, "mock/model", nil)
	next := applyTUIOptions(app, tui.WithTheme("nord"))
	if next.Theme().Name != "nord" {
		t.Fatalf("Theme = %q, want nord", next.Theme().Name)
	}
}

func TestResumeTUISession_LoadHonorsCanceledContext(t *testing.T) {
	t.Parallel()

	store, err := session.OpenContext(t.Context(), config.SessionsConfig{
		Storage: "sqlite",
		Path:    filepath.Join(t.TempDir(), "sessions.db"),
	})
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	sess := &session.Session{Title: "resume", Model: "mock/model"}
	if err := store.Save(t.Context(), sess); err != nil {
		t.Fatalf("save: %v", err)
	}

	app := tui.New(resumeMockProvider{}, "mock/model", nil)
	_, cmd := app.Update(tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})
	if cmd == nil {
		t.Fatal("expected quit cmd that cancels App.Context")
	}

	_, err = resumeTUISession(app, launchOpts{sessionID: sess.ID}, store)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("resumeTUISession: %v, want context.Canceled", err)
	}
}

type failListStore struct{ err error }

func (s failListStore) Save(context.Context, *session.Session) error { return nil }
func (s failListStore) Load(context.Context, string) (*session.Session, error) {
	return nil, session.ErrNotFound
}
func (s failListStore) List(context.Context, session.ListOptions) ([]*session.Session, error) {
	return nil, s.err
}
func (s failListStore) Delete(context.Context, string) error { return nil }
func (s failListStore) Close() error                         { return nil }

func TestResumeTUISession_ListWarnIncludesSessionID(t *testing.T) {
	buf := logtest.Capture(t)
	app := tui.New(resumeMockProvider{}, "mock/model", nil)
	app = applyTUIOptions(app, tui.WithSession(&session.Session{ID: "sess-list", Model: "mock/model"}))
	_, err := resumeTUISession(app, launchOpts{continueFlag: true}, failListStore{err: errors.New("list boom")})
	if err != nil {
		t.Fatalf("resumeTUISession: %v", err)
	}
	rec := logtest.Find(t, logtest.Records(t, buf), "list sessions failed")
	if rec["err"] != "list boom" {
		t.Errorf("err = %v", rec["err"])
	}
	if rec[logger.AttrSessionID] != "sess-list" {
		t.Errorf("session_id = %v, want sess-list", rec[logger.AttrSessionID])
	}
}
