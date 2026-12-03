package tui

import (
	"errors"
	"testing"
	"time"

	"github.com/daniilperestoronin/ulmi/internal/mcp"
	"github.com/daniilperestoronin/ulmi/internal/tui/proj"
	tuiops "github.com/daniilperestoronin/ulmi/internal/tui/ui/ops"
)

func TestMCPServerItemFrom_CopiesDisplayFields(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 8, 1, 12, 0, 0, 0, time.UTC)
	got := proj.MCPServerItemFrom(mcp.ServerState{
		Name:        "srv",
		Status:      mcp.StatusError,
		Error:       errors.New("dial refused"),
		ConnectedAt: at,
		Tools:       []mcp.ToolDef{{Name: "read", Description: "Read a file"}},
		Resources:   []mcp.ResourceDef{{Name: "r"}},
		Prompts:     []mcp.PromptDef{{Name: "p"}},
	})
	if got.Name != "srv" || got.Status != tuiops.MCPError {
		t.Fatalf("identity = %+v", got)
	}
	if got.Error != "dial refused" {
		t.Fatalf("error = %q", got.Error)
	}
	if !got.ConnectedAt.Equal(at) {
		t.Fatalf("connectedAt = %v", got.ConnectedAt)
	}
	if got.ResourceCount != 1 || got.PromptCount != 1 {
		t.Fatalf("counts = %+v", got)
	}
	if len(got.Tools) != 1 || got.Tools[0].Name != "read" || got.Tools[0].Description != "Read a file" {
		t.Fatalf("tools = %+v", got.Tools)
	}
}

func TestMCPServerItemFrom_StatusTable(t *testing.T) {
	t.Parallel()
	tests := []struct {
		in   mcp.ServerStatus
		want string
	}{
		{mcp.StatusConnected, tuiops.MCPConnected},
		{mcp.StatusDisconnected, tuiops.MCPDisconnected},
		{mcp.StatusError, tuiops.MCPError},
		{mcp.StatusDisabled, tuiops.MCPDisabled},
		{mcp.StatusConnecting, tuiops.MCPConnecting},
	}
	for _, tc := range tests {
		t.Run(string(tc.in), func(t *testing.T) {
			t.Parallel()
			got := proj.MCPServerItemFrom(mcp.ServerState{Status: tc.in})
			if got.Status != tc.want {
				t.Fatalf("got %q want %q", got.Status, tc.want)
			}
		})
	}
}

func TestMCPServerItemsFrom_Empty(t *testing.T) {
	t.Parallel()
	if proj.MCPServerItemsFrom(nil) != nil {
		t.Fatal("nil states must map to nil")
	}
	if proj.MCPServerItemsFrom([]mcp.ServerState{}) != nil {
		t.Fatal("empty states must map to nil")
	}
}
