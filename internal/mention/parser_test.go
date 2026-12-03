package mention_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/mention"
)

// setupFiles creates temporary files/dirs and returns the temp dir plus a
// cleanup function. Paths are returned relative to tempDir.
func setupFiles(t *testing.T, names ...string) (dir string, cleanup func()) {
	t.Helper()
	dir = t.TempDir()
	for _, name := range names {
		full := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte("content"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir, func() { _ = os.RemoveAll(dir) }
}

func TestParse_NoMentions(t *testing.T) {
	t.Parallel()
	mentions := mention.Parse("hello world, no mentions here")
	if len(mentions) != 0 {
		t.Fatalf("expected 0 mentions, got %d", len(mentions))
	}
}

func TestParse_ValidFileMention(t *testing.T) {
	t.Parallel()
	dir, cleanup := setupFiles(t, "main.go")
	defer cleanup()

	path := filepath.Join(dir, "main.go")
	text := "@" + path + " tell me about this"
	mentions := mention.Parse(text)

	if len(mentions) != 1 {
		t.Fatalf("expected 1 mention, got %d", len(mentions))
	}
	if mentions[0].Path != path {
		t.Errorf("path = %q, want %q", mentions[0].Path, path)
	}
	if mentions[0].IsDir {
		t.Error("expected IsDir=false for file")
	}
	if mentions[0].Start != 0 {
		t.Errorf("Start = %d, want 0", mentions[0].Start)
	}
}

func TestParse_DirectoryMention(t *testing.T) {
	t.Parallel()
	dir, cleanup := setupFiles(t, "subdir/file.go")
	defer cleanup()

	subdir := filepath.Join(dir, "subdir")
	text := "@" + subdir
	mentions := mention.Parse(text)

	if len(mentions) != 1 {
		t.Fatalf("expected 1 mention, got %d", len(mentions))
	}
	if !mentions[0].IsDir {
		t.Error("expected IsDir=true for directory")
	}
}

func TestParse_NonExistentPathSkipped(t *testing.T) {
	t.Parallel()
	mentions := mention.Parse("@/nonexistent/path/foo.go")
	if len(mentions) != 0 {
		t.Fatalf("expected 0 mentions for nonexistent path, got %d", len(mentions))
	}
}

func TestParse_AtInsideWordNotTriggered(t *testing.T) {
	t.Parallel()
	// "@" must be preceded by whitespace (email-style should not trigger).
	mentions := mention.Parse("contact user@example.com please")
	if len(mentions) != 0 {
		t.Fatalf("expected 0 mentions, got %d (@ inside word should not trigger)", len(mentions))
	}
}

func TestParse_MultipleMentions(t *testing.T) {
	t.Parallel()
	dir, cleanup := setupFiles(t, "a.go", "b.go")
	defer cleanup()

	a := filepath.Join(dir, "a.go")
	b := filepath.Join(dir, "b.go")
	text := "@" + a + " and @" + b
	mentions := mention.Parse(text)

	if len(mentions) != 2 {
		t.Fatalf("expected 2 mentions, got %d", len(mentions))
	}
}

func TestParse_QuotedPathWithSpaces(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	// Create a file with a space in the name via a subdirectory.
	subDir := filepath.Join(dir, "my dir")
	if err := os.MkdirAll(subDir, 0o755); err != nil {
		t.Fatal(err)
	}
	filePath := filepath.Join(subDir, "file.go")
	if err := os.WriteFile(filePath, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	text := `@"` + filePath + `" explain`
	mentions := mention.Parse(text)

	if len(mentions) != 1 {
		t.Fatalf("expected 1 mention for quoted path, got %d", len(mentions))
	}
	if mentions[0].Path != filePath {
		t.Errorf("path = %q, want %q", mentions[0].Path, filePath)
	}
}

func TestStripMentions_Basic(t *testing.T) {
	t.Parallel()
	dir, cleanup := setupFiles(t, "main.go")
	defer cleanup()

	path := filepath.Join(dir, "main.go")
	text := "@" + path + " please review this"
	stripped := mention.StripMentions(text)

	if stripped != "please review this" {
		t.Errorf("StripMentions = %q, want %q", stripped, "please review this")
	}
}

func TestStripMentions_NoMentions(t *testing.T) {
	t.Parallel()
	text := "hello world"
	if got := mention.StripMentions(text); got != text {
		t.Errorf("StripMentions changed text without mentions: got %q, want %q", got, text)
	}
}

func TestParse_ByteOffsets(t *testing.T) {
	t.Parallel()
	dir, cleanup := setupFiles(t, "foo.go")
	defer cleanup()

	path := filepath.Join(dir, "foo.go")
	prefix := "hello "
	text := prefix + "@" + path
	mentions := mention.Parse(text)

	if len(mentions) != 1 {
		t.Fatalf("expected 1 mention, got %d", len(mentions))
	}
	if mentions[0].Start != len(prefix) {
		t.Errorf("Start = %d, want %d", mentions[0].Start, len(prefix))
	}
	expectedEnd := len(prefix) + 1 + len(path) // "@" + path
	if mentions[0].End != expectedEnd {
		t.Errorf("End = %d, want %d", mentions[0].End, expectedEnd)
	}
}
