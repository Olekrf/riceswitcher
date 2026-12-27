#!/bin/sh
set -eu

REPO="Olekrf/riceswitcher"
BIN_DIR="${HOME}/.local/bin"
BIN_PATH="${BIN_DIR}/riceswitcher"

case "$(uname -m)" in
    x86_64)        ARCH="amd64" ;;
    aarch64|arm64) ARCH="arm64" ;;
    *) echo "Unsupported architecture: $(uname -m)" >&2; exit 1 ;;
esac

BASE_URL="https://github.com/${REPO}/releases/latest/download"

mkdir -p "$BIN_DIR"
if ! curl -fsSL "${BASE_URL}/riceswitcher-linux-${ARCH}" -o "$BIN_PATH"; then
    curl -fsSL "${BASE_URL}/rice-linux-${ARCH}" -o "$BIN_PATH"
fi
chmod +x "$BIN_PATH"

echo "Installed riceswitcher (${ARCH}) to ${BIN_PATH}"
case ":$PATH:" in
    *":${BIN_DIR}:"*) ;;
    *) echo "Warning: ${BIN_DIR} is not in your PATH" ;;
esac
