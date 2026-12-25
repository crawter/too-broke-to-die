#!/bin/sh
# Prerequisites, including golangci-lint on PATH: docs/verification.md#check-prerequisites
set -eu

cd "$(dirname "$0")/.."
case ${1-} in
    -h|--help)
        printf '%s\n' 'Usage: sh scripts/check.sh [PACKAGE ...]' \
            'Verify the existing manifest, lint, vet and build. Run all packages or the supplied Go packages and patterns.'
        exit 0 ;;
esac
for package in "$@"; do
    case "$package" in
        -*|'') printf '%s\n' 'Usage: sh scripts/check.sh [PACKAGE ...]' >&2; exit 2 ;;
    esac
done
export CGO_ENABLED=1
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
# Manifest verification finishes before either test group starts. The render
# tests may create missing layout fixtures when the check enables generation.
levels=false
full=false
if [ "$#" -eq 0 ] || { [ "$#" -eq 1 ] && [ "$1" = ./... ]; }; then
    full=true
    test_timeout=45m
    set -- ./...
else
    # Leave room for native test teardown under race instrumentation, while
    # reserving time in the focused gate for manifest verification and smoke.
    test_timeout=22m
fi
# Resolve patterns and relative paths before separating the long-running routes.
# Preserve go list's exit status and never replace a mistyped path with a real one.
levels_package=$(go list -find ./internal/tbtd/levels)
packages=$(go list "$@")
set -f
set --
for package in $packages; do
    case "$package" in
        "$levels_package") levels=true ;;
        *) set -- "$@" "$package" ;;
    esac
done
if "$full" && { ! "$levels" || [ "$#" -eq 0 ]; }; then
    printf '%s\n' 'Full checks require both levels and race test packages.' >&2
    exit 1
fi
if [ "$#" -eq 0 ]; then
    if "$levels"; then
        exec go test -timeout "$test_timeout" ./internal/tbtd/levels
    fi
    printf '%s\n' 'No packages found for tests.' >&2
    exit 1
fi

# The levels package plays its routes on one goroutine without the race detector.
levels_pid=
if "$levels"; then
    go test -timeout "$test_timeout" ./internal/tbtd/levels &
    levels_pid=$!
fi
race_status=0
# A cached successful test cannot recreate a deleted fixture.
if [ "${RECEIPT_WRITE_LAYOUT_SNAPSHOTS:-}" = 1 ]; then
    set -- -count=1 "$@"
fi
go test -race -timeout "$test_timeout" "$@" || race_status=$?
if [ -n "$levels_pid" ]; then
    wait "$levels_pid" || exit "$?"
fi
[ "$race_status" -eq 0 ] || exit "$race_status"
printf '%s\n' 'Display-free Linux source checks, including race tests, passed; final media and manual qualification are not implied.'
