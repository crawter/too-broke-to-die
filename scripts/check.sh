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
# Manifest verification finishes before either test group starts. The render
# tests may create missing layout fixtures when the check enables generation.
levels=false
test_timeout=45m
focused=false
if [ "$#" -eq 0 ]; then
    levels=true
    packages=$(go list ./...)
    set -f
    set -- $packages
else
    # Emit test starts and time out inside the focused gate so a stall
    # leaves test names and goroutine stacks instead of a silent kill.
    test_timeout=16m
    focused=true
fi
for package in "$@"; do
    shift
    case "$package" in
        */internal/tbtd/levels) levels=true ;;
        *) set -- "$@" "$package" ;;
    esac
done
if [ "$#" -eq 0 ]; then
    printf '%s\n' 'No packages found for race tests.' >&2
    exit 1
fi

# The levels package plays its routes on one goroutine without the race detector.
levels_pid=
if "$levels"; then
    if "$focused"; then
        go test -json -timeout "$test_timeout" ./internal/tbtd/levels &
    else
        go test -timeout "$test_timeout" ./internal/tbtd/levels &
    fi
    levels_pid=$!
fi
race_status=0
# A cached successful test cannot recreate a deleted fixture.
if [ "${RECEIPT_WRITE_LAYOUT_SNAPSHOTS:-}" = 1 ]; then
    set -- -count=1 "$@"
fi
if "$focused"; then
    go test -json -race -timeout "$test_timeout" "$@" || race_status=$?
else
    go test -race -timeout "$test_timeout" "$@" || race_status=$?
fi
if [ -n "$levels_pid" ]; then
    wait "$levels_pid" || exit "$?"
fi
[ "$race_status" -eq 0 ] || exit "$race_status"
printf '%s\n' 'Display-free Linux source checks, including race tests, passed; final media and manual qualification are not implied.'
