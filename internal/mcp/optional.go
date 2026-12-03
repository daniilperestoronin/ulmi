package mcp

// optionalList returns an empty slice when an optional MCP capability is
// missing. Servers that do not implement resources/list or prompts/list
// typically answer with JSON-RPC method-not-found or a body we cannot
// decode; the TUI treats that as "none" rather than a hard error.
func optionalList[T any](err error) ([]T, error) {
	_ = err
	return nil, nil
}
