package proj

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/daniilperestoronin/ulmi/internal/diff"
	"github.com/daniilperestoronin/ulmi/internal/llm"
	"github.com/daniilperestoronin/ulmi/internal/snapshot"
)

// BuildDiffViewerData assembles git and snapshot sources for the diff overlay.
func BuildDiffViewerData(ctx context.Context, workspace string, history []llm.Message, mgr *snapshot.Manager) diff.ViewerData {
	var data diff.ViewerData
	var sources []diff.Source

	if gitRoot, err := diff.DiscoverGitRoot(workspace); err == nil {
		data.HasGitRepo = true
		gp := &diff.GitProvider{Root: gitRoot}
		if changes, err := gp.WorkingTreeChanges(ctx); err == nil && len(changes) > 0 {
			for i := range changes {
				changes[i].Path = diff.RelPath(changes[i].AbsPath, workspace)
			}
			sources = append(sources, diff.Source{Kind: diff.SourceGit, Label: "Git (uncommitted)"})
			data.Files = changes
		}
	}

	if mgr != nil {
		entries, err := ChronologicalSnapshotEntries(mgr)
		if err == nil {
			turns := BuildTurns(history, entries)
			for _, t := range turns {
				sources = append(sources, diff.Source{
					Kind:  diff.SourceTurn,
					Turn:  t.Index,
					Label: fmt.Sprintf("Turn %d: %s", t.Index, t.UserPrompt),
				})
			}
		}
	}

	data.Sources = sources
	if len(sources) > 0 {
		idx := data.SourceIndex
		if idx < 0 || idx >= len(sources) {
			idx = 0
		}
		data.Files = FilesForDiffSource(ctx, sources[idx], history, mgr, workspace)
	}
	return data
}

// FilesForDiffSource returns file changes for one picker source.
func FilesForDiffSource(ctx context.Context, src diff.Source, history []llm.Message, mgr *snapshot.Manager, workspace string) []diff.FileChange {
	switch src.Kind {
	case diff.SourceGit:
		if gitRoot, err := diff.DiscoverGitRoot(workspace); err == nil {
			gp := &diff.GitProvider{Root: gitRoot}
			changes, err := gp.WorkingTreeChanges(ctx)
			if err != nil {
				return nil
			}
			for i := range changes {
				changes[i].Path = diff.RelPath(changes[i].AbsPath, workspace)
			}
			return changes
		}
	case diff.SourceTurn:
		if mgr == nil {
			return nil
		}
		entries, err := ChronologicalSnapshotEntries(mgr)
		if err != nil {
			return nil
		}
		turns := BuildTurns(history, entries)
		for _, t := range turns {
			if t.Index == src.Turn {
				changes, err := TurnChanges(t, mgr, workspace)
				if err != nil {
					return nil
				}
				return changes
			}
		}
	}
	return nil
}

// BuildTurns groups snapshot entries by user/assistant turns.
func BuildTurns(history []llm.Message, entries []snapshot.Entry) []diff.TurnInfo {
	callToTurn := map[string]int{}
	var turns []diff.TurnInfo
	turnIndex := 0

	for _, msg := range history {
		switch msg.Role {
		case llm.RoleUser:
			turnIndex++
			turns = append(turns, diff.TurnInfo{
				Index:      turnIndex,
				UserPrompt: TruncateTurnPrompt(msg.Content, 40),
			})
		case llm.RoleAssistant:
			if turnIndex == 0 {
				continue
			}
			for _, tc := range msg.ToolCalls {
				turns[turnIndex-1].ToolCallIDs = append(turns[turnIndex-1].ToolCallIDs, tc.ID)
				callToTurn[tc.ID] = turnIndex
			}
		}
	}

	if len(turns) == 0 {
		return nil
	}

	for _, e := range entries {
		if e.ToolMessageID == "" {
			continue
		}
		idx, ok := callToTurn[e.ToolMessageID]
		if !ok || idx < 1 || idx > len(turns) {
			continue
		}
		turns[idx-1].EntryIDs = append(turns[idx-1].EntryIDs, string(e.ID))
	}

	var out []diff.TurnInfo
	for _, t := range turns {
		if len(t.EntryIDs) > 0 {
			out = append(out, t)
		}
	}
	return out
}

// TurnChanges builds unified diffs for one conversation turn.
func TurnChanges(turn diff.TurnInfo, mgr *snapshot.Manager, workspace string) ([]diff.FileChange, error) {
	if mgr == nil || len(turn.EntryIDs) == 0 {
		return nil, nil
	}

	entryByID := map[string]snapshot.Entry{}
	all, err := ChronologicalSnapshotEntries(mgr)
	if err != nil {
		return nil, err
	}
	for _, e := range all {
		entryByID[string(e.ID)] = e
	}

	pathEntries := map[string][]snapshot.Entry{}
	for _, id := range turn.EntryIDs {
		e, ok := entryByID[id]
		if !ok {
			continue
		}
		pathEntries[e.Path] = append(pathEntries[e.Path], e)
	}

	var paths []string
	for p := range pathEntries {
		paths = append(paths, p)
	}
	sort.Strings(paths)

	backend := mgr.Backend()
	var changes []diff.FileChange
	for _, path := range paths {
		entries := pathEntries[path]
		sort.Slice(entries, func(i, j int) bool { return entries[i].Seq < entries[j].Seq })

		before, _ := ReadSnapshotBlob(backend, entries[0].BeforeBlob)
		after, _ := ReadSnapshotBlob(backend, entries[len(entries)-1].AfterBlob)

		rel := diff.RelPath(path, workspace)
		fc := FileChangeFromSnapshot(rel, path, string(before), string(after))
		if fc.Diff == "" && !fc.IsBinary {
			continue
		}
		changes = append(changes, fc)
	}
	return changes, nil
}

// ChronologicalSnapshotEntries returns history oldest-first.
func ChronologicalSnapshotEntries(mgr *snapshot.Manager) ([]snapshot.Entry, error) {
	entries, err := mgr.History(snapshot.ListOptions{})
	if err != nil {
		return nil, err
	}
	rev := make([]snapshot.Entry, len(entries))
	for i, e := range entries {
		rev[len(entries)-1-i] = e
	}
	return rev, nil
}

// ReadSnapshotBlob loads a snapshot blob; empty id is a no-op.
func ReadSnapshotBlob(backend snapshot.Backend, id snapshot.BlobID) ([]byte, error) {
	if id == "" {
		return nil, nil
	}
	return backend.ReadBlob(id)
}

// FileChangeFromSnapshot builds a viewer row from before/after blobs.
func FileChangeFromSnapshot(rel, abs, before, after string) diff.FileChange {
	diffText, adds, dels := diff.BuildUnified(rel, before, after)
	fc := diff.FileChange{
		Path:      rel,
		AbsPath:   abs,
		Diff:      diffText,
		Additions: adds,
		Deletions: dels,
		Status:    diff.StatusModified,
	}
	if before == "" {
		fc.Status = diff.StatusAdded
	}
	if after == "" {
		fc.Status = diff.StatusDeleted
	}
	if strings.IndexByte(before, 0) >= 0 || strings.IndexByte(after, 0) >= 0 {
		fc.IsBinary = true
		fc.Diff = fmt.Sprintf("Binary file changed (%d → %d bytes)", len(before), len(after))
	}
	return fc
}

// TruncateTurnPrompt shortens a user prompt for the source picker label.
func TruncateTurnPrompt(s string, limit int) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return "(empty)"
	}
	if idx := strings.IndexByte(s, '\n'); idx >= 0 {
		s = s[:idx]
	}
	if len(s) <= limit {
		return s
	}
	return s[:limit-1] + "…"
}

// PreserveDiffSelection keeps the user's source/file cursor across a refresh.
func PreserveDiffSelection(cur, fresh diff.ViewerData, load func(sourceIndex int) []diff.FileChange) diff.ViewerData {
	if len(fresh.Sources) == 0 {
		fresh.SourceIndex = 0
		fresh.FileIndex = 0
		fresh.Files = nil
		return fresh
	}
	if cur.SourceIndex < len(fresh.Sources) {
		fresh.SourceIndex = cur.SourceIndex
	} else {
		fresh.SourceIndex = 0
	}
	fresh.Files = load(fresh.SourceIndex)
	if cur.FileIndex < len(fresh.Files) {
		fresh.FileIndex = cur.FileIndex
	} else {
		fresh.FileIndex = 0
	}
	return fresh
}
