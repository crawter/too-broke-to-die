#!/bin/sh
# Regenerate the manifest, then check formatting, lint, build and every test.
# Run after branches merge; the fast check runs a focused suite.
set -eu

cd "$(dirname "$0")/.."
export CGO_ENABLED=1
export RECEIPT_WRITE_LAYOUT_SNAPSHOTS=1

go run ./cmd/tbtdcontent generate
exec sh scripts/check.sh
