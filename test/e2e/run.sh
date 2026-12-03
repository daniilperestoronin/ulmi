#!/usr/bin/env bash
# test/e2e/run.sh — build ulmi binary, start Ollama, run E2E tests, stop Ollama.
#
# Usage:
#   bash test/e2e/run.sh
#   ULMI_E2E_MODEL=qwen3:0.6b bash test/e2e/run.sh
#   SKIP_SETUP=true bash test/e2e/run.sh   # skip ollama setup (already done)

set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
MODEL="${ULMI_E2E_MODEL:-smollm2:135m}"
OLLAMA_HOST="${OLLAMA_HOST:-http://localhost:11434}"
SKIP_SETUP="${SKIP_SETUP:-false}"
# Set SKIP_TUI_TESTS=true on headless CI systems that have no PTY support.
SKIP_TUI_TESTS="${SKIP_TUI_TESTS:-false}"
OLLAMA_PID=""
STARTED_OLLAMA=false
EXIT_CODE=0

info()    { echo "[e2e] $*"; }
error()   { echo "[e2e] ERROR: $*" >&2; }

cleanup() {
    if [[ "$STARTED_OLLAMA" == "true" && -n "$OLLAMA_PID" ]]; then
        info "Stopping Ollama (pid=$OLLAMA_PID)..."
        kill "$OLLAMA_PID" 2>/dev/null || true
        wait "$OLLAMA_PID" 2>/dev/null || true
        info "Ollama stopped."
    fi
}
trap cleanup EXIT

# ── 1. Setup (install + pull model) ──────────────────────────────────────────

if [[ "$SKIP_SETUP" != "true" ]]; then
    info "Running setup..."
    ULMI_E2E_MODEL="$MODEL" bash "$REPO_ROOT/test/e2e/setup.sh"
fi

# ── 2. Build ulmi binary ────────────────────────────────────────────────────

info "Building ulmi binary..."
cd "$REPO_ROOT"
make build
BINARY="$REPO_ROOT/bin/ulmi"
info "Binary: $BINARY ($($BINARY version))"

# ── 3. Start Ollama ───────────────────────────────────────────────────────────

if curl -sf "$OLLAMA_HOST/api/tags" &>/dev/null; then
    info "Ollama is already running at $OLLAMA_HOST"
else
    info "Starting Ollama..."
    # METAL_DEVICE_WRAPPER_TYPE=disabled prevents the Xcode GPU debugging
    # wrapper from interfering with Metal command queue creation — without it,
    # MTLDevice::newCommandQueue() can return nil inside some host processes
    # (e.g. Cursor IDE) even when the GPU has free memory.
    METAL_DEVICE_WRAPPER_TYPE="${METAL_DEVICE_WRAPPER_TYPE:-disabled}" \
    OLLAMA_FLASH_ATTENTION="${OLLAMA_FLASH_ATTENTION:-1}" \
    OLLAMA_KV_CACHE_TYPE="${OLLAMA_KV_CACHE_TYPE:-q8_0}" \
    ollama serve >/tmp/ollama-e2e.log 2>&1 &
    OLLAMA_PID=$!
    STARTED_OLLAMA=true

    info "Waiting for Ollama to become ready..."
    for i in $(seq 1 30); do
        if curl -sf "$OLLAMA_HOST/api/tags" &>/dev/null; then
            info "Ollama ready (${i}s)"
            break
        fi
        sleep 1
        if [[ $i -eq 30 ]]; then
            error "Ollama did not start within 30 seconds. See /tmp/ollama-e2e.log"
            exit 1
        fi
    done
fi

# ── 4. Run E2E tests ──────────────────────────────────────────────────────────

info "Running E2E tests (model=$MODEL)..."
cd "$REPO_ROOT"

# Build the -run filter: skip TUI PTY tests on headless/Windows CI.
RUN_FILTER=""
if [[ "$SKIP_TUI_TESTS" == "true" ]]; then
    info "Skipping TUI PTY tests (SKIP_TUI_TESTS=true)"
    RUN_FILTER="-run ^Test[^T]|TestT[^U]|TestTU[^I]"
fi

ULMI_E2E_MODEL="$MODEL" \
ULMI_E2E_BINARY="$BINARY" \
OLLAMA_HOST="$OLLAMA_HOST" \
go test \
    -tags e2e \
    -count=1 \
    -timeout 15m \
    -v \
    ${RUN_FILTER:+"$RUN_FILTER"} \
    ./test/e2e/... || EXIT_CODE=$?

# ── 5. Report ─────────────────────────────────────────────────────────────────

if [[ $EXIT_CODE -eq 0 ]]; then
    info "✓ All E2E tests passed."
else
    error "✗ E2E tests failed (exit code $EXIT_CODE). Ollama log: /tmp/ollama-e2e.log"
fi

exit $EXIT_CODE
