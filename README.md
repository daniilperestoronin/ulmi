<div align="center">
  <img src="docs/assets/logo.svg" alt="Ulmi — terminal AI agent for coding, research, and automation" width="240" />
</div>

<br />

<p align="center">An open-source terminal AI agent for coding, research, and automation.</p>

![Ulmi demo: select a model and theme, create and run a Python script, then review changes](docs/assets/ulmi-demo.gif)

**ulmi** (Universal Language Model Interface) is an open-source AI agent
for your terminal. Use it to explore projects, write code, work with files,
and automate tasks with natural-language instructions. Connect your preferred
language model, extend its capabilities with MCP tools and reusable skills,
and control which actions it can take.

Supports OpenAI, Anthropic, Google Gemini, local models through Ollama,
and OpenAI-compatible endpoints.

> **Ulmi is under active development.** Some features may be unstable or change
> between releases. Bug reports, ideas, and feature requests are very welcome —
> please [open an issue](https://github.com/daniilperestoronin/gollma-protorype/issues)!

## Documentation

All project documentation lives under `[docs/](docs/README.md)` and is also
published as a browsable site at
**[daniilperestoronin.github.io/ulmi](https://daniilperestoronin.github.io/ulmi/)**.

### For users

- [Getting Started](docs/getting-started.md) — install and run.
- [Configuration](docs/configuration.md) — YAML, env vars, precedence.
- [CLI Reference](docs/cli.md) — every subcommand and flag.
- [TUI Guide](docs/tui.md) — slash commands, keybindings, themes.
- [Queue, tasks & shells](docs/tui-multitask.md) — follow-up queue, `/tasks`, `/ps`.
- [Agents](docs/agents.md) — built-in and user-defined.
- [Tools](docs/tools.md) — what the agent can do.
- [Permissions](docs/permissions.md) — allow / ask / deny model.
- [Sessions](docs/sessions.md) — persistence, resume, compact, export.
- [Snapshots](docs/snapshots.md) — undo / redo with two backends.
- [Skills](docs/skills.md) — auto-injected workspace context.
- [MCP](docs/mcp.md) — Model Context Protocol servers.
- [LSP](docs/lsp.md) — experimental language-server tools.
- [FAQ](docs/faq.md) — common questions.

### For contributors

- [Contributing](CONTRIBUTING.md) — how to report bugs and send PRs.
- [Architecture](docs/architecture.md) — design and package map.
- [Development](docs/development.md) — build, test, lint workflows.
- [Changelog](CHANGELOG.md).

## License

Ulmi is released under the [MIT License](LICENSE.md).
