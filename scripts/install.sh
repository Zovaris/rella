#!/bin/bash
set -euo pipefail

cd "$(dirname "$0")/.."
mkdir -p "$HOME/.local/bin" "$HOME/Library/Logs"
go build -o "$HOME/.local/bin/rella" ./cmd/rella
"$HOME/.local/bin/rella" install "$@"
