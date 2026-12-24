#!/bin/bash
# Select testable Go packages from the current index and worktree.
set -eu

cd "$(dirname "$0")/.."
root=$(pwd -P)
paths=$(mktemp)
trap 'rm -f -- "$paths"' EXIT

# Read index and worktree diffs separately: an unstaged change can undo a staged
# change. Treat renames as deletions and additions so both packages qualify.
git diff --cached --no-renames --name-only -z -- '*.go' > "$paths"
git diff --no-renames --name-only -z -- '*.go' >> "$paths"
git ls-files --others --exclude-standard -z -- '*.go' >> "$paths"

packages=(./cmd/tbtdcontent ./internal/tbtd/content ./docs/the-last-receipt ./internal/tbtd/desktop/render)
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
