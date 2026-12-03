package overlay

import (
	"strings"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/skill"
)

func TestToggleSkill_NilCatalog(t *testing.T) {
	t.Parallel()
	notice, refresh, changed := ToggleSkill(nil, "x")
	if notice != "" || refresh || changed {
		t.Fatalf("notice=%q refresh=%v changed=%v", notice, refresh, changed)
	}
}

func TestMentionSkills_Unknown(t *testing.T) {
	t.Parallel()
	cat := skill.NewCatalog(nil, nil)
	notices, refresh := MentionSkills(cat, "use $no-such-skill")
	if refresh {
		t.Fatal("unknown skill must not refresh the system prompt")
	}
	if len(notices) != 1 || !strings.Contains(notices[0], "Unknown skill") {
		t.Fatalf("notices=%v", notices)
	}
}

func TestOpenHistory_NilSafe(t *testing.T) {
	t.Parallel()
	var o *State
	o.OpenHistory(nil, "", 80, 24)
}
