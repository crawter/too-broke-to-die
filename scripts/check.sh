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
# Each package is tested once, under the race detector where it has something to
# look for. levels plays its routes on one goroutine, and under the detector that
# outlasts any sensible limit.
go test -timeout 45m ./internal/tbtd/levels
go list ./... | grep -v '/internal/tbtd/levels$' | xargs go test -race -timeout 45m
printf '%s\n' 'Display-free Linux source checks, including race tests, passed; final media and manual qualification are not implied.'
