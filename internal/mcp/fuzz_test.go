package mcp

import (
	"encoding/json"
	"testing"
)

func FuzzDecodeJSONRPC(f *testing.F) {
	f.Add([]byte(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}`))
	f.Add([]byte(`{"jsonrpc":"2.0","id":1,"result":{"tools":[]}}`))
	f.Add([]byte(`{"jsonrpc":"2.0","id":1,"error":{"code":-32600,"message":"invalid"}}`))
	f.Add([]byte(`{"jsonrpc":"2.0","method":"notifications/initialized"}`))
	f.Add([]byte(`{}`))

	f.Fuzz(func(_ *testing.T, data []byte) {
		if len(data) > 8192 {
			data = data[:8192]
		}
		var req Request
		_ = json.Unmarshal(data, &req)
		var resp Response
		_ = json.Unmarshal(data, &resp)
	})
}
