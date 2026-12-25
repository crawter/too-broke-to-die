#!/bin/sh
# Regenerate the manifest, then check formatting, lint, build and every test.
# Run after branches merge; the fast check runs a focused suite.
set -eu

if [ "$#" -ne 0 ]; then
    case "$1" in
        -h|--help) printf '%s\n' 'Usage: sh scripts/full.sh' 'Regenerate content and run all source checks, including tests. Does not launch the game.'; exit 0 ;;
        *) printf '%s\n' 'Usage: sh scripts/full.sh' >&2; exit 2 ;;
    esac
fi

cd "$(dirname "$0")/.."
export CGO_ENABLED=1
export RECEIPT_WRITE_LAYOUT_SNAPSHOTS=1

go run ./cmd/tbtdcontent generate
exec sh scripts/check.sh
