// Package lsp provides an experimental LSP (Language Server Protocol) client
// for ulmi agents.
//
// # Overview
//
// The LSP package enables agents to query language-server information:
// go-to-definition, find-references, hover documentation, workspace symbols,
// and call hierarchies.  It is intentionally kept experimental and is only
// activated when the environment variable ULMI_EXPERIMENTAL_LSP=true is set.
//
// # Architecture
//
//   - protocol.go  — LSP JSON types (Position, Range, Location, …)
//   - client.go    — Content-Length–framed JSON-RPC 2.0 client over stdio
//   - detect.go    — auto-detects the LSP server binary for the workspace
//   - manager.go   — single-server lifecycle (lazy init, graceful shutdown)
//   - tools.go     — tool.Tool implementations wrapping the Manager
//
// # Wire protocol
//
// LSP uses HTTP-style Content-Length headers to delimit JSON-RPC 2.0 messages:
//
//	Content-Length: <len>\r\n
//	\r\n
//	<json-rpc-message>
//
// Unlike MCP (which uses newline-delimited JSON), each message must be
// preceded by this header.
package lsp

// ── Positions and ranges ──────────────────────────────────────────────────────

// Position is a zero-based line and character offset within a text document.
type Position struct {
	// Line is the zero-based line number.
	Line int `json:"line"`
	// Character is the zero-based UTF-16 character offset on the line.
	Character int `json:"character"`
}

// Range is a span of text in a document.
type Range struct {
	Start Position `json:"start"`
	End   Position `json:"end"`
}

// Location is a file URI plus a range within that file.
type Location struct {
	URI   string `json:"uri"`
	Range Range  `json:"range"`
}

// ── Hover ─────────────────────────────────────────────────────────────────────

// Hover is the result of a textDocument/hover request.
type Hover struct {
	// Contents is the human-readable documentation.
	// In modern LSP (3.16+) this is a MarkupContent object; in older servers
	// it may be a string or array.  We capture the raw JSON and extract the
	// text lazily.
	Contents HoverContents `json:"contents"`
	Range    *Range        `json:"range,omitempty"`
}

// HoverContents wraps the union type returned by textDocument/hover.
type HoverContents struct {
	// Kind is "plaintext" or "markdown".
	Kind  string `json:"kind,omitempty"`
	Value string `json:"value,omitempty"`
}

// ── Symbols ───────────────────────────────────────────────────────────────────

// SymbolKind is the category of a symbol (class, function, variable, …).
type SymbolKind int

// LSP SymbolKind values from the Language Server Protocol specification.
const (
	SymbolKindFile          SymbolKind = 1
	SymbolKindModule        SymbolKind = 2
	SymbolKindNamespace     SymbolKind = 3
	SymbolKindPackage       SymbolKind = 4
	SymbolKindClass         SymbolKind = 5
	SymbolKindMethod        SymbolKind = 6
	SymbolKindProperty      SymbolKind = 7
	SymbolKindField         SymbolKind = 8
	SymbolKindConstructor   SymbolKind = 9
	SymbolKindEnum          SymbolKind = 10
	SymbolKindInterface     SymbolKind = 11
	SymbolKindFunction      SymbolKind = 12
	SymbolKindVariable      SymbolKind = 13
	SymbolKindConstant      SymbolKind = 14
	SymbolKindString        SymbolKind = 15
	SymbolKindNumber        SymbolKind = 16
	SymbolKindBoolean       SymbolKind = 17
	SymbolKindArray         SymbolKind = 18
	SymbolKindObject        SymbolKind = 19
	SymbolKindKey           SymbolKind = 20
	SymbolKindNull          SymbolKind = 21
	SymbolKindEnumMember    SymbolKind = 22
	SymbolKindStruct        SymbolKind = 23
	SymbolKindEvent         SymbolKind = 24
	SymbolKindOperator      SymbolKind = 25
	SymbolKindTypeParameter SymbolKind = 26
)

// symbolKindNames maps SymbolKind to a human-readable label.
var symbolKindNames = map[SymbolKind]string{
	SymbolKindFile: "file", SymbolKindModule: "module", SymbolKindNamespace: "namespace",
	SymbolKindPackage: "package", SymbolKindClass: "class", SymbolKindMethod: "method",
	SymbolKindProperty: "property", SymbolKindField: "field", SymbolKindConstructor: "constructor",
	SymbolKindEnum: "enum", SymbolKindInterface: "interface", SymbolKindFunction: "function",
	SymbolKindVariable: "variable", SymbolKindConstant: "constant", SymbolKindString: "string",
	SymbolKindNumber: "number", SymbolKindBoolean: "boolean", SymbolKindArray: "array",
	SymbolKindObject: "object", SymbolKindKey: "key", SymbolKindNull: "null",
	SymbolKindEnumMember: "enumMember", SymbolKindStruct: "struct", SymbolKindEvent: "event",
	SymbolKindOperator: "operator", SymbolKindTypeParameter: "typeParameter",
}

// String returns the human-readable name of the symbol kind.
func (k SymbolKind) String() string {
	if s, ok := symbolKindNames[k]; ok {
		return s
	}
	return "unknown"
}

// SymbolInformation describes a workspace symbol.
type SymbolInformation struct {
	Name     string     `json:"name"`
	Kind     SymbolKind `json:"kind"`
	Location Location   `json:"location"`
	// ContainerName is the name of the enclosing scope (e.g. package or class).
	ContainerName string `json:"containerName,omitempty"`
}

// ── Call hierarchy ────────────────────────────────────────────────────────────

// CallHierarchyItem represents a node in a call hierarchy graph.
type CallHierarchyItem struct {
	Name           string     `json:"name"`
	Kind           SymbolKind `json:"kind"`
	URI            string     `json:"uri"`
	Range          Range      `json:"range"`
	SelectionRange Range      `json:"selectionRange"`
	Detail         string     `json:"detail,omitempty"`
}

// CallHierarchyIncomingCall is a call that invokes the target item.
type CallHierarchyIncomingCall struct {
	From       CallHierarchyItem `json:"from"`
	FromRanges []Range           `json:"fromRanges"`
}

// CallHierarchyOutgoingCall is a call made by the target item.
type CallHierarchyOutgoingCall struct {
	To         CallHierarchyItem `json:"to"`
	FromRanges []Range           `json:"fromRanges"`
}

// ── LSP request/response helpers ─────────────────────────────────────────────

// TextDocumentIdentifier identifies an open text document by URI.
type TextDocumentIdentifier struct {
	URI string `json:"uri"`
}

// TextDocumentPositionParams combines a document identifier with a cursor position.
type TextDocumentPositionParams struct {
	TextDocument TextDocumentIdentifier `json:"textDocument"`
	Position     Position               `json:"position"`
}

// InitializeParams is the payload for the "initialize" request.
type InitializeParams struct {
	ProcessID    int                `json:"processId"`
	RootURI      string             `json:"rootUri"`
	Capabilities ClientCapabilities `json:"capabilities"`
	ClientInfo   clientInfo         `json:"clientInfo"`
}

// ClientCapabilities is the subset of LSP client capabilities ulmi advertises.
type ClientCapabilities struct {
	TextDocument TextDocumentClientCapabilities `json:"textDocument"`
	Workspace    WorkspaceClientCapabilities    `json:"workspace"`
}

// TextDocumentClientCapabilities advertises textDocument/* support.
type TextDocumentClientCapabilities struct {
	Hover         HoverClientCapabilities `json:"hover"`
	Definition    struct{}                `json:"definition"`
	References    struct{}                `json:"references"`
	CallHierarchy struct{}                `json:"callHierarchy"`
}

// HoverClientCapabilities advertises hover markup formats.
type HoverClientCapabilities struct {
	ContentFormat []string `json:"contentFormat"`
}

// WorkspaceClientCapabilities advertises workspace/* support.
type WorkspaceClientCapabilities struct {
	Symbol struct{} `json:"symbol"`
}

type clientInfo struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

// WorkspaceSymbolParams is the payload for workspace/symbol.
type WorkspaceSymbolParams struct {
	Query string `json:"query"`
}

// CallHierarchyPrepareParams is the payload for callHierarchy/prepare.
type CallHierarchyPrepareParams = TextDocumentPositionParams

// CallHierarchyIncomingCallsParams is the payload for callHierarchy/incomingCalls.
type CallHierarchyIncomingCallsParams struct {
	Item CallHierarchyItem `json:"item"`
}

// CallHierarchyOutgoingCallsParams is the payload for callHierarchy/outgoingCalls.
type CallHierarchyOutgoingCallsParams struct {
	Item CallHierarchyItem `json:"item"`
}
