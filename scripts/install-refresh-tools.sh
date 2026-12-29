#!/usr/bin/env bash
# Installs what a refresh leg runs, the same way on every CI: the Claude Code
# CLI and refresh-docs built from this checkout. It is the one place the CLI's
# version range is set. Usage:
#
#   scripts/install-refresh-tools.sh <bin-directory>
#
# refresh-docs lands in <bin-directory>, which the caller adds to PATH in its
# own CI's dialect; npm installs the CLI globally.
set -euo pipefail

bin_directory="${1:?usage: install-refresh-tools.sh <bin-directory>}"
repository_root="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"

# /checkup prompt-audit arrived in 2.1.283. The range stays open so new
# releases keep reaching the refresh, which is why the Node.js major the CI
# installs has to keep up with the CLI's own engines floor.
claude_code_range='>=2.1.283'

mkdir -p -- "${bin_directory}"

npm install -g "@anthropic-ai/claude-code@${claude_code_range}"

(cd -- "${repository_root}" && go build -o "${bin_directory}/refresh-docs" ./cmd/refresh-docs)
