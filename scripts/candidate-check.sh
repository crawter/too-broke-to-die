#!/bin/sh
# Give each check the same committed inputs, even when another check writes files.
set -eu

usage() {
    printf '%s\n' 'Usage: sh scripts/candidate-check.sh COMMAND [ARG ...]' \
        'Run COMMAND in a disposable worktree at HEAD and report any changes it leaves.'
}

case ${1-} in
    -h|--help) usage; exit 0 ;;
esac
[ "$#" -gt 0 ] || { usage >&2; exit 2; }

cd "$(dirname "$0")/.."
root=$(pwd -P)
scratch=$(mktemp -d)
worktree=$scratch/candidate
registered=0
cleanup() {
    status=$?
    trap - EXIT
    if [ "$registered" = 1 ]; then
        git -C "$root" worktree remove --force "$worktree" || status=1
    fi
    rmdir -- "$scratch" || status=1
    exit "$status"
}
trap cleanup EXIT
trap 'exit 1' HUP INT TERM
git worktree add --quiet --detach "$worktree" HEAD
registered=1
cd "$worktree"
status=0
"$@" || status=$?
changes=$(git status --porcelain) || exit 1
if [ -n "$changes" ]; then
    printf 'Candidate check left changes in its disposable checkout:\n%s\n' "$changes" >&2
    [ "$status" -ne 0 ] || status=1
fi
exit "$status"
