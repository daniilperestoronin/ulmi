package tui

import (
	"testing"
	"time"

	"github.com/daniilperestoronin/ulmi/internal/shellsessions"
	"github.com/daniilperestoronin/ulmi/internal/tui/proj"
	tuiops "github.com/daniilperestoronin/ulmi/internal/tui/ui/ops"
)

func TestShellItemFrom_CopiesDisplayFields(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 8, 1, 12, 0, 0, 0, time.UTC)
	done := at.Add(2 * time.Second)
	got := proj.ShellItemFrom(shellsessions.Session{
		ID:         "id-1",
		Command:    "sleep 1",
		Shell:      "zsh",
		PID:        42,
		Status:     shellsessions.StatusFailed,
		Source:     shellsessions.SourceUser,
		StartedAt:  at,
		FinishedAt: done,
		Output:     "hi",
		Error:      "exit 1",
		ExitCode:   1,
	})
	if got.ID != "id-1" || got.Command != "sleep 1" || got.Shell != "zsh" {
		t.Fatalf("identity = %+v", got)
	}
	if got.Status != tuiops.ShellFailed || got.Source != tuiops.ShellSourceUser {
		t.Fatalf("status/source = %+v", got)
	}
	if got.PID != 42 || !got.StartedAt.Equal(at) || !got.FinishedAt.Equal(done) {
		t.Fatalf("times = %+v", got)
	}
	if got.Output != "hi" || got.Error != "exit 1" || got.ExitCode != 1 {
		t.Fatalf("runtime = %+v", got)
	}
}

func TestShellItemFrom_StatusTable(t *testing.T) {
	t.Parallel()
	tests := []struct {
		in   shellsessions.Status
		want string
	}{
		{shellsessions.StatusRunning, tuiops.ShellRunning},
		{shellsessions.StatusDone, tuiops.ShellDone},
		{shellsessions.StatusFailed, tuiops.ShellFailed},
		{shellsessions.StatusCancelled, tuiops.ShellCancelled},
	}
	for _, tc := range tests {
		t.Run(string(tc.in), func(t *testing.T) {
			t.Parallel()
			got := proj.ShellItemFrom(shellsessions.Session{Status: tc.in})
			if got.Status != tc.want {
				t.Fatalf("got %q want %q", got.Status, tc.want)
			}
		})
	}
}

func TestShellItemsFrom_Empty(t *testing.T) {
	t.Parallel()
	if proj.ShellItemsFrom(nil) != nil {
		t.Fatal("nil must map to nil")
	}
}

func TestShellItemsFrom_MapsAll(t *testing.T) {
	t.Parallel()
	got := proj.ShellItemsFrom([]shellsessions.Session{
		{ID: "a", Status: shellsessions.StatusDone},
		{ID: "b", Status: shellsessions.StatusCancelled, Source: shellsessions.SourceAgent},
	})
	if len(got) != 2 {
		t.Fatalf("len = %d", len(got))
	}
	if got[0].ID != "a" || got[0].Status != tuiops.ShellDone {
		t.Fatalf("first = %+v", got[0])
	}
	if got[1].ID != "b" || got[1].Status != tuiops.ShellCancelled || got[1].Source != tuiops.ShellSourceAgent {
		t.Fatalf("second = %+v", got[1])
	}
}
