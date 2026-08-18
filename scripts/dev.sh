#!/usr/bin/env bash
# Convenience dev runner. Boots the API with verbose logs.
set -euo pipefail
cd "$(dirname "$0")/.."
exec go run ./cmd/api
