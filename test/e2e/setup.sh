#!/usr/bin/env bash
# test/e2e/setup.sh — install Ollama and pull the E2E test model.
#
# Usage:
#   bash test/e2e/setup.sh
#   ULMI_E2E_MODEL=qwen3:0.6b bash test/e2e/setup.sh
#
# The script is idempotent: safe to run multiple times.

set -euo pipefail

MODEL="${ULMI_E2E_MODEL:-smollm2:135m}"
OLLAMA_HOST="${OLLAMA_HOST:-http://localhost:11434}"

info()  { echo "[setup] $*"; }
error() { echo "[setup] ERROR: $*" >&2; exit 1; }

# ── 1. Install Ollama ─────────────────────────────────────────────────────────

install_ollama_macos() {
    if command -v brew &>/dev/null; then
        info "Installing Ollama via Homebrew..."
        brew install ollama
    else
        info "Homebrew not found — downloading Ollama binary directly..."
        local arch
        arch=$(uname -m)
        local url
        case "$arch" in
            arm64)  url="https://ollama.com/download/ollama-darwin-arm64" ;;
            x86_64) url="https://ollama.com/download/ollama-darwin-amd64" ;;
            *) error "Unsupported architecture: $arch" ;;
        esac
        local dest="/usr/local/bin/ollama"
        curl -fsSL "$url" -o "$dest"
        chmod +x "$dest"
        info "Ollama installed to $dest"
    fi
}

install_ollama_linux() {
    info "Installing Ollama via official install script..."
    curl -fsSL https://ollama.com/install.sh | sh
}

if command -v ollama &>/dev/null; then
    info "Ollama already installed: $(ollama --version 2>/dev/null || echo 'version unknown')"
else
    info "Ollama not found — installing..."
    case "$(uname -s)" in
        Darwin) install_ollama_macos ;;
        Linux)  install_ollama_linux ;;
        *)      error "Unsupported OS: $(uname -s)" ;;
    esac
fi

# ── 2. Pull the test model ────────────────────────────────────────────────────

# Ollama must be running to pull. Start it if needed.
if ! curl -sf "$OLLAMA_HOST/api/tags" &>/dev/null; then
    info "Ollama is not running — starting it in background..."
    METAL_DEVICE_WRAPPER_TYPE=disabled ollama serve &>/tmp/ollama-setup.log &
    OLLAMA_SETUP_PID=$!

    info "Waiting for Ollama to become ready..."
    for i in $(seq 1 30); do
        if curl -sf "$OLLAMA_HOST/api/tags" &>/dev/null; then
            info "Ollama is ready (${i}s)"
            break
        fi
        sleep 1
        if [[ $i -eq 30 ]]; then
            error "Ollama did not start within 30 seconds. See /tmp/ollama-setup.log"
        fi
    done

    STARTED_BY_SETUP=true
fi

info "Pulling model: $MODEL"
ollama pull "$MODEL"
info "Model '$MODEL' is ready."

# If we started Ollama just for the pull, stop it now.
# The test/e2e/run.sh will start it again with proper lifecycle control.
if [[ "${STARTED_BY_SETUP:-false}" == "true" ]]; then
    info "Stopping Ollama (started by setup)..."
    kill "$OLLAMA_SETUP_PID" 2>/dev/null || true
    wait "$OLLAMA_SETUP_PID" 2>/dev/null || true
fi

info "Setup complete. Run 'make test-e2e' to execute E2E tests."
