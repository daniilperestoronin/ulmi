# Tool interface

Implement `tool.Tool`:

- `Name() string` -- unique ID used in tool_call
- `Description() string` -- shown to LLM
- `Schema() json.RawMessage` -- valid JSON Schema for params
- `Run(ctx context.Context, params json.RawMessage) (string, error)` -- result goes to LLM

For PTY/interactive tools, implement `tool.StreamingTool`:

- `RunStream(ctx, params, sio StreamIO) (string, error)`
- `sio.OnOutput(chunk)` for real-time output, `sio.Stdin` for user input

Register statically configured tools in
`internal/tool/builtin/registry.go` (`NewRegistry`). Runtime-only tools
(`task`, `question`, `skill`, LSP, MCP) are wired from `internal/cli`.
Place the implementation in `internal/tool/tools/<name>/tool.go`.
