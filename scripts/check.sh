#!/bin/sh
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
manifest_copy=$(mktemp)
trap 'rm -f "$manifest_copy"' 0
go run ./cmd/tbtdcontent
cp content/manifest.json "$manifest_copy"
go run ./cmd/tbtdcontent
cmp "$manifest_copy" content/manifest.json
printf '%s\n' 'Manifest regenerated; the second generation is byte-for-byte identical.'
go vet ./...
go build ./...
go test ./...
go test -race ./...
printf '%s\n' 'Display-free Linux source checks, including race tests, passed; final media and manual qualification are not implied.'
