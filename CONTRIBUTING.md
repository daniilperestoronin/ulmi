# Contributing to Ulmi

Thanks for your interest in improving Ulmi. Contributions of every size
are welcome — bug reports, typo fixes, new tools, providers, or whole
features.

This document is the **human workflow**: how to report issues and send
pull requests. Coding standards for humans and coding agents live in
[`AGENTS.md`](AGENTS.md). The technical setup (build, test, lint, layout,
adding a provider or tool) is in [`docs/development.md`](docs/development.md).

## Ways to contribute

- **Report bugs.** Open an issue with reproduction steps, expected and
  actual behaviour, and the relevant log output. Include your OS, Go
  version (`go version`), and `ulmi version`.
- **Propose features.** Open an issue describing the use-case and a rough
  sketch of the API or UX before writing code. This avoids wasted work on
  designs that don't fit the project's direction.
- **Improve docs.** Documentation lives in [`docs/`](docs/README.md).
  Every push to `main` automatically rebuilds and redeploys the
  documentation site at
  [daniilperestoronin.github.io/ulmi](https://daniilperestoronin.github.io/ulmi/),
  so even small clarifications ship within minutes of merging.
- **Send pull requests.** See the workflow below.

## Development setup

A quick recap (full guide in [`docs/development.md`](docs/development.md)):

```bash
git clone https://github.com/daniilperestoronin/ulmi.git
cd ulmi
make build      # produces ./bin/ulmi
make test       # unit tests
make lint       # golangci-lint
make fmt        # gofmt + goimports
```

Requirements: **Go 1.26.11+**, GNU Make, and `golangci-lint` for the lint
target.

## Pull-request workflow

1. **Fork** the repository and create a feature branch from `main`:

   ```bash
   git checkout -b feat/my-feature
   ```

2. **Make focused commits.** Keep each commit small and self-contained.
   Conventional-commit prefixes are encouraged but not required:

   - `feat:` — new user-visible feature
   - `fix:` — bug fix
   - `docs:` — documentation only
   - `refactor:` — internal change with no behaviour difference
   - `test:` — tests only
   - `chore:` — tooling, deps, CI

3. **Follow [`AGENTS.md`](AGENTS.md).** New or changed behaviour should
   ship with tests. Public-facing changes should be reflected in
   [`docs/`](docs/README.md) and, when appropriate,
   [`CHANGELOG.md`](CHANGELOG.md) under `[Unreleased]`.

4. **Run the full check locally** before opening a PR:

   ```bash
   make fmt test lint
   ```

5. **Open a pull request** against `main`. Describe what changed and
   why, and link any related issue. CI must be green to merge.

## Coding standards

Humans and coding agents follow the same rules in
[`AGENTS.md`](AGENTS.md). CI rejects `gofmt` / `goimports` /
`golangci-lint` failures.

For how to add a provider, tool, or MCP transport, see
[`docs/development.md`](docs/development.md).

## Reporting security issues

Do **not** open public issues for security-sensitive bugs. Follow
[`SECURITY.md`](SECURITY.md): report privately via GitHub security
advisories so a fix can be coordinated before disclosure.

## Code of conduct

Be respectful and constructive. We expect contributors to follow the
spirit of the [Contributor Covenant](https://www.contributor-covenant.org/version/2/1/code_of_conduct/):
assume good faith, focus on the work, and help newcomers feel welcome.

## License

By contributing, you agree that your contributions will be licensed under
the [MIT License](LICENSE.md) that covers the project.
