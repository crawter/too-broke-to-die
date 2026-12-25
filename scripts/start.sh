#!/bin/sh
# Smoke test: build the game, open it on a virtual display, let it run, stop it with
# SIGTERM. Passes when it drew frames and exited cleanly.
# Needs Xvfb (xvfb) and software OpenGL (libgl1-mesa-dri).
set -eu

seconds=10
cd "$(dirname "$0")/.."
export CGO_ENABLED=1 LIBGL_ALWAYS_SOFTWARE=1

tmp=$(mktemp -d)
xvfb=
game=

cleanup() {
	status=$?
	trap '' HUP INT TERM
	[ -z "$game" ] || kill "$game" 2>/dev/null || :
	[ -z "$xvfb" ] || kill "$xvfb" 2>/dev/null || :
	wait
	rm -rf "$tmp"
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
cp -R content "$tmp/"

# Xvfb picks a free display and writes its number once it accepts clients; the
# read ends with no number where Xvfb is missing or dies.
mkfifo "$tmp/display"
Xvfb -displayfd 3 -screen 0 1280x720x24 -nolisten tcp \
	3>"$tmp/display" >"$tmp/xvfb.log" 2>&1 &
xvfb=$!
read -r display <"$tmp/display" || die 'no virtual display' "$tmp/xvfb.log"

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
sleep "$seconds"

kill "$game" 2>/dev/null || die 'the game quit by itself' "$tmp/game.log"
wait "$game" || die "the game did not stop cleanly, exit status $?" "$tmp/game.log"
game=
grep -qs '"name":"frame_duration"' \
	"$tmp/data/hexforge/the-last-receipt/logs/current.jsonl" ||
	die 'the game drew no frame' "$tmp/game.log"
printf 'The game ran for %s seconds and stopped cleanly.\n' "$seconds"
