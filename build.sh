#!/usr/bin/env bash
# Builds every plugin into dist/ (see tools/dist). Needs Go 1.24 or newer.
set -euo pipefail
cd "$(dirname "$0")"
go test ./...
go run ./tools/dist
