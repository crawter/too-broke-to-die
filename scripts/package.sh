#!/bin/sh
set -eu

case ${1-} in
    -h|--help)
        printf '%s\n' 'Usage: sh scripts/package.sh [--mode release|development-proxy] [--output DIR] [--root DIR]' \
            'Build an archive offline. Defaults to dist/ and release mode unless PACKAGE_MODE is set.'
        exit 0 ;;
esac

cd "$(dirname "$0")/.."
# Go owns verification, file selection, licence acquisition and deterministic tar headers.
# The packaging command never downloads modules or generates the manifest.
export GOPROXY=off GOSUMDB=off GOTOOLCHAIN=local
exec go run -mod=readonly ./cmd/tbtdpackage "$@"
