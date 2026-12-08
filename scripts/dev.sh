#!/usr/bin/env sh
# Launcher for the Nucleus dev tool (tools/dev) on macOS and Linux. The same
# commands run on Windows through scripts/dev.ps1. Needs only Go.
#
#   scripts/dev.sh check
#   scripts/dev.sh help
set -eu
cd "$(dirname "$0")/.."
GOTOOLCHAIN=auto exec go run ./tools/dev "$@"
