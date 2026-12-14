#!/bin/sh
set -eu

cd "$(dirname "$0")/.."
mode=${1:-}
case "$mode" in
    dev-proxy|release) ;;
    *) printf '%s\n' 'Usage: scripts/check.sh dev-proxy|release' >&2; exit 2 ;;
esac
if [ "$#" -ne 1 ]; then
    printf '%s\n' 'Usage: scripts/check.sh dev-proxy|release' >&2
    exit 2
fi
go mod tidy -diff
go run ./cmd/tbtdcontent verify -mode "$mode"
unformatted=$(find . -name '*.go' -type f -exec gofmt -l {} +)
if [ -n "$unformatted" ]; then
    printf 'Go files require gofmt:\n%s\n' "$unformatted" >&2
    exit 1
fi
go vet ./...
go build ./...
go test ./...
go test -race ./...
printf '%s\n' 'Display-free Linux source checks, including race tests, passed; final media and manual qualification are not implied.'
