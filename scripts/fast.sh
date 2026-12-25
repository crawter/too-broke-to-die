#!/bin/sh
# Format the checkout, prepare pinned fonts, and run the source and startup checks.
# HexForge runs this after each change and retains the generated files.
set -eu

cd "$(dirname "$0")/.."
case ${1-} in
    -h|--help)
        printf '%s\n' 'Usage: sh scripts/fast.sh [--base REV]' \
            'Format, generate, check selected packages, then test desktop startup and replay.' \
            'Include Go changes since the common ancestor of REV and HEAD as well as local edits.'
        exit 0 ;;
esac
if [ "$#" -ne 0 ]; then
    if [ "$#" -ne 2 ] || [ "$1" != --base ]; then
        printf '%s\n' 'Usage: sh scripts/fast.sh [--base REV]' >&2
        exit 2
    fi
    # Resolve before any command can rewrite files. Never silently narrow the suite.
    revision=$(git rev-parse --verify --end-of-options "$2^{commit}")
    base=$(git merge-base "$revision" HEAD) || {
        printf '%s\n' 'fast.sh: no common ancestor with HEAD. Check the revision and checkout depth.' >&2
        exit 1
    }
    set -- "$base"
fi

export CGO_ENABLED=1
export RECEIPT_WRITE_LAYOUT_SNAPSHOTS=1

go mod tidy
gofmt -l -w .
# An empty content/fonts/FETCH asks for the pinned Noto Sans bundle.
if [ -f content/fonts/FETCH ] && [ ! -f content/fonts/provenance.json ]; then
	go run ./cmd/tbtdaudio fonts
fi
go run ./cmd/tbtdcontent generate
bash scripts/check-changes.sh "$@"
exec sh scripts/start.sh
