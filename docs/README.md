# Ulmi Documentation

```text
╻ ╻╻  ┏┳┓╻
┃ ┃┃  ┃┃┃┃
┗━┛┗━╸╹ ╹╹
```

**Ulmi** (Universal Language Model Interface) is an open-source terminal AI
agent for coding, research, and automation, written in Go. Use it to explore
projects, write code, work with files, and automate tasks with natural-language
instructions.

Connect your preferred language model, extend its capabilities with
[MCP tools](mcp.md) and reusable [skills](skills.md), and control which actions
it can take through [permissions](permissions.md).

Supports OpenAI, Anthropic, Google Gemini, local models through Ollama,
and OpenAI-compatible endpoints. See [Configuration](configuration.md) to
set up a provider.

This directory is the canonical source of project documentation. The top-level
[`README`](../README.md) only contains a short project blurb and links into
this directory.

---

## For users

Start here if you want to install Ulmi and use it day-to-day.

| Document | What it covers |
|---|---|
| [Getting Started](getting-started.md) | Install Ulmi, set up a provider, run your first prompt |
| [Configuration](configuration.md) | YAML config files, environment variables, precedence rules |
| [CLI Reference](cli.md) | Every `ulmi` subcommand and flag |
| [TUI Guide](tui.md) | Interactive terminal UI: slash commands, keybindings, layout |
| [Queue, tasks & shells](tui-multitask.md) | Message queue, `/tasks`, `/ps`, `/batch`, chrome focus |
| [Agents](agents.md) | Built-in agents (`build`, `plan`) and writing your own |
| [Tools](tools.md) | All built-in tools the agent can invoke |
| [Permissions](permissions.md) | The allow / ask / deny permission model |
| [Sessions](sessions.md) | Persisting, resuming, compacting and exporting conversations |
| [Snapshots (Undo / Redo)](snapshots.md) | How file mutations are tracked and reverted |
| [Skills](skills.md) | Markdown skills auto-injected into the system prompt |
| [Themes](tui.md#themes) | Built-in themes and authoring custom YAML themes |
| [MCP](mcp.md) | Connecting Model Context Protocol servers |
| [LSP](lsp.md) | Experimental Language Server Protocol integration |
| [FAQ](faq.md) | Common questions and troubleshooting |

## For contributors

Start here if you want to read or change the Ulmi source.

| Document | What it covers |
|---|---|
| [Contributing](../CONTRIBUTING.md) | Issues, pull requests |
| [Security](../SECURITY.md) | Private vulnerability disclosure |
| [AGENTS.md](../AGENTS.md) | Coding standards for humans and coding agents |
| [Architecture](architecture.md) | High-level design, package map, data flow |
| [Development](development.md) | Build, test, lint, release, project layout |

### Internals (ADRs)

These sit after the contributor guides in the sidebar (`weight` 220+).

| Document | What it covers |
|---|---|
| [Executable Tool Contracts](architecture/tool-contracts.md) | Description, schema, path and output contract decisions |
| [V4A apply_patch ADR](architecture/apply-patch-v4a.md) | Proposed migration from unified diff to V4A |

## Canonical references

Other pages should **link** here instead of restating the contract:

| Contract | Page |
|---|---|
| YAML keys and merge order | [Configuration](configuration.md) |
| MCP transports and `mcp__server__tool` names | [MCP](mcp.md) |
| Slash commands and keybindings | [TUI Guide](tui.md) |
| CLI tree and flags | [CLI Reference](cli.md) |
| Built-in tools | [Tools](tools.md) |

---

## Project links

- Source: [github.com/daniilperestoronin/ulmi](https://github.com/daniilperestoronin/ulmi)
- Releases: [GitHub Releases](https://github.com/daniilperestoronin/ulmi/releases)
- Changelog: [`CHANGELOG.md`](../CHANGELOG.md)
- License: [`LICENSE.md`](../LICENSE.md) (MIT)

## Conventions used in this documentation

- Commands prefixed with `$` are run in your shell.
- Commands prefixed with `/` are entered inside the Ulmi TUI.
- File paths starting with `~/` are relative to your home directory.
- All YAML examples use the official keys recognised by the loader in
  [`internal/config`](../internal/config).
