package sess

import (
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/llm"
)

func TestHasForkableHistory(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		history []llm.Message
		want    bool
	}{
		{name: "empty", history: nil, want: false},
		{name: "system only", history: []llm.Message{{Role: llm.RoleSystem, Content: "you are helpful"}}, want: false},
		{
			name: "user message",
			history: []llm.Message{
				{Role: llm.RoleSystem, Content: "sys"},
				{Role: llm.RoleUser, Content: "hello"},
			},
			want: true,
		},
		{name: "blank user", history: []llm.Message{{Role: llm.RoleUser, Content: "   "}}, want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := HasForkableHistory(tt.history); got != tt.want {
				t.Errorf("HasForkableHistory = %v; want %v", got, tt.want)
			}
		})
	}
}

func TestReplaceLeadingSystem(t *testing.T) {
	t.Parallel()
	got := ReplaceLeadingSystem([]llm.Message{
		{Role: llm.RoleSystem, Content: "old"},
		{Role: llm.RoleUser, Content: "hi"},
	}, "base", "dyn")
	if len(got) != 3 {
		t.Fatalf("len = %d, want 3", len(got))
	}
	if got[0].Content != "base" || got[1].Content != "dyn" || got[2].Content != "hi" {
		t.Fatalf("history = %#v", got)
	}
}
