#!/bin/bash
# Select testable Go packages from the optional commit range, index and worktree.
set -eu

cd "$(dirname "$0")/.."
root=$(pwd -P)
if [[ $# -eq 1 && ( $1 == --help || $1 == -h ) ]]; then
    printf '%s\n' 'Usage: bash scripts/check-changes.sh [BASE_COMMIT]' \
        'Check local and optional BASE_COMMIT..HEAD Go and script changes against the existing manifest.'
    exit 0
fi
if [[ $# -gt 1 || ${1-} == -* ]]; then
    printf '%s\n' 'Usage: bash scripts/check-changes.sh [BASE_COMMIT]' >&2
    exit 2
fi
export CGO_ENABLED=1
paths=$(mktemp)
trap 'rm -f -- "$paths"' EXIT

# Read index and worktree diffs separately: an unstaged change can undo a staged
# change. Treat renames as deletions and additions so both packages qualify.
if [[ $# -eq 1 ]]; then
    git diff --no-renames --name-only -z "$1" HEAD -- '*.go' 'scripts/*.sh' > "$paths"
fi
git diff --cached --no-renames --name-only -z -- '*.go' 'scripts/*.sh' >> "$paths"
git diff --no-renames --name-only -z -- '*.go' 'scripts/*.sh' >> "$paths"
git ls-files --others --exclude-standard -z -- '*.go' 'scripts/*.sh' >> "$paths"

# Exercise the verification contract even on content-only changes.
packages=(./cmd/tbtdcontent ./internal/tbtd/content ./docs/the-last-receipt ./internal/tbtd/desktop/render ./internal/tbtd/qualification ./internal/tbtd/audiogen)
declare -A changed=()
while IFS= read -r -d '' path; do
    dir=.
    if [[ "$path" == */* ]]; then
        dir="./${path%/*}"
    fi
    changed["$dir"]=1
done < "$paths"
for package in "${packages[@]}"; do
    changed["$package"]=""
done

# Intersect with the Go package inventory. A deletion can leave no package,
# and .go files inside testdata aren't packages of this module.
if [[ -s "$paths" ]]; then
    directories=$(go list -f '{{.Dir}}' ./...)
    while IFS= read -r directory; do
        case "$directory" in
            "$root") package=. ;;
            "$root"/*) package="./${directory#"$root/"}" ;;
            *) continue ;;
        esac
        if [[ -n "${changed[$package]:-}" ]]; then
            packages+=("$package")
        fi
    done <<< "$directories"
fi

sh scripts/check.sh "${packages[@]}"
