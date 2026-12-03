package mcp_test

import (
	"reflect"
	"slices"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/mcp"
)

func TestClient_KeepsCombinedSurface(t *testing.T) {
	t.Parallel()
	// ISP split (Caller + optional Resources/Prompts) is deferred until a
	// tools-only transport exists. All four transports implement this set.
	want := []string{
		"Call",
		"Close",
		"GetPrompt",
		"ListPrompts",
		"ListResources",
		"ListTools",
		"ReadResource",
	}
	var c mcp.Client
	typ := reflect.TypeOf(&c).Elem()
	got := make([]string, 0, typ.NumMethod())
	for i := range typ.NumMethod() {
		got = append(got, typ.Method(i).Name)
	}
	if !slices.Equal(got, want) {
		t.Fatalf("Client methods = %v, want %v", got, want)
	}
}
