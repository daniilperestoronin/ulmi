package perm_test

import (
	"encoding/json"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/tui/perm"
)

func TestParseReadPaths_PathAndPaths(t *testing.T) {
	t.Parallel()
	got := perm.ParseReadPaths(json.RawMessage(`{"path":"a.go"}`))
	if len(got) != 1 || got[0] != "a.go" {
		t.Fatalf("path = %v", got)
	}
	got = perm.ParseReadPaths(json.RawMessage(`{"paths":[{"path":"a.go"},{"path":"b.go"}]}`))
	if len(got) != 2 || got[0] != "a.go" || got[1] != "b.go" {
		t.Fatalf("paths = %v", got)
	}
	if perm.FormatPathsSubject([]string{"a.go"}) != "a.go" {
		t.Fatal("single path subject")
	}
}
