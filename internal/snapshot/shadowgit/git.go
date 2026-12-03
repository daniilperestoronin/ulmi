package shadowgit

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	git "github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/object"

	"github.com/daniilperestoronin/ulmi/internal/snapshot"
)

// captureBlob copies path into the shadow repo, stages it, commits it, and
// returns the git blob SHA1.  step is a label for the commit message.
func (s *Store) captureBlob(path, step string) (snapshot.BlobID, error) {
	// Attempt to read the file.
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return "", nil // file doesn't exist → empty BlobID
	}
	if err != nil {
		return "", fmt.Errorf("shadowgit: read %s: %w", path, err)
	}

	relPath, err := s.relPath(path)
	if err != nil {
		return "", err
	}

	// Write into shadow work-tree.
	dest := filepath.Join(s.repoPath, relPath)
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return "", fmt.Errorf("shadowgit: mkdir in repo: %w", err)
	}
	if err := os.WriteFile(dest, data, 0o644); err != nil {
		return "", fmt.Errorf("shadowgit: write to repo: %w", err)
	}

	// Stage using forward-slash path (required by go-git on all platforms).
	gitRelPath := toGitPath(relPath)
	if _, err := s.wt.Add(gitRelPath); err != nil {
		return "", fmt.Errorf("shadowgit: git add %s: %w", gitRelPath, err)
	}

	msg := fmt.Sprintf("ulmi: %s path=%s seq=%d", step, gitRelPath, s.seq)
	hash, err := s.wt.Commit(msg, &git.CommitOptions{
		Author: &object.Signature{
			Name:  gitAuthorName,
			Email: gitAuthorEmail,
			When:  time.Now(),
		},
		AllowEmptyCommits: true,
	})
	if err != nil {
		return "", fmt.Errorf("shadowgit: commit: %w", err)
	}

	// Extract the blob SHA1 for the specific file from the commit tree.
	blobHash, err := s.blobHashFromCommit(hash, gitRelPath)
	if err != nil {
		return "", err
	}
	return snapshot.BlobID(blobHash), nil
}

// deleteFromRepo removes a file from the shadow work-tree and commits the deletion.
func (s *Store) deleteFromRepo(path string) error {
	relPath, err := s.relPath(path)
	if err != nil {
		return err
	}
	gitRelPath := toGitPath(relPath)
	dest := filepath.Join(s.repoPath, relPath)

	// Only attempt to remove if the shadow copy exists.
	if _, err := os.Stat(dest); err == nil {
		if _, err := s.wt.Remove(gitRelPath); err != nil {
			return fmt.Errorf("shadowgit: git rm %s: %w", gitRelPath, err)
		}
	}

	msg := fmt.Sprintf("ulmi: delete path=%s seq=%d", gitRelPath, s.seq)
	_, err = s.wt.Commit(msg, &git.CommitOptions{
		Author: &object.Signature{
			Name:  gitAuthorName,
			Email: gitAuthorEmail,
			When:  time.Now(),
		},
		AllowEmptyCommits: true,
	})
	if err != nil {
		return fmt.Errorf("shadowgit: commit delete: %w", err)
	}
	return nil
}

// readBlob reads a git blob object by its SHA1 hex string.
func (s *Store) readBlob(hexID string) ([]byte, error) {
	hash := plumbing.NewHash(hexID)
	blob, err := s.repo.BlobObject(hash)
	if err != nil {
		return nil, fmt.Errorf("%w: %s", snapshot.ErrBlobNotFound, hexID)
	}
	r, err := blob.Reader()
	if err != nil {
		return nil, fmt.Errorf("shadowgit: blob reader: %w", err)
	}
	defer func() { _ = r.Close() }() // blob reader; close error is not actionable
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, fmt.Errorf("shadowgit: read blob: %w", err)
	}
	return data, nil
}

// blobHashFromCommit returns the git blob SHA1 for relPath in a commit's tree.
func (s *Store) blobHashFromCommit(commitHash plumbing.Hash, relPath string) (string, error) {
	commit, err := s.repo.CommitObject(commitHash)
	if err != nil {
		return "", fmt.Errorf("shadowgit: get commit: %w", err)
	}
	tree, err := commit.Tree()
	if err != nil {
		return "", fmt.Errorf("shadowgit: get tree: %w", err)
	}
	f, err := tree.File(relPath)
	if err != nil {
		return "", fmt.Errorf("shadowgit: get tree file %s: %w", relPath, err)
	}
	return f.Hash.String(), nil
}

// relPath returns the path relative to workspaceRoot, using the OS separator.
func (s *Store) relPath(absPath string) (string, error) {
	rel, err := filepath.Rel(s.workspaceRoot, absPath)
	if err != nil {
		return "", fmt.Errorf("shadowgit: rel path: %w", err)
	}
	return rel, nil
}

// toGitPath converts an OS-specific relative path to a forward-slash path
// for go-git, which always uses "/" as the path separator.
func toGitPath(p string) string {
	return filepath.ToSlash(p)
}

// openOrInitRepo opens an existing git repo at path, or initialises a new one.
func openOrInitRepo(path string) (*git.Repository, *git.Worktree, error) {
	repo, err := git.PlainOpen(path)
	if errors.Is(err, git.ErrRepositoryNotExists) {
		repo, err = git.PlainInit(path, false)
	}
	if err != nil {
		return nil, nil, fmt.Errorf("shadowgit: open or init repo: %w", err)
	}
	wt, err := repo.Worktree()
	if err != nil {
		return nil, nil, fmt.Errorf("shadowgit: worktree: %w", err)
	}
	return repo, wt, nil
}

// ── journal helpers (shared logic with cas backend) ───────────────────────────
