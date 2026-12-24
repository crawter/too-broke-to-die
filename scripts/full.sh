#!/bin/sh
# Full check of a finished task: manifest, format, lint, build and every test.
# HexForge runs it once the branches of a task are merged. Each branch brought its
# own manifest, so it is generated again first.
set -eu

cd "$(dirname "$0")/.."
export CGO_ENABLED=1

go run ./cmd/tbtdcontent generate
exec sh scripts/check.sh
