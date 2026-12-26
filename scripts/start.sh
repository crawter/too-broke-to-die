#!/bin/sh
# Smoke test: build the game, start a fresh campaign on a virtual display,
# let it draw gameplay frames, and stop it with SIGTERM.
# Needs Xvfb (xvfb) and software OpenGL (libgl1-mesa-dri).
set -eu

if [ "$#" -ne 0 ]; then
    case "$1" in
        -h|--help) printf '%s\n' 'Usage: sh scripts/start.sh' 'Test startup, saving and the campaign on a private Xvfb display. Use sh scripts/play.sh to play.'; exit 0 ;;
        *) printf '%s\n' 'Usage: sh scripts/start.sh' >&2; exit 2 ;;
    esac
fi

seconds=10
display_start_timeout=15
display_stop_timeout=5
cd "$(dirname "$0")/.."
export CGO_ENABLED=1 LIBGL_ALWAYS_SOFTWARE=1

tmp=$(mktemp -d)
xvfb=
game=

cleanup() {
	status=$?
	trap '' HUP INT TERM
	if [ -n "$game" ]; then
		# The game runs under timeout, which owns its signal escalation.
		kill "$game" 2>/dev/null || :
		wait "$game" 2>/dev/null || :
	fi
	if [ -n "$xvfb" ]; then
		# Let the display remove its sockets normally, but never let a stuck
		# driver or server reset hold the gate open after the tests finish.
		kill "$xvfb" 2>/dev/null || :
		remaining=$display_stop_timeout
		while [ "$remaining" -gt 0 ] && kill -0 "$xvfb" 2>/dev/null; do
			sleep 1
			remaining=$((remaining - 1))
		done
		if kill -KILL "$xvfb" 2>/dev/null; then
			printf '%s\n' 'start.sh: forced the private display to stop' >&2
		fi
		wait "$xvfb" 2>/dev/null || :
	fi
	rm -rf "$tmp"
	if [ "$status" -eq 0 ]; then
		printf '%s\n' 'Startup checks and cleanup completed.'
	fi
	exit "$status"
}
trap cleanup EXIT
trap 'exit 129' HUP
trap 'exit 130' INT
trap 'exit 143' TERM

die() {
	printf 'start.sh: %s\n' "$1" >&2
	[ ! -s "$2" ] || tail -n 40 "$2" >&2
	exit 1
}

# The game reads content/ beside its own executable and refuses symlinks.
go build -o "$tmp/tbtd" ./cmd/tbtd
"${CC:-cc}" -std=c11 -Wall -Wextra -Werror scripts/testdata/confirm_game.c -o "$tmp/confirm-game" -lX11
cp -R content "$tmp/"

# Xvfb picks a free display and writes its number once it accepts clients.
# Bound both opening the readiness FIFO and waiting for the number.
mkfifo "$tmp/display"
Xvfb -displayfd 3 -screen 0 1280x720x24 -nolisten tcp \
	3>"$tmp/display" >"$tmp/xvfb.log" 2>&1 &
xvfb=$!
display=$(timeout --kill-after=2 "$display_start_timeout" sh -c 'IFS= read -r display <"$1" && printf "%s\n" "$display"' sh "$tmp/display") ||
	die 'no virtual display' "$tmp/xvfb.log"

# timeout bounds the whole run and passes our SIGTERM on. In the foreground it sends
# one: a second makes the game quit at once, with an error.
DISPLAY=:$display XDG_DATA_HOME=$tmp/data timeout --foreground -k 15 120 \
	"$tmp/tbtd" -windowed >"$tmp/game.log" 2>&1 &
game=$!

# The window opens before painted assets finish loading. Start the smoke
# interval only after the game has successfully presented a frame.
until grep -Fqs 'event=desktop_first_frame' "$tmp/game.log"; do
	kill -0 "$game" 2>/dev/null || die 'the game presented no frame' "$tmp/game.log"
	sleep 0.2
done
profile=$tmp/data/hexforge/the-last-receipt
has_quay_save() {
	for slot in "$profile"/campaigns/*/progress.*.json; do
		if [ -f "$slot" ] && grep -Fq '"quay-start"' "$slot"; then
			return 0
		fi
	done
	return 1
}

# Confirm the content notice and the focused New game option once profile
# inspection completes. An early tap on a disabled row does not advance it.
until has_quay_save; do
	kill -0 "$game" 2>/dev/null || die 'New game did not save the opening Quay checkpoint' "$tmp/game.log"
	DISPLAY=:$display "$tmp/confirm-game" || die 'could not confirm New game on the private display' "$tmp/game.log"
	sleep 0.4
done
sleep "$seconds"

kill "$game" 2>/dev/null || die 'the game quit by itself' "$tmp/game.log"
wait "$game" || die "the game did not stop cleanly, exit status $?" "$tmp/game.log"
game=
grep -qs '"name":"frame_duration"' \
	"$tmp/data/hexforge/the-last-receipt/logs/current.jsonl" ||
	die 'the game drew no frame' "$tmp/game.log"
printf 'The game ran for %s seconds and stopped cleanly.\n' "$seconds"

# Use the same software display for the native picture, Noto, gradient and
# display-setting probes. The source suite can otherwise skip these without DISPLAY.
# Run the packages serially so the race-instrumented decoders and software GL
# do not contend for CPU on the same host and display.
DISPLAY=:$display go test -p 1 -race -v -count=1 -timeout 6m \
	-run '^TestNative(QuayFirstFrame|DirectedWorldAndWarningGeometry|PaintedCollars|DisplayAppliesChangesWithoutReopening|Startup)$' \
	./internal/tbtd/desktop/render ./internal/tbtd/desktop

# Exercise the complete campaign through a built desktop process with real
# profile writes and native picture draws. Only sampled input is scripted.
DISPLAY=:$display go test -v -count=1 -timeout 5m \
	-run '^TestDesktopCampaignReplay$' ./internal/tbtd/levels
