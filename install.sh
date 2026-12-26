#!/bin/sh
set -eu

REPO="Olekrf/riceswitcher"
BIN_DIR="${HOME}/.local/bin"

case "$(uname -m)" in
    x86_64)        ARCH="amd64" ;;
    aarch64|arm64) ARCH="arm64" ;;
    *) echo "Unsupported architecture: $(uname -m)" >&2; exit 1 ;;
esac

URL="https://github.com/${REPO}/releases/latest/download/rice-linux-${ARCH}"

mkdir -p "$BIN_DIR"
curl -fsSL "$URL" -o "${BIN_DIR}/rice"
chmod +x "${BIN_DIR}/rice"

echo "Installed rice (${ARCH}) to ${BIN_DIR}/rice"
case ":$PATH:" in
    *":${BIN_DIR}:"*) ;;
    *) echo "Warning: ${BIN_DIR} is not in your PATH" ;;
esac