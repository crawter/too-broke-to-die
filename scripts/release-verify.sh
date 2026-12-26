#!/bin/sh
# Explicit release maintenance; qualification and ordinary tests never generate content.
set -u
umask 077

case ${1-} in
    -h|--help)
        printf '%s\n' 'Usage: sh scripts/release-verify.sh --output EXISTING_EXTERNAL_DIRECTORY' \
            'Collect release evidence and command logs in a fresh directory outside the checkout.'
        exit 0 ;;
esac
if [ "$#" -ne 2 ] || [ "$1" != '--output' ]; then
    printf '%s\n' 'Usage: sh scripts/release-verify.sh --output EXISTING_EXTERNAL_DIRECTORY' >&2
    exit 2
fi
root=$(CDPATH= cd "$(dirname "$0")/.." && pwd -P) || exit 1
parent=$(CDPATH= cd "$2" && pwd -P) || exit 1
case "$parent/" in
    "$root/"*) printf '%s\n' 'Release evidence must be outside the checkout.' >&2; exit 2 ;;
esac
cd "$root" || exit 1
artifacts=$(mktemp -d "$parent/receipt-release-XXXXXX") || exit 1
printf 'Release evidence: %s\n' "$artifacts"
failed=0
last_exit=0
snapshot_ready=0

# A pending status survives an interrupted run without inventing an exit code.
for label in revision source-status source-diff source-untracked tidy generate snapshot inventory proxy-verify proxy-read-only release-verify release-read-only format lint vet build tests race source-check qualification package final-read-only final-status final-diff; do
    printf '%s\n' UNEXECUTED > "$artifacts/$label.status" || exit 1
done

run() {
    label=$1
    shift
    printf '%s\000' "$@" > "$artifacts/$label.argv" || exit 1
    if ! command -v "$1" >/dev/null 2>&1; then
        failed=1
        last_exit=127
        printf 'Executable unavailable: %s\n' "$1" > "$artifacts/$label.log" || exit 1
        printf '%s: unexecuted (executable unavailable)\n' "$label"
        return
    fi
    date -u '+%Y-%m-%dT%H:%M:%SZ' > "$artifacts/$label.started" || exit 1
    printf '%s\n' RUNNING > "$artifacts/$label.status" || exit 1
    "$@" > "$artifacts/$label.log" 2>&1
    last_exit=$?
    printf '%s\n' "$last_exit" > "$artifacts/$label.exit" || exit 1
    date -u '+%Y-%m-%dT%H:%M:%SZ' > "$artifacts/$label.finished" || exit 1
    if [ "$last_exit" -eq 0 ]; then
        printf '%s\n' PASS > "$artifacts/$label.status" || exit 1
    else
        failed=1
        printf '%s\n' FAIL > "$artifacts/$label.status" || exit 1
    fi
    printf '%s: exit %s\n' "$label" "$last_exit"
}

run revision git rev-parse HEAD
run source-status git status --porcelain=v1
run source-diff git diff --binary HEAD
run source-untracked git ls-files --others --exclude-standard
run tidy go mod tidy

# This is the only generation invocation. Never regenerate after a failed check.
run generate go run ./cmd/tbtdcontent generate
if [ "$last_exit" -eq 0 ]; then
    run snapshot cp content/manifest.json "$artifacts/manifest.generated.json"
    if [ "$last_exit" -eq 0 ]; then snapshot_ready=1; fi
fi
if [ "$snapshot_ready" -eq 1 ]; then
    run inventory sha256sum content/manifest.json "$artifacts/manifest.generated.json"
fi
run proxy-verify go run ./cmd/tbtdcontent verify -mode development-proxy
if [ "$snapshot_ready" -eq 1 ]; then
    run proxy-read-only cmp "$artifacts/manifest.generated.json" content/manifest.json
fi
run release-verify go run ./cmd/tbtdcontent verify
if [ "$snapshot_ready" -eq 1 ]; then
    run release-read-only cmp "$artifacts/manifest.generated.json" content/manifest.json
fi

# Each original check has its own result even if the aggregate script stops early.
run format sh -c 'unformatted=$(find . -name "*.go" -type f -exec gofmt -l {} +) || exit; if [ -n "$unformatted" ]; then printf "%s\n" "$unformatted"; exit 1; fi'
run lint golangci-lint run ./...
run vet go vet ./...
run build go build ./...
run tests go test -json -count=1 ./...
run race go test -race -json -count=1 ./...
run source-check sh scripts/check.sh
run qualification sh scripts/qualify.sh --mode development-proxy --output "$artifacts"
run package sh scripts/package.sh --mode development-proxy --output "$artifacts/development-package"
if [ "$snapshot_ready" -eq 1 ]; then
    run final-read-only cmp "$artifacts/manifest.generated.json" content/manifest.json
fi
run final-status git status --porcelain=v1
run final-diff git diff --binary HEAD

printf '%s\n' 'Command exits are not human approval, display execution, performance or final-media acceptance.'
printf '%s\n' 'Inspect tests.log, race.log and qualification JSON events for skips; skipped procedures remain unexecuted.'
printf '%s\n' 'Retain this directory together with the exact candidate source, including untracked files.'
exit "$failed"
