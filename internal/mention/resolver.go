package mention

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

const defaultMaxFileSize = 100 * 1024 // 100 KB

// ResolvedContext holds the read content of a resolved @mention.
type ResolvedContext struct {
	// Path as it appeared after "@" in the user's message.
	Path string
	// Content is the file text or directory listing.
	Content string
	// IsDir indicates whether this is a directory listing.
	IsDir bool
	// Size is the original file size in bytes (0 for directories).
	Size int64
}

// Resolver reads file and directory contents for @mention paths.
type Resolver struct {
	root        string
	maxFileSize int64
}

// ResolverOption configures a Resolver.
type ResolverOption func(*Resolver)

// WithMaxFileSize sets the maximum file size (bytes) to read in full.
// Files larger than this limit are read up to the limit and marked truncated.
func WithMaxFileSize(n int64) ResolverOption {
	return func(r *Resolver) { r.maxFileSize = n }
}

// NewResolver creates a Resolver rooted at root.
func NewResolver(root string, opts ...ResolverOption) *Resolver {
	r := &Resolver{root: root, maxFileSize: defaultMaxFileSize}
	for _, opt := range opts {
		opt(r)
	}
	return r
}

// Resolve reads the content for each mention. Duplicate paths and paths
// that cannot be accessed are silently skipped.
func (r *Resolver) Resolve(ctx context.Context, mentions []Mention) ([]ResolvedContext, error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("resolve mentions: %w", err)
	}
	seen := make(map[string]bool, len(mentions))
	var results []ResolvedContext
	for _, m := range mentions {
		if err := ctx.Err(); err != nil {
			return results, fmt.Errorf("resolve mentions: %w", err)
		}
		if seen[m.Path] {
			continue
		}
		seen[m.Path] = true

		rc, err := r.resolveOne(m)
		if err != nil {
			continue // skip unresolvable paths silently
		}
		results = append(results, rc)
	}
	return results, nil
}

func (r *Resolver) resolveOne(m Mention) (ResolvedContext, error) {
	// Resolve path: use absolute paths as-is; treat relative paths as
	// relative to the workspace root.
	path := m.Path
	if !filepath.IsAbs(path) {
		path = filepath.Join(r.root, path)
	}

	info, err := os.Stat(path)
	if err != nil {
		return ResolvedContext{}, err
	}

	if info.IsDir() {
		content, err := r.listDir(path)
		if err != nil {
			return ResolvedContext{}, err
		}
		return ResolvedContext{
			Path:    m.Path,
			Content: content,
			IsDir:   true,
		}, nil
	}

	content, err := r.readFile(path, info.Size())
	if err != nil {
		return ResolvedContext{}, err
	}
	return ResolvedContext{
		Path:    m.Path,
		Content: content,
		IsDir:   false,
		Size:    info.Size(),
	}, nil
}

// readFile reads a file, detects binary content, and truncates if over limit.
func (r *Resolver) readFile(path string, size int64) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }() // read-only file; close error is not actionable

	// Read the first 512 bytes to detect content type.
	headerSize := int64(512)
	if size < headerSize {
		headerSize = size
	}
	header := make([]byte, headerSize)
	n, err := io.ReadFull(f, header)
	if err != nil && n == 0 {
		return "", err
	}
	ct := http.DetectContentType(header[:n])
	if !strings.HasPrefix(ct, "text/") {
		return fmt.Sprintf("[binary file, %d bytes]", size), nil
	}

	// Seek back to the beginning to read the full content.
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return "", err
	}

	truncated := size > r.maxFileSize
	var buf []byte
	if truncated {
		buf = make([]byte, r.maxFileSize)
		if _, err = io.ReadFull(f, buf); err != nil {
			return "", err
		}
	} else {
		buf, err = io.ReadAll(f)
		if err != nil {
			return "", err
		}
	}

	content := string(buf)
	if truncated {
		content += fmt.Sprintf(
			"\n\n[... file truncated — %d bytes total, showing first %d bytes ...]",
			size, r.maxFileSize,
		)
	}
	return content, nil
}

// listDir returns a one-level directory listing.
func (r *Resolver) listDir(path string) (string, error) {
	entries, err := os.ReadDir(path)
	if err != nil {
		return "", err
	}

	var sb strings.Builder
	for _, e := range entries {
		info, err := e.Info()
		if err != nil {
			continue
		}
		if e.IsDir() {
			fmt.Fprintf(&sb, "  %s/\n", e.Name())
		} else {
			fmt.Fprintf(&sb, "  %-40s  %d bytes\n", e.Name(), info.Size())
		}
	}
	return sb.String(), nil
}
