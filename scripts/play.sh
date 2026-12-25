#!/bin/sh
# Build beside content/ so the desktop game can find its assets.
set -eu

case ${1-} in
    -h|--help)
        printf '%s\n' 'Usage: sh scripts/play.sh [-windowed] [-diagnostics] [-reset-settings] [-asset-mode release|development-proxy]' \
            'Build and play on the current desktop using your normal profile. See cmd/README.md for the flags.'
        exit 0 ;;
esac
cd "$(dirname "$0")/.."
CGO_ENABLED=1 go build -mod=readonly -o ./the-last-receipt ./cmd/tbtd
exec ./the-last-receipt "$@"
