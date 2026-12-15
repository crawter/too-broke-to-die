#!/bin/sh
# Prerequisites, including golangci-lint on PATH: docs/verification.md#check-prerequisites
set -eu

cd "$(dirname "$0")/.."
go mod tidy
unformatted=$(find . -name '*.go' -type f -exec gofmt -l {} +)
if [ -n "$unformatted" ]; then
    printf 'Go files require gofmt:\n%s\n' "$unformatted" >&2
    exit 1
fi
golangci-lint run ./...
printf '%s\n' 'Full lint passed.'
go run ./cmd/tbtdcontent verify -mode development-proxy
printf '%s\n' 'Manifest verified read-only; final media and rights acceptance are not implied.'
go vet ./...
go build ./...
go test ./...
go test -race ./...
printf '%s\n' 'Display-free Linux source checks, including race tests, passed; final media and manual qualification are not implied.'
