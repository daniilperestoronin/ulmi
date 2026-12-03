package lsp

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// LanguageServer describes how to launch an LSP server for a language.
type LanguageServer struct {
	// Language is a human-readable label (e.g. "Go", "TypeScript").
	Language string
	// Command is the server binary and its arguments.
	Command []string
	// Extensions is the list of file extensions handled by this server.
	Extensions []string
}

// knownServers lists well-known LSP servers in priority order.
// The first server whose binary is found on PATH and whose extensions match
// the workspace is selected.
var knownServers = []LanguageServer{
	{
		Language:   "Go",
		Command:    []string{"gopls"},
		Extensions: []string{".go"},
	},
	{
		Language:   "TypeScript / JavaScript",
		Command:    []string{"typescript-language-server", "--stdio"},
		Extensions: []string{".ts", ".tsx", ".js", ".jsx", ".mjs", ".cjs"},
	},
	{
		Language:   "Rust",
		Command:    []string{"rust-analyzer"},
		Extensions: []string{".rs"},
	},
	{
		Language:   "Python (pyright)",
		Command:    []string{"pyright-langserver", "--stdio"},
		Extensions: []string{".py"},
	},
	{
		Language:   "Python (pylsp)",
		Command:    []string{"pylsp"},
		Extensions: []string{".py"},
	},
	{
		Language:   "C / C++ (clangd)",
		Command:    []string{"clangd"},
		Extensions: []string{".c", ".cpp", ".h", ".hpp", ".cc", ".cxx"},
	},
	{
		Language:   "Java (jdtls)",
		Command:    []string{"jdtls"},
		Extensions: []string{".java"},
	},
	{
		Language:   "Ruby (solargraph)",
		Command:    []string{"solargraph", "stdio"},
		Extensions: []string{".rb"},
	},
	{
		Language:   "Lua (lua-language-server)",
		Command:    []string{"lua-language-server"},
		Extensions: []string{".lua"},
	},
}

// Detect returns the best LanguageServer for the given set of workspace files.
//
// It scans files for known file extensions, tallies extension frequency, and
// selects the first server (in knownServers priority order) whose:
//   - binary exists on PATH, and
//   - extension appears in files.
//
// Returns (server, true) on success, or a zero-value and false when no server
// is found.
func Detect(files []string) (LanguageServer, bool) {
	// Count extension occurrences.
	extCount := make(map[string]int)
	for _, f := range files {
		ext := strings.ToLower(filepath.Ext(f))
		if ext != "" {
			extCount[ext]++
		}
	}

	for _, srv := range knownServers {
		if !extensionsPresent(srv.Extensions, extCount) {
			continue
		}
		if !commandOnPath(srv.Command[0]) {
			continue
		}
		return srv, true
	}
	return LanguageServer{}, false
}

// DetectForLanguage returns the server for a specific language name or
// extension string (e.g. "go", ".go", "Go", "typescript").  The matching is
// case-insensitive.  Returns (server, true) only when the binary is on PATH.
func DetectForLanguage(lang string) (LanguageServer, bool) {
	lang = strings.ToLower(strings.TrimPrefix(lang, "."))
	for _, srv := range knownServers {
		if strings.Contains(strings.ToLower(srv.Language), lang) {
			if commandOnPath(srv.Command[0]) {
				return srv, true
			}
		}
		for _, ext := range srv.Extensions {
			if strings.TrimPrefix(ext, ".") == lang {
				if commandOnPath(srv.Command[0]) {
					return srv, true
				}
			}
		}
	}
	return LanguageServer{}, false
}

// KnownServers returns a copy of the full list of known servers (regardless of
// whether their binaries are installed).  Useful for generating help text.
func KnownServers() []LanguageServer {
	out := make([]LanguageServer, len(knownServers))
	copy(out, knownServers)
	return out
}

// ScanFiles recursively lists files in rootDir up to maxDepth levels deep.
// Hidden directories and common ignored directories (vendor, node_modules,
// .git) are skipped.  Returns a list of relative file paths.
func ScanFiles(rootDir string, maxDepth int) ([]string, error) {
	var files []string
	err := scanDir(rootDir, 0, maxDepth, &files)
	return files, err
}

var ignoredDirs = map[string]bool{
	".git": true, ".hg": true, ".svn": true,
	"node_modules": true, "vendor": true, "__pycache__": true,
	".cache": true, "dist": true, "build": true, "target": true,
}

func scanDir(dir string, depth, maxDepth int, out *[]string) error {
	if depth > maxDepth {
		return nil
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil // best-effort
	}
	for _, e := range entries {
		name := e.Name()
		if strings.HasPrefix(name, ".") || ignoredDirs[name] {
			continue
		}
		full := filepath.Join(dir, name)
		if e.IsDir() {
			if err := scanDir(full, depth+1, maxDepth, out); err != nil {
				return err
			}
		} else {
			*out = append(*out, full)
		}
	}
	return nil
}

// ── helpers ───────────────────────────────────────────────────────────────────

func extensionsPresent(exts []string, counts map[string]int) bool {
	for _, e := range exts {
		if counts[e] > 0 {
			return true
		}
	}
	return false
}

func commandOnPath(name string) bool {
	_, err := exec.LookPath(name)
	return err == nil
}
