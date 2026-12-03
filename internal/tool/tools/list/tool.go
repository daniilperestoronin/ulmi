// Package list implements the "list" tool that recursively lists directory contents.
package list

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/daniilperestoronin/ulmi/internal/tool"
)

//go:embed description.md
var description string

const (
	toolName      = "list"
	defaultDepth  = 5
	maxDepthLimit = 20
	maxEntries    = 2000
	schema        = `{
		"type": "object",
		"additionalProperties": false,
		"properties": {
			"path": {
				"type": "string",
				"minLength": 1,
				"description": "Directory to list. Defaults to the workspace root."
			},
			"recursive": {
				"type": "boolean",
				"default": true,
				"description": "Recursively list subdirectories. Defaults to true."
			},
			"show_hidden": {
				"type": "boolean",
				"default": false,
				"description": "Include hidden files and directories (names starting with '.'). Defaults to false."
			},
			"max_depth": {
				"type": "integer",
				"minimum": 0,
				"maximum": 20,
				"default": 5,
				"description": "Maximum depth to recurse. 0 means only the top-level directory. Defaults to 5."
			}
		},
		"required": []
	}`
)

var errEntryLimit = errors.New("list entry limit reached")

// Tool implements the "list" recursive directory listing capability.
type Tool struct {
	description string
}

// New creates a list Tool.
func New() *Tool {
	return &Tool{description: tool.MustRenderDescription(description, map[string]string{
		"max_depth":       strconv.Itoa(defaultDepth),
		"max_depth_limit": strconv.Itoa(maxDepthLimit),
		"max_entries":     strconv.Itoa(maxEntries),
	})}
}

// Name returns the tool identifier.
func (Tool) Name() string { return toolName }

// Schema returns the JSON schema for the tool arguments.
func (Tool) Schema() json.RawMessage { return json.RawMessage(schema) }

// Description returns the tool description shown to the model.
func (t Tool) Description() string { return t.description }

type params struct {
	Path       string `json:"path"`
	Recursive  *bool  `json:"recursive"`
	ShowHidden bool   `json:"show_hidden"`
	MaxDepth   *int   `json:"max_depth"`
}

// Run lists the directory tree rooted at p.Path.
func (Tool) Run(ctx context.Context, raw json.RawMessage) (string, error) {
	var p params
	if err := json.Unmarshal(raw, &p); err != nil {
		return "", fmt.Errorf("invalid params: %w", err)
	}

	root := p.Path
	if root == "" {
		root = tool.WorkspaceFromContext(ctx)
		if root == "" {
			return "", fmt.Errorf("resolve workspace: empty")
		}
	} else {
		root = tool.ResolvePath(ctx, root)
	}

	recursive := true
	if p.Recursive != nil {
		recursive = *p.Recursive
	}

	maxDepth := defaultDepth
	if p.MaxDepth != nil {
		maxDepth = *p.MaxDepth
	}
	if maxDepth < 0 || maxDepth > maxDepthLimit {
		return "", fmt.Errorf("max_depth must be between 0 and %d", maxDepthLimit)
	}
	if !recursive {
		maxDepth = 0
	}

	var sb strings.Builder
	sb.WriteString(filepath.Clean(root))
	sb.WriteByte('\n')

	state := listState{}
	if err := listDir(&sb, listWalk{Dir: root}, listOpts{MaxDepth: maxDepth, ShowHidden: p.ShowHidden}, &state); err != nil {
		if errors.Is(err, errEntryLimit) {
			fmt.Fprintf(
				&sb,
				"... (tree capped at %d entries; lower max_depth or narrow path)\n",
				maxEntries,
			)
			return sb.String(), nil
		}
		return "", fmt.Errorf("list %q: %w", root, err)
	}

	return sb.String(), nil
}

// listDir writes a tree representation of dir into sb.
type listState struct {
	entries int
}

type listOpts struct {
	MaxDepth   int
	ShowHidden bool
}

type listWalk struct {
	Dir    string
	Prefix string
	Depth  int
}

func listDir(sb *strings.Builder, walk listWalk, opts listOpts, state *listState) error {
	entries, err := os.ReadDir(walk.Dir)
	if err != nil {
		return fmt.Errorf("readdir %q: %w", walk.Dir, err)
	}

	// Filter and separate dirs / files.
	var dirs, files []os.DirEntry
	for _, e := range entries {
		if !opts.ShowHidden && strings.HasPrefix(e.Name(), ".") {
			continue
		}
		if e.IsDir() {
			dirs = append(dirs, e)
		} else {
			files = append(files, e)
		}
	}

	// Sort each group alphabetically.
	sort.Slice(dirs, func(i, j int) bool { return dirs[i].Name() < dirs[j].Name() })
	sort.Slice(files, func(i, j int) bool { return files[i].Name() < files[j].Name() })

	all := make([]os.DirEntry, 0, len(dirs)+len(files))
	all = append(all, dirs...)
	all = append(all, files...)

	for i, e := range all {
		if state.entries >= maxEntries {
			return errEntryLimit
		}
		state.entries++
		isLast := i == len(all)-1
		connector := "├── "
		childPrefix := walk.Prefix + "│   "
		if isLast {
			connector = "└── "
			childPrefix = walk.Prefix + "    "
		}

		if e.IsDir() {
			fmt.Fprintf(sb, "%s%s%s/\n", walk.Prefix, connector, e.Name())
			if walk.Depth < opts.MaxDepth {
				subDir := filepath.Join(walk.Dir, e.Name())
				if recErr := listDir(sb, listWalk{
					Dir:    subDir,
					Prefix: childPrefix,
					Depth:  walk.Depth + 1,
				}, opts, state); recErr != nil {
					if errors.Is(recErr, errEntryLimit) {
						return recErr
					}
					// Don't abort the whole listing for a single unreadable subdirectory.
					fmt.Fprintf(sb, "%s[error: %v]\n", childPrefix, recErr)
				}
			}
		} else {
			fmt.Fprintf(sb, "%s%s%s\n", walk.Prefix, connector, formatFileEntry(e))
		}
	}

	return nil
}

// formatFileEntry returns "name  (N bytes, YYYY-MM-DD HH:MM)" when metadata is
// available, otherwise just the file name.
func formatFileEntry(e os.DirEntry) string {
	info, err := e.Info()
	if err != nil {
		return e.Name()
	}
	return fmt.Sprintf(
		"%s  (%s, %s)",
		e.Name(),
		formatByteSize(info.Size()),
		info.ModTime().Local().Format("2006-01-02 15:04"),
	)
}

func formatByteSize(n int64) string {
	if n == 1 {
		return "1 byte"
	}
	return fmt.Sprintf("%d bytes", n)
}
