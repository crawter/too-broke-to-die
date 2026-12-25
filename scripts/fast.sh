#!/bin/sh
# Format the checkout, prepare pinned fonts, and run the source and startup checks.
# HexForge runs this after each change and retains the generated files.
set -eu

cd "$(dirname "$0")/.."
export CGO_ENABLED=1
export RECEIPT_WRITE_LAYOUT_SNAPSHOTS=1

go mod tidy
gofmt -l -w .
# An empty content/fonts/FETCH asks for the pinned Noto Sans bundle.
if [ -f content/fonts/FETCH ] && [ ! -f content/fonts/provenance.json ]; then
	go run ./cmd/tbtdaudio fonts
fi
go run ./cmd/tbtdcontent generate
bash scripts/check-changes.sh
exec sh scripts/start.sh
