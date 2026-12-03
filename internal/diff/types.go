// Package diff provides git working-tree and per-turn diff data for the TUI
// diff viewer.
package diff

// SourceKind identifies the active diff source in the viewer.
type SourceKind int

const (
	// SourceGit shows uncommitted changes in the git working tree.
	SourceGit SourceKind = iota
	// SourceTurn shows aggregated file changes for a single user turn.
	SourceTurn
)

// Source describes one selectable diff source (git or a conversation turn).
type Source struct {
	Kind  SourceKind
	Turn  int    // 1-based; set when Kind == SourceTurn
	Label string // human-readable tab label
}

// FileStatus describes how a file changed.
type FileStatus string

// File change statuses reported on FileChange.
const (
	StatusModified FileStatus = "modified"
	StatusAdded    FileStatus = "added"
	StatusDeleted  FileStatus = "deleted"
)

// FileChange is a single file's unified diff and summary stats.
type FileChange struct {
	Path        string // relative to workspace root when possible
	AbsPath     string
	Diff        string
	Additions   int
	Deletions   int
	Status      FileStatus
	IsBinary    bool
	Truncated   bool
	HiddenLines int // lines omitted when truncated
}

// ViewerData is the complete state needed to render the diff overlay.
type ViewerData struct {
	Sources     []Source
	SourceIndex int
	Files       []FileChange
	FileIndex   int
	HasGitRepo  bool
}

// TurnInfo groups snapshot entries under a single user turn.
type TurnInfo struct {
	Index       int
	UserPrompt  string
	ToolCallIDs []string
	EntryIDs    []string
}
