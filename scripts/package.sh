#!/bin/sh
set -eu

cd "$(dirname "$0")/.."
# Go owns verification, file selection, licence acquisition and deterministic tar headers.
# The packaging command never downloads modules or generates the manifest.
export GOPROXY=off GOSUMDB=off GOTOOLCHAIN=local
exec go run -mod=readonly ./cmd/tbtdpackage "$@"
