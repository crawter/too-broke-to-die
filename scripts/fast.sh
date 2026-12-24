#!/bin/sh
# Compile-level check of a change: format, manifest, build, lint. Runs no tests.
# HexForge runs it after every pass of a writer and commits what it changes.
set -eu

cd "$(dirname "$0")/.."
export CGO_ENABLED=1

go mod tidy
gofmt -l -w .
# An empty content/fonts/FETCH asks for the pinned Noto Sans bundle.
if [ -f content/fonts/FETCH ] && [ ! -f content/fonts/provenance.json ]; then
	go run ./cmd/tbtdaudio fonts
fi
go run ./cmd/tbtdcontent generate
go build ./...
exec golangci-lint run ./...
