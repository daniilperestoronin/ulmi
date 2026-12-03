package diff

import (
	"strings"
	"testing"
)

func TestParseUnifiedDiff_Empty(t *testing.T) {
	t.Parallel()
	if got := parseUnifiedDiff("", "/repo"); got != nil {
		t.Fatalf("got %+v, want nil", got)
	}
	if got := parseUnifiedDiff("   \n", "/repo"); got != nil {
		t.Fatalf("whitespace: got %+v, want nil", got)
	}
}

func TestParseUnifiedDiff_ModifiedAndAdded(t *testing.T) {
	t.Parallel()
	raw := strings.Join([]string{
		"diff --git a/foo.go b/foo.go",
		"index 111..222 100644",
		"--- a/foo.go",
		"+++ b/foo.go",
		"@@ -1,2 +1,3 @@",
		" line1",
		"-old",
		"+new",
		"+added",
		"diff --git a/new.go b/new.go",
		"new file mode 100644",
		"index 000..111",
		"--- /dev/null",
		"+++ b/new.go",
		"@@ -0,0 +1 @@",
		"+hello",
	}, "\n")
	got := parseUnifiedDiff(raw, "/repo")
	if len(got) != 2 {
		t.Fatalf("files = %d, want 2: %+v", len(got), got)
	}
	if got[0].Path != "foo.go" || got[0].Status != StatusModified {
		t.Errorf("first = path %q status %q", got[0].Path, got[0].Status)
	}
	if got[0].Additions < 1 || got[0].Deletions < 1 {
		t.Errorf("foo.go stats +%d -%d", got[0].Additions, got[0].Deletions)
	}
	if got[1].Path != "new.go" || got[1].Status != StatusAdded {
		t.Errorf("second = path %q status %q", got[1].Path, got[1].Status)
	}
}
