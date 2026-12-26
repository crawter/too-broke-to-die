#!/bin/sh
# Run in a clean candidate checkout. Logs belong to the CI job, not the tree.
set -eu

usage() {
    printf '%s\n' 'Usage: sh scripts/regeneration-evidence.sh MODE' \
        '  fonts [BASE]       Acquire and verify the pinned Noto Sans bundle.' \
        '  replace-snapshot  Require full.sh to replace a deleted layout.' \
        '  reject-snapshot   Require full.sh to reject an altered layout without overwriting it.' \
        '  direct-snapshot   Require renderer tests to replace a deleted layout.'
}

case ${1-} in
    -h|--help) usage; exit 0 ;;
esac

cd "$(dirname "$0")/.."

fail() {
    printf '%s\n' "$*" >&2
    exit 1
}

prepare() {
    for file do
        git ls-files --error-unmatch -- "$file" >/dev/null
        [ -f "$file" ] || fail "Missing committed evidence input: $file"
    done
    git diff --quiet HEAD -- "$@" || fail 'Evidence inputs differ from HEAD.'
}

restore() {
    status=$1
    shift
    trap - EXIT
    git restore --source=HEAD --worktree -- "$@" || status=1
    if [ -n "${scratch:-}" ]; then
        rm -rf -- "$scratch" || status=1
    fi
    exit "$status"
}

compare_committed() {
    git show "HEAD:$1" > "$scratch/committed" || return 1
    cmp -s -- "$scratch/committed" "$1"
}

case ${1-} in
    fonts)
        base=${2:-HEAD}
        set -- content/fonts/NotoSans-Regular.ttf content/fonts/NotoSans-Bold.ttf \
            content/fonts/OFL.txt content/fonts/provenance.json
        prepare "$@"
        marker=content/fonts/FETCH
        git ls-files --error-unmatch -- "$marker" >/dev/null
        [ -f "$marker" ] && [ ! -s "$marker" ] || fail 'Missing or nonempty font fetch marker.'
        scratch=$(mktemp -d)
        trap 'restore "$?" "$@"' EXIT
        trap 'exit 1' HUP INT TERM
        rm -- "$@"
        for file do
            [ ! -e "$file" ] || fail "Could not empty font bundle: $file"
        done
        printf '%s\n' 'Noto bundle empty; FETCH retained. Running scripts/fast.sh.'
        fast_status=0
        sh scripts/fast.sh --base "$base" || fast_status=$?
        for file do
            if [ ! -s "$file" ]; then
                printf 'Missing acquired font artifact: %s\n' "$file" >&2
                [ "$fast_status" -eq 0 ] || fail "Font acquisition did not complete (fast script exit $fast_status)."
                exit 1
            fi
        done
        printf '%s\n' 'All four acquired Noto artifacts are present.'
        go run ./cmd/tbtdaudio verify-fonts || fail 'Acquired Noto bundle failed pin verification.'
        printf '%s\n' 'Acquired Noto bundle passed pin verification.'
        for file do
            compare_committed "$file" || fail "Acquired font bytes differ from HEAD: $file"
            printf 'Matches committed bytes: %s\n' "$file"
        done
        [ "$fast_status" -eq 0 ] || fail "Fast script failed after creating the font bundle (exit $fast_status)."
        ;;
    replace-snapshot)
        set -- internal/tbtd/desktop/render/testdata/layout/levels/brass-stairs.txt
        prepare "$@"
        scratch=$(mktemp -d)
        trap 'restore "$?" "$@"' EXIT
        trap 'exit 1' HUP INT TERM
        printf '%s\n' 'intentionally outdated layout' > "$1"
        rm -- "$1"
        [ ! -e "$1" ] || fail "Could not remove stale snapshot: $1"
        printf 'Outdated snapshot %s is absent. Running scripts/full.sh.\n' "$1"
        sh scripts/full.sh || fail 'Full script failed with a missing snapshot.'
        [ -s "$1" ] || fail "Full script did not replace snapshot: $1"
        compare_committed "$1" || fail "Replacement snapshot differs from HEAD: $1"
        printf 'Full script replaced snapshot with committed bytes: %s\n' "$1"
        ;;
    reject-snapshot)
        fixture=levels/pier-nine.txt
        set -- "internal/tbtd/desktop/render/testdata/layout/$fixture"
        prepare "$@"
        scratch=$(mktemp -d)
        trap 'restore "$?" "$@"' EXIT
        trap 'exit 1' HUP INT TERM
        printf '%s\n' 'intentionally outdated layout' | cat - "$1" > "$scratch/stale"
        cp -- "$scratch/stale" "$1"
        printf 'Altered tracked snapshot %s. Running scripts/full.sh.\n' "$1"
        full_status=0
        sh scripts/full.sh > "$scratch/output" 2>&1 || full_status=$?
        cat -- "$scratch/output"
        cmp -s -- "$scratch/stale" "$1" || fail "Full script changed the altered snapshot: $1"
        printf 'Altered snapshot remained byte-for-byte unchanged: %s\n' "$1"
        [ "$full_status" -ne 0 ] || fail 'Full script accepted the altered snapshot.'
        # Require the targeted diagnostic and only its failing test tree and
        # package. Go also prints a bare FAIL for the failed test command.
        if [ "$full_status" -ne 1 ] || ! awk -v fixture="$fixture" '
            index($0, "layout snapshot changed: " fixture ":1") { comparison++ }
            $1 == "want:" && $2 == "intentionally" && $3 == "outdated" && $4 == "layout" { stale++ }
            $1 == "---" && $2 == "FAIL:" {
                if ($3 == "TestDrawnLayoutSnapshots") {
                    parent++
                } else if ($3 == "TestDrawnLayoutSnapshots/levels") {
                    levels++
                } else if ($3 == "TestDrawnLayoutSnapshots/levels/pier-nine") {
                    level++
                } else {
                    unexpected++
                }
            }
            /^(panic:|fatal error:|WARNING: DATA RACE)/ { unexpected++ }
            $1 == "FAIL" && NF > 1 {
                if ($2 ~ /\/internal\/tbtd\/desktop\/render$/) render++
                else unexpected++
            }
            END { exit !(comparison == 1 && stale == 1 && parent == 1 && levels == 1 && level == 1 && render == 1 && !unexpected) }
        ' "$scratch/output"; then
            fail "Full script failed for a reason other than solely the expected snapshot comparison (exit $full_status)."
        fi
        printf 'Full script rejected the altered snapshot by comparison: %s\n' "$1"
        ;;
    direct-snapshot)
        set -- internal/tbtd/desktop/render/testdata/layout/levels/brass-stairs.txt
        prepare "$@"
        scratch=$(mktemp -d)
        trap 'restore "$?" "$@"' EXIT
        trap 'exit 1' HUP INT TERM
        rm -- "$1"
        go test -race -count=1 -timeout 22m ./internal/tbtd/desktop/render
        compare_committed "$1" || fail "Direct renderer tests did not restore committed snapshot bytes: $1"
        ;;
    *) usage >&2; exit 1 ;;
esac
