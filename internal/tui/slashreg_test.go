package tui

import (
	"strings"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/customcmd"
	"github.com/daniilperestoronin/ulmi/internal/slash"
)

func TestApp_New_ConstructsSlashRegistry(t *testing.T) {
	app := New(streamBufMockProvider{}, "ollama/qwen3", nil)
	if app.slashReg == nil {
		t.Fatal("New must construct a slash registry")
	}
	cmd, ok := app.slashReg.Parse("/help")
	if !ok || cmd.Action != slash.ActionHelp {
		t.Fatalf("builtin Parse = %+v ok=%v", cmd, ok)
	}
}

func TestApp_WithSlashRegistry_ReplacesSet(t *testing.T) {
	custom := slash.NewRegistry([]customcmd.Command{{
		Name:        "ship",
		Description: "Ship it",
	}})
	app := New(streamBufMockProvider{}, "ollama/qwen3", nil, WithSlashRegistry(custom))
	if app.slashReg != custom {
		t.Fatal("WithSlashRegistry must store the given registry")
	}
	if _, ok := app.slashReg.Custom("ship"); !ok {
		t.Fatal("injected registry must keep custom commands")
	}
}

func TestApp_WithSlashRegistry_NilUsesBuiltins(t *testing.T) {
	app := New(streamBufMockProvider{}, "ollama/qwen3", nil, WithSlashRegistry(nil))
	if app.slashReg == nil {
		t.Fatal("nil registry must be replaced")
	}
	if _, ok := app.slashReg.Parse("/help"); !ok {
		t.Fatal("replacement registry must include builtins")
	}
}

func TestApp_TwoInstances_IndependentSlashSets(t *testing.T) {
	a := New(streamBufMockProvider{}, "ollama/qwen3", nil, WithSlashRegistry(
		slash.NewRegistry([]customcmd.Command{{Name: "alpha"}}),
	))
	b := New(streamBufMockProvider{}, "ollama/qwen3", nil, WithSlashRegistry(
		slash.NewRegistry([]customcmd.Command{{Name: "beta"}}),
	))
	if _, ok := a.slashReg.Custom("alpha"); !ok {
		t.Fatal("app A must see /alpha")
	}
	if _, ok := a.slashReg.Custom("beta"); ok {
		t.Fatal("app A must not see /beta")
	}
	if _, ok := b.slashReg.Custom("beta"); !ok {
		t.Fatal("app B must see /beta")
	}
	if _, ok := b.slashReg.Custom("alpha"); ok {
		t.Fatal("app B must not see /alpha")
	}
}

func TestHandleCustomSlash_UsesInjectedRegistry(t *testing.T) {
	reg := slash.NewRegistry([]customcmd.Command{{
		Name:     "lint",
		Template: "Run on {{args}}",
	}})
	app := New(streamBufMockProvider{}, "ollama/qwen3", nil, WithSlashRegistry(reg))
	m, _ := handleCustomSlash(app, slash.Command{
		Name:   "lint",
		Action: slash.ActionCustom,
		Custom: true,
	}, "pkg", "/lint pkg")
	next, ok := m.(App)
	if !ok {
		t.Fatalf("handleCustomSlash type = %T", m)
	}
	var unknown, user bool
	for _, msg := range next.chat.Messages() {
		if strings.Contains(msg.Content, "Unknown custom command") {
			unknown = true
		}
		if msg.Role == "user" && strings.Contains(msg.Content, "/lint") {
			user = true
		}
	}
	if unknown {
		t.Fatal("injected /lint must resolve on App.slashReg, not the process global")
	}
	if !user {
		t.Fatalf("expected /lint user message, got %+v", next.chat.Messages())
	}
}

func TestHandleCustomSlash_UnknownWithoutCustom(t *testing.T) {
	app := New(streamBufMockProvider{}, "ollama/qwen3", nil)
	m, _ := handleCustomSlash(app, slash.Command{
		Name:   "lint",
		Action: slash.ActionCustom,
		Custom: true,
	}, "", "/lint")
	next, ok := m.(App)
	if !ok {
		t.Fatalf("handleCustomSlash type = %T", m)
	}
	found := false
	for _, msg := range next.chat.Messages() {
		if strings.Contains(msg.Content, "Unknown custom command") {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected unknown-custom warning, got %+v", next.chat.Messages())
	}
}

func TestApp_SlashPicker_UsesInjectedRegistry(t *testing.T) {
	reg := slash.NewRegistry([]customcmd.Command{{
		Name:        "zzuniqcmd",
		Description: "only this App",
	}})
	app := New(streamBufMockProvider{}, "ollama/qwen3", nil, WithSlashRegistry(reg))
	app.input.SetValue("/zzuniq")
	app = refreshSlashPicker(app)
	if !app.overlay.ShowSlashPicker {
		t.Fatal("picker must open for an injected custom command")
	}
	cmd, ok := app.overlay.SlashPicker.Selected()
	if !ok || cmd.Name != "zzuniqcmd" {
		t.Fatalf("selected = %+v ok=%v", cmd, ok)
	}

	other := New(streamBufMockProvider{}, "ollama/qwen3", nil)
	other.input.SetValue("/zzuniq")
	other = refreshSlashPicker(other)
	if other.overlay.ShowSlashPicker {
		t.Fatal("default registry must not list another App's custom command")
	}
}
