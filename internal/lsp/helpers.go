package lsp

import "encoding/json"

// jsonUnmarshal is a thin wrapper kept here so the package avoids direct
// encoding/json imports scattered across multiple files.
func jsonUnmarshal(data []byte, v any) error {
	return json.Unmarshal(data, v)
}
