package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"strings"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/config"
	"github.com/daniilperestoronin/ulmi/internal/logger/logtest"
	"github.com/daniilperestoronin/ulmi/internal/tool"
)

type closeErrClient struct {
	closeErr error
	closes   int
}

func (c *closeErrClient) ListTools(context.Context) ([]ToolDef, error) { return nil, nil }
func (c *closeErrClient) Call(context.Context, string, json.RawMessage) (string, error) {
	return "", nil
}
func (c *closeErrClient) ListResources(context.Context) ([]ResourceDef, error) { return nil, nil }
func (c *closeErrClient) ReadResource(context.Context, string) ([]ResourceContent, error) {
	return nil, nil
}
func (c *closeErrClient) ListPrompts(context.Context) ([]PromptDef, error) { return nil, nil }
func (c *closeErrClient) GetPrompt(context.Context, string, map[string]string) ([]PromptMessage, error) {
	return nil, nil
}
func (c *closeErrClient) Close(context.Context) error {
	c.closes++
	return c.closeErr
}

func managerWithClient(t *testing.T, name string, client Client) *Manager {
	t.Helper()
	mgr := NewManager(tool.NewRegistry())
	mgr.configs[name] = config.MCPServerConfig{Type: "remote", URL: "http://127.0.0.1:1", Enabled: true}
	mgr.order = append(mgr.order, name)
	mgr.states[name] = &ServerState{Name: name, Status: StatusConnected, Client: client}
	return mgr
}

func findCloseFailed(t *testing.T, recs []map[string]any, server string) map[string]any {
	t.Helper()
	for _, rec := range recs {
		if rec["msg"] != "mcp server close failed" {
			continue
		}
		if rec["server"] != server {
			t.Fatalf("server = %v, want %q", rec["server"], server)
		}
		if rec["err"] == nil || rec["err"] == "" {
			t.Fatalf("expected err key on close-failed record: %v", rec)
		}
		return rec
	}
	t.Fatalf("missing mcp server close failed for %q in %v", server, recs)
	return nil
}

func TestManager_Disconnect_LogsCloseError(t *testing.T) {
	buf := logtest.CaptureLevel(t, slog.LevelWarn)
	stub := &closeErrClient{closeErr: errors.New("disconnect close boom")}
	mgr := managerWithClient(t, "s", stub)
	t.Cleanup(func() { mgr.Close(t.Context()) })

	if err := mgr.Disconnect(t.Context(), "s"); err != nil {
		t.Fatalf("Disconnect: %v", err)
	}
	if stub.closes != 1 {
		t.Fatalf("Close calls = %d, want 1", stub.closes)
	}
	findCloseFailed(t, logtest.Records(t, buf), "s")
	st := mgr.State("s")
	if st == nil || st.Status != StatusDisconnected {
		t.Fatalf("status = %+v, want disconnected", st)
	}
}

func TestManager_Disable_LogsCloseError(t *testing.T) {
	buf := logtest.CaptureLevel(t, slog.LevelWarn)
	stub := &closeErrClient{closeErr: errors.New("disable close boom")}
	mgr := managerWithClient(t, "s", stub)
	t.Cleanup(func() { mgr.Close(t.Context()) })

	if err := mgr.Disable(t.Context(), "s"); err != nil {
		t.Fatalf("Disable: %v", err)
	}
	if stub.closes != 1 {
		t.Fatalf("Close calls = %d, want 1", stub.closes)
	}
	findCloseFailed(t, logtest.Records(t, buf), "s")
	st := mgr.State("s")
	if st == nil || st.Status != StatusDisabled {
		t.Fatalf("status = %+v, want disabled", st)
	}
}

func TestManager_Reconnect_CloseError_LogsWarnAndDials(t *testing.T) {
	buf := logtest.CaptureLevel(t, slog.LevelWarn)
	stub := &closeErrClient{closeErr: errors.New("reconnect close boom")}
	mgr := managerWithClient(t, "s", stub)
	t.Cleanup(func() { mgr.Close(t.Context()) })

	err := mgr.Reconnect(t.Context(), "s")
	if err == nil {
		t.Fatal("Reconnect: want dial error after Close")
	}
	if stub.closes != 1 {
		t.Fatalf("Close calls = %d, want 1", stub.closes)
	}
	recs := logtest.Records(t, buf)
	findCloseFailed(t, recs, "s")
	st := mgr.State("s")
	if st == nil || st.Status != StatusError {
		t.Fatalf("status after Reconnect = %+v, want error from dialAndInstall", st)
	}
	if st.Error == nil {
		t.Fatal("expected dialAndInstall error recorded in state")
	}
}

type listToolsErrClient struct {
	closeErrClient
	toolsErr error
}

func (c *listToolsErrClient) ListTools(context.Context) ([]ToolDef, error) {
	return nil, c.toolsErr
}

func TestManager_loadCapabilities_ListToolsError_LogsClose(t *testing.T) {
	buf := logtest.CaptureLevel(t, slog.LevelWarn)
	listErr := errors.New("tools unavailable")
	stub := &listToolsErrClient{
		closeErrClient: closeErrClient{closeErr: errors.New("close after list tools")},
		toolsErr:       listErr,
	}
	_, err := loadCapabilities(t.Context(), "s", stub)
	if !errors.Is(err, listErr) {
		t.Fatalf("err = %v, want wrapped list tools error", err)
	}
	if stub.closes != 1 {
		t.Fatalf("Close calls = %d, want 1", stub.closes)
	}
	findCloseFailed(t, logtest.Records(t, buf), "s")
}

func TestConnectOne_DialAndInstallDiscardHasComment(t *testing.T) {
	t.Parallel()
	data, err := os.ReadFile("manager_connect.go")
	if err != nil {
		t.Fatalf("read manager_connect.go: %v", err)
	}
	lines := strings.Split(string(data), "\n")
	found := false
	for i, line := range lines {
		if !strings.Contains(line, "_ = m.dialAndInstall") {
			continue
		}
		found = true
		if i == 0 || !strings.Contains(lines[i-1], "logged and recorded in state") {
			t.Fatalf("manager_connect.go:%d discarded dialAndInstall without justifying comment:\n\t%s", i+1, strings.TrimSpace(line))
		}
	}
	if !found {
		t.Fatal("expected _ = m.dialAndInstall in manager_connect.go")
	}
}

type optionalErrClient struct {
	closeErrClient
	resErr    error
	promptErr error
	resources []ResourceDef
	prompts   []PromptDef
}

func (c *optionalErrClient) ListResources(context.Context) ([]ResourceDef, error) {
	return c.resources, c.resErr
}
func (c *optionalErrClient) ListPrompts(context.Context) ([]PromptDef, error) {
	return c.prompts, c.promptErr
}

func TestLoadCapabilities_OptionalCapabilityError_WarnsAndConnects(t *testing.T) {
	cases := []struct {
		name      string
		resErr    error
		promptErr error
		wantMsg   string
	}{
		{name: "resources", resErr: errors.New("no resources"), wantMsg: "mcp list resources failed"},
		{name: "prompts", promptErr: errors.New("no prompts"), wantMsg: "mcp list prompts failed"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			buf := logtest.CaptureLevel(t, slog.LevelWarn)
			stub := &optionalErrClient{resErr: tc.resErr, promptErr: tc.promptErr}
			dr, err := loadCapabilities(t.Context(), "s", stub)
			if err != nil {
				t.Fatalf("loadCapabilities: %v", err)
			}
			if dr.client == nil {
				t.Fatal("connect must keep the client")
			}
			if dr.resources != nil && tc.resErr != nil {
				t.Fatalf("resources = %v, want nil", dr.resources)
			}
			if dr.prompts != nil && tc.promptErr != nil {
				t.Fatalf("prompts = %v, want nil", dr.prompts)
			}
			rec := logtest.Find(t, logtest.Records(t, buf), tc.wantMsg)
			if rec["server"] != "s" {
				t.Errorf("server = %v", rec["server"])
			}
			if rec["err"] == nil || rec["err"] == "" {
				t.Errorf("expected err key: %v", rec)
			}
		})
	}
}
