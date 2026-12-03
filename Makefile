.PHONY: build build-check test test-integration test-e2e e2e-setup e2e-mock e2e-mock-pty install-lint lint cover cover-ci install clean fmt \
        vendor vendor-verify vendor-sync bench binary-size security govulncheck fuzz-ci \
        site-serve site-build site-clean

BINARY       := bin/ulmi
BINARY_STRIP := bin/ulmi-stripped
MAIN         := ./cmd/ulmi
VERSION      ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo "dev")
LDFLAGS      := -ldflags "-X github.com/daniilperestoronin/ulmi/internal/cli.Version=$(VERSION)"
GOFLAGS      := -race
# Override from CLI: make test TEST_TIMEOUT=10m
TEST_TIMEOUT ?= 5m

# Use vendor directory when it exists; fall back to module cache otherwise.
ifneq ($(wildcard vendor/.),)
  MODFLAGS := -mod=vendor
else
  MODFLAGS :=
endif

# ── Build ─────────────────────────────────────────────────────────────────────

# Build the main binary.
build:
	go build $(MODFLAGS) $(LDFLAGS) -o $(BINARY) $(MAIN)

# Compile-check all packages without producing binaries.
# Used in CI to verify every package compiles before running tests.
build-check:
	go build $(MODFLAGS) ./...

# ── Tests ─────────────────────────────────────────────────────────────────────

# Full unit+integration suite with -race, including internal/snapshot.
test:
	go test $(MODFLAGS) $(GOFLAGS) -count=1 -timeout=$(TEST_TIMEOUT) ./...

# Run only cross-package integration tests. These are also part of make test.
test-integration:
	go test $(MODFLAGS) $(GOFLAGS) -count=1 -timeout=$(TEST_TIMEOUT) ./test/integration/...

# Install Ollama and pull the test model (run once before test-e2e).
# Override model: ULMI_E2E_MODEL=qwen3:0.6b make e2e-setup
e2e-setup:
	bash test/e2e/setup.sh

# Run E2E tests: builds binary, starts Ollama, runs tests, stops Ollama.
# Override model: ULMI_E2E_MODEL=qwen3:0.6b make test-e2e
test-e2e:
	bash test/e2e/run.sh

# Run mock-provider E2E tests (no Ollama required).
e2e-mock: build
	ULMI_E2E_BINARY=$(abspath $(BINARY)) go test $(MODFLAGS) -tags e2e -v -run TestE2E_Mock -timeout=$(TEST_TIMEOUT) ./test/e2e/...

# Run the CI-safe PTY subset against mock providers (Unix only).
e2e-mock-pty: build
	ULMI_E2E_BINARY=$(abspath $(BINARY)) go test $(MODFLAGS) -tags e2e -v \
		-run 'TestTUI_(Launches|CtrlC_Quits|Mock_)' -timeout=$(TEST_TIMEOUT) ./test/e2e/...

# ── Lint ──────────────────────────────────────────────────────────────────────

GOLANGCI_LINT         := $(shell go env GOPATH)/bin/golangci-lint
GOLANGCI_LINT_VERSION := $(shell tr -d '[:space:]' < .golangci-version)

# Install golangci-lint v2 when missing or outdated (built with project's Go toolchain).
install-lint:
	@if [ ! -x '$(GOLANGCI_LINT)' ] || ! '$(GOLANGCI_LINT)' version 2>/dev/null | grep -Fq '$(GOLANGCI_LINT_VERSION)'; then \
		echo "Installing golangci-lint v$(GOLANGCI_LINT_VERSION)..."; \
		go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v$(GOLANGCI_LINT_VERSION); \
	fi

lint: install-lint
	$(GOLANGCI_LINT) run --timeout=5m

# ── Coverage ─────────────────────────────────────────────────────────────────

# Full coverage report — opens HTML in browser (for local use).
cover:
	go test $(MODFLAGS) $(GOFLAGS) -count=1 -coverprofile=coverage.out ./...
	go tool cover -html=coverage.out -o coverage.html
	@echo "Coverage report: coverage.html"

# Coverage percentage printed to stdout (used in CI — no HTML, no -race).
# This is not whole-module coverage: cmd/ulmi has no tests, and
# internal/snapshot/* is omitted because subprocess GOCOVERDIR/covdata
# is not collected in CI. Fails if total is below .cover-threshold.
# See docs/development.md.
COVER_THRESHOLD := $(shell tr -d '[:space:]' < .cover-threshold)

cover-ci:
	go test $(MODFLAGS) -count=1 -coverprofile=coverage.out \
	  $$(go list $(MODFLAGS) ./... | grep -v 'cmd/ulmi$$' | grep -v '/snapshot')
	@go tool cover -func=coverage.out | tail -1
	@total=$$(go tool cover -func=coverage.out | awk '/^total:/ { gsub(/%/,"",$$NF); print $$NF }'); \
	awk -v t="$$total" -v m="$(COVER_THRESHOLD)" 'BEGIN { \
	  if (t == "" || m == "") { print "ERROR: missing coverage total or .cover-threshold"; exit 1 } \
	  if ((t+0) < (m+0)) { printf "ERROR: coverage %s%% is below threshold %s%%\n", t, m; exit 1 } \
	}'

# ── Install / Run ─────────────────────────────────────────────────────────────

install:
	go install $(MODFLAGS) $(LDFLAGS) $(MAIN)

fmt:
	gofmt -w cmd internal test
	goimports -w cmd internal test

clean:
	rm -rf bin/ coverage.out coverage.html

# Run the binary (build first).
run: build
	./$(BINARY)

# ── Vendor ───────────────────────────────────────────────────────────────────

# Populate / refresh the vendor directory.
# Run this after changing go.mod or go.sum.
vendor:
	go mod tidy
	go mod vendor
	@echo "vendor/ updated ($(shell find vendor -name '*.go' | wc -l | tr -d ' ') Go source files)"

# Verify module hashes only (read-only, safe in CI).
vendor-verify:
	go mod verify

# Verify that vendor/ is consistent with go.mod and go.sum.
# Useful in CI to catch out-of-date vendor trees.
vendor-sync:
	go mod verify
	go mod vendor
	@git diff --exit-code vendor/ || (echo "ERROR: vendor/ is out of sync — run 'make vendor'" && exit 1)

# ── Performance ───────────────────────────────────────────────────────────────

# Full benchmark suite: startup time + binary sizes.
bench: build
	ULMI_E2E_BINARY=$(abspath $(BINARY)) go test $(MODFLAGS) -tags e2e -bench=BenchmarkStartup -benchtime=5x -timeout=2m ./test/e2e/...
	@echo "--- Binary size (unstripped) ---"
	@du -sh $(BINARY)
	$(MAKE) binary-size

# Build a stripped release binary (no CGO) and assert it is under 30 MB.
binary-size:
	CGO_ENABLED=0 go build $(MODFLAGS) -trimpath \
	  -ldflags="-s -w -X github.com/daniilperestoronin/ulmi/internal/cli.Version=$(VERSION)" \
	  -o $(BINARY_STRIP) $(MAIN)
	@SIZE=$$(du -sm $(BINARY_STRIP) | cut -f1); \
	  echo "Stripped binary size: $${SIZE} MB"; \
	  if [ "$$SIZE" -gt 30 ]; then \
	    echo "ERROR: binary exceeds 30 MB limit (got $${SIZE} MB)"; exit 1; \
	  fi; \
	echo "OK: $${SIZE} MB <= 30 MB"

# Time-boxed fuzz of existing targets. Do not pass -race: fuzz
# instrumentation and the race detector do not mix well. Keep this list
# in sync with docs/development.md.
FUZZ_TIME ?= 20s

fuzz-ci:
	go test $(MODFLAGS) -count=1 -fuzz=FuzzDecodeJSONRPC -fuzztime=$(FUZZ_TIME) ./internal/mcp
	go test $(MODFLAGS) -count=1 -fuzz=FuzzParse -fuzztime=$(FUZZ_TIME) ./internal/mention
	go test $(MODFLAGS) -count=1 -fuzz=FuzzParse -fuzztime=$(FUZZ_TIME) ./internal/tool/tools/patch
	go test $(MODFLAGS) -count=1 -fuzz=FuzzParseAndMerge -fuzztime=$(FUZZ_TIME) ./internal/config
	go test $(MODFLAGS) -count=1 -fuzz=FuzzDoubleStarMatch -fuzztime=$(FUZZ_TIME) ./internal/tool/tools/glob
	go test $(MODFLAGS) -count=1 -fuzz=FuzzMatchPattern -fuzztime=$(FUZZ_TIME) ./internal/permission
	go test $(MODFLAGS) -count=1 -fuzz=FuzzParse -fuzztime=$(FUZZ_TIME) ./internal/slash

# ── Docs site (Hugo + Hextra) ─────────────────────────────────────────────────

# Run a local Hugo server with hot reload.
# First time only: `cd website && hugo mod get -u`.
site-serve:
	cd website && hugo server --buildDrafts

# Build the production site into website/public/.
site-build:
	cd website && hugo --minify --gc

# Remove generated artifacts.
site-clean:
	rm -rf website/public website/resources website/.hugo_build.lock

# ── Security ─────────────────────────────────────────────────────────────────

# Scan both current files and all reachable Git history. Do not use @latest.
GITLEAKS_VERSION := $(shell tr -d '[:space:]' < .gitleaks-version)
GITLEAKS := GOFLAGS= go run github.com/zricethezav/gitleaks/v8@v$(GITLEAKS_VERSION)

security:
	@test "$$(git rev-parse --is-shallow-repository)" = false || \
	  { echo "ERROR: security scan requires full Git history (git fetch --unshallow)"; exit 1; }
	$(GITLEAKS) git --config=.gitleaks.toml --redact --verbose --no-banner --ignore-gitleaks-allow --log-opts="--all --full-history -m" .
	$(GITLEAKS) dir --config=.gitleaks.toml --redact --verbose --no-banner --ignore-gitleaks-allow .
	@echo "=== Checking exec.Command vs exec.CommandContext ==="
	@if grep -rn --include='*.go' --exclude='*_test.go' 'exec\.Command(' cmd internal test; then \
	  echo "ERROR: exec.Command() without context found"; exit 1; \
	else \
	  status=$$?; test "$$status" -eq 1 || exit "$$status"; \
	  echo "OK: all non-test exec.Command calls use CommandContext."; \
	fi

# Scan reachable code for known vulnerabilities. Version is pinned in
# .govulncheck-version (same scheme as .golangci-version). Do not use @latest.
# A failing scan is a real vuln in the module graph, not advisory noise.
GOVULNCHECK_VERSION := $(shell tr -d '[:space:]' < .govulncheck-version)

govulncheck:
	GOFLAGS= go run golang.org/x/vuln/cmd/govulncheck@v$(GOVULNCHECK_VERSION) ./...
