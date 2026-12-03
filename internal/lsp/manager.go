package lsp

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// Manager owns the lifecycle of a single LSP server for a workspace.
//
// The server is started lazily on the first tool call and shut down when
// Close is called.  All tool implementations share a single Manager instance
// (injected via tools.go).
//
// Manager is safe for concurrent use.
type Manager struct {
	mu       sync.Mutex
	rootDir  string
	command  []string
	client   *Client
	initErr  error // sticky error set if initialize fails
	initDone bool
}

// NewManager creates a Manager for the workspace rooted at rootDir,
// using the given server command.
func NewManager(rootDir string, command []string) *Manager {
	return &Manager{rootDir: rootDir, command: command}
}

// AutoManager creates a Manager for rootDir by auto-detecting the LSP server
// from the files in the workspace.
//
// files is the list of workspace file paths used for language detection.
// Returns (manager, true) when a server is found and reachable on PATH, or
// (nil, false) when no appropriate server can be detected.
func AutoManager(rootDir string, files []string) (*Manager, bool) {
	srv, ok := Detect(files)
	if !ok {
		return nil, false
	}
	return NewManager(rootDir, srv.Command), true
}

// client lazily initialises the LSP connection and returns the live client.
// Must be called with m.mu held.
func (m *Manager) getClient(ctx context.Context) (*Client, error) {
	if m.initDone {
		return m.client, m.initErr
	}
	m.initDone = true

	rootURI := pathToFileURI(m.rootDir)
	c, err := NewClient(ctx, m.command, rootURI, nil)
	if err != nil {
		m.initErr = fmt.Errorf("lsp: start server %v: %w", m.command, err)
		return nil, m.initErr
	}
	m.client = c
	return c, nil
}

// call acquires the client (initialising if necessary) and makes a request.
func (m *Manager) call(ctx context.Context, method string, params any) ([]byte, error) {
	m.mu.Lock()
	c, err := m.getClient(ctx)
	m.mu.Unlock()
	if err != nil {
		return nil, err
	}
	return c.Call(ctx, method, params)
}

// ── LSP operations ────────────────────────────────────────────────────────────

// Definition returns the locations of the symbol definition at the given
// position within file.
func (m *Manager) Definition(ctx context.Context, file string, line, col int) ([]Location, error) {
	params := TextDocumentPositionParams{
		TextDocument: TextDocumentIdentifier{URI: pathToFileURI(file)},
		Position:     Position{Line: line, Character: col},
	}
	raw, err := m.call(ctx, "textDocument/definition", params)
	if err != nil {
		return nil, err
	}
	return decodeLocations(raw)
}

// References returns all locations that reference the symbol at the given position.
func (m *Manager) References(ctx context.Context, file string, line, col int) ([]Location, error) {
	params := struct {
		TextDocument TextDocumentIdentifier `json:"textDocument"`
		Position     Position               `json:"position"`
		Context      struct {
			IncludeDeclaration bool `json:"includeDeclaration"`
		} `json:"context"`
	}{
		TextDocument: TextDocumentIdentifier{URI: pathToFileURI(file)},
		Position:     Position{Line: line, Character: col},
	}
	params.Context.IncludeDeclaration = true
	raw, err := m.call(ctx, "textDocument/references", params)
	if err != nil {
		return nil, err
	}
	return decodeLocations(raw)
}

// Hover returns the hover documentation for the symbol at the given position.
func (m *Manager) Hover(ctx context.Context, file string, line, col int) (string, error) {
	params := TextDocumentPositionParams{
		TextDocument: TextDocumentIdentifier{URI: pathToFileURI(file)},
		Position:     Position{Line: line, Character: col},
	}
	raw, err := m.call(ctx, "textDocument/hover", params)
	if err != nil {
		return "", err
	}
	if raw == nil || string(raw) == "null" {
		return "(no hover information available)", nil
	}
	var h Hover
	if err := decodeJSON(raw, &h); err != nil {
		return "", fmt.Errorf("lsp hover decode: %w", err)
	}
	return h.Contents.Value, nil
}

// Symbols searches the workspace for symbols matching query.
func (m *Manager) Symbols(ctx context.Context, query string) ([]SymbolInformation, error) {
	params := WorkspaceSymbolParams{Query: query}
	raw, err := m.call(ctx, "workspace/symbol", params)
	if err != nil {
		return nil, err
	}
	if raw == nil || string(raw) == "null" {
		return nil, nil
	}
	var syms []SymbolInformation
	if err := decodeJSON(raw, &syms); err != nil {
		return nil, fmt.Errorf("lsp symbols decode: %w", err)
	}
	return syms, nil
}

// CallHierarchyPrepare resolves a CallHierarchyItem at the given position,
// which is then passed to IncomingCalls or OutgoingCalls.
func (m *Manager) CallHierarchyPrepare(ctx context.Context, file string, line, col int) ([]CallHierarchyItem, error) {
	params := CallHierarchyPrepareParams{
		TextDocument: TextDocumentIdentifier{URI: pathToFileURI(file)},
		Position:     Position{Line: line, Character: col},
	}
	raw, err := m.call(ctx, "textDocument/prepareCallHierarchy", params)
	if err != nil {
		return nil, err
	}
	if raw == nil || string(raw) == "null" {
		return nil, nil
	}
	var items []CallHierarchyItem
	if err := decodeJSON(raw, &items); err != nil {
		return nil, fmt.Errorf("lsp callHierarchy/prepare decode: %w", err)
	}
	return items, nil
}

// IncomingCalls returns the callers of item.
func (m *Manager) IncomingCalls(ctx context.Context, item CallHierarchyItem) ([]CallHierarchyIncomingCall, error) {
	params := CallHierarchyIncomingCallsParams{Item: item}
	raw, err := m.call(ctx, "callHierarchy/incomingCalls", params)
	if err != nil {
		return nil, err
	}
	if raw == nil || string(raw) == "null" {
		return nil, nil
	}
	var calls []CallHierarchyIncomingCall
	if err := decodeJSON(raw, &calls); err != nil {
		return nil, fmt.Errorf("lsp incomingCalls decode: %w", err)
	}
	return calls, nil
}

// OutgoingCalls returns the functions called by item.
func (m *Manager) OutgoingCalls(ctx context.Context, item CallHierarchyItem) ([]CallHierarchyOutgoingCall, error) {
	params := CallHierarchyOutgoingCallsParams{Item: item}
	raw, err := m.call(ctx, "callHierarchy/outgoingCalls", params)
	if err != nil {
		return nil, err
	}
	if raw == nil || string(raw) == "null" {
		return nil, nil
	}
	var calls []CallHierarchyOutgoingCall
	if err := decodeJSON(raw, &calls); err != nil {
		return nil, fmt.Errorf("lsp outgoingCalls decode: %w", err)
	}
	return calls, nil
}

// Close shuts down the LSP server. Safe to call multiple times.
func (m *Manager) Close(ctx context.Context) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.client != nil {
		_ = m.client.Close(ctx) // shutdown best-effort; Close error is not actionable here
		m.client = nil
	}
}

// ── Helpers ───────────────────────────────────────────────────────────────────

// pathToFileURI converts an absolute path to a file:// URI.
func pathToFileURI(path string) string {
	if path == "" {
		return ""
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		abs = path
	}
	// Normalise to forward slashes.
	abs = filepath.ToSlash(abs)
	if !strings.HasPrefix(abs, "/") {
		abs = "/" + abs
	}
	return "file://" + abs
}

// fileURIToPath converts a file:// URI back to a local path.
func fileURIToPath(uri string) string {
	path := strings.TrimPrefix(uri, "file://")
	if os.PathSeparator == '\\' {
		// Windows: strip leading slash before drive letter.
		path = strings.TrimPrefix(path, "/")
		path = filepath.FromSlash(path)
	}
	return path
}

// decodeLocations decodes a JSON []Location (or a single Location).
func decodeLocations(raw []byte) ([]Location, error) {
	if raw == nil || string(raw) == "null" {
		return nil, nil
	}
	// Try array first.
	var locs []Location
	if err := decodeJSON(raw, &locs); err == nil {
		return locs, nil
	}
	// Fall back to single Location.
	var loc Location
	if err := decodeJSON(raw, &loc); err != nil {
		return nil, fmt.Errorf("lsp: decode locations: %w", err)
	}
	if loc.URI != "" {
		return []Location{loc}, nil
	}
	return nil, nil
}

func decodeJSON(raw []byte, v any) error {
	return jsonUnmarshal(raw, v)
}
