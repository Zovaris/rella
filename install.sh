#!/usr/bin/env bash
set -euo pipefail

# Install the latest rella binary from GitHub releases.
# Usage: curl -fsSL https://raw.githubusercontent.com/Zovaris/rella/main/install.sh | sh

REPO="Zovaris/rella"
BINARY="rella"
INSTALL_DIR="${INSTALL_DIR:-$HOME/.local/bin}"
VERSION="${RELLA_VERSION:-latest}"

case "$(uname -s)" in
    Darwin*) OS="macos" ;;
    Linux*)  OS="linux" ;;
    CYGWIN*|MINGW*|MSYS*) OS="windows" ;;
    *) echo "rella: unsupported operating system: $(uname -s)" >&2; exit 1 ;;
esac

case "$(uname -m)" in
    x86_64|amd64) ARCH="x64" ;;
    arm64|aarch64) ARCH="arm64" ;;
    *) echo "rella: unsupported architecture: $(uname -m)" >&2; exit 1 ;;
esac

if [ "$OS" = "windows" ]; then
    EXT=".exe"
else
    EXT=""
fi

ASSET="${BINARY}-${OS}-${ARCH}${EXT}"
BASE="https://github.com/${REPO}/releases/${VERSION}/download"
TMPDIR="$(mktemp -d)"
trap 'rm -rf "$TMPDIR"' EXIT

echo "Downloading ${ASSET}..."
curl -fsSL "${BASE}/${ASSET}" -o "${TMPDIR}/${ASSET}"
curl -fsSL "${BASE}/SHA256SUMS" -o "${TMPDIR}/SHA256SUMS"

if command -v shasum >/dev/null 2>&1; then
    ACTUAL="$(shasum -a 256 "${TMPDIR}/${ASSET}" | awk '{print $1}')"
else
    ACTUAL="$(sha256sum "${TMPDIR}/${ASSET}" | awk '{print $1}')"
fi
EXPECTED="$(awk -v name="$ASSET" '$2 == name { print $1 }' "${TMPDIR}/SHA256SUMS")"
if [ -z "$EXPECTED" ] || [ "$ACTUAL" != "$EXPECTED" ]; then
    echo "rella: checksum mismatch for ${ASSET}" >&2
    exit 1
fi
echo "Checksum verified."

chmod +x "${TMPDIR}/${ASSET}"
mkdir -p "$INSTALL_DIR"
mv "${TMPDIR}/${ASSET}" "${INSTALL_DIR}/${BINARY}${EXT}"

if [ "$OS" = "macos" ]; then
    xattr -d com.apple.quarantine "${INSTALL_DIR}/${BINARY}${EXT}" 2>/dev/null || true
fi

echo "Installed ${BINARY}${EXT} to ${INSTALL_DIR}/${BINARY}${EXT}"
echo "Next: rella configure, then rella install to schedule it."
