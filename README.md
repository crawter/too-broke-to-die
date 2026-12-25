# The Last Receipt

An English, offline single-player industrial-noir game for Linux x86-64.
Play Sol Varga through ten levels in Marrow Bay: practical paid work, removable
grafts, seven ordinary receipts, two encounters and one fixed ending. The game
uses the painted backdrops, figures, props and paper in `content/art/`, with
lighting, weather and lettering drawn in-game. Missing cue audio plays as
silence; captions and visual timing cues still work.

## Play from a clean checkout

Use Go 1.26.0, a Linux x86-64 desktop with OpenGL and a native C toolchain.
On Debian-family build hosts, the native development dependencies are
`build-essential`, `pkg-config`, `libgl1-mesa-dev`, `libxi-dev`,
`libxcursor-dev`, `libxrandr-dev`, `libxinerama-dev`, `libwayland-dev`
and `libxkbcommon-dev`. The first build may download Go modules; after the
module cache is populated, playing needs no network, account or Steam client.

From the repository root:

```sh
go build -o ./the-last-receipt ./cmd/tbtd
./the-last-receipt
```

Keep `content/` beside the executable. The game runs in its default asset mode;
no proxy flag, manifest regeneration or audio generation is needed to play.
From a distribution archive, keep its directory layout intact and use `./launch.sh`.
The minimum window size is 1280×720.

Noto Sans Regular and Bold are bundled. The empty `content/fonts/FETCH` marker
makes `sh scripts/fast.sh` automatically acquire the pinned upstream bundle when
font provenance is absent. A fresh fetch needs network access. Distributions keep
the font files, their provenance and the unmodified SIL Open Font License notice
(`content/fonts/OFL.txt`) together. See [font acquisition and verification](content/fonts/README.md).

## First game and controls

Continue past the content notice and choose **New game**. A fresh profile has no
save to recover. Later launches can **Continue** from the acknowledged save.
Accept work at its terminal, perform the objective, certify it, and wait for
**Saved**. Pending or failed saves are not receipts. Unsaved graft proof on a
bound holder cannot be regenerated; save it first. Inspect evidence from safety
and reread it in the ledger. Returning to a checkpoint is not a campaign reset.

| Control | Action |
| --- | --- |
| A/D or left/right arrows | Move |
| Space; down + Space | Jump; drop through |
| Shift | Evade |
| Mouse; left/right click | Aim; strike/throw |
| Q or wheel; 1–4 | Select payload; select socket |
| Hold R / F | Remove a graft / regenerate |
| Hold E | Interact, replace a nearby graft or refill at a chest |
| Tab; Escape | Ledger; pause |

Use the **Controls** settings tab for controller bindings and remapping. Display
and gameplay bindings apply immediately and are retained after saving. Menu rows
scroll. Captions are on by default; settings include text size, mixer levels and
reduced motion and shake.

## Stop, recover and troubleshoot

Choose **Quit** from the title, or close the window. SIGINT and SIGTERM also
request shutdown; let the game finish saving rather than forcing it closed.
The profile and local logs live under `$XDG_DATA_HOME/hexforge/the-last-receipt`
(or `~/.local/share/hexforge/the-last-receipt`). The profile must be writable and
must not already be open in another instance. Back up the directory with the
game closed before replacing a campaign or restoring a backup. Keep backups
from a compatible content build; older incompatible saves are not migrated.

For display trouble use `./the-last-receipt -windowed` (or `./launch.sh -windowed`).
`-reset-settings` resets settings without deleting campaign progress.
`-diagnostics` enables additional local diagnostics. If required content fails
to load, check the executable's adjacent `content/` directory and the profile's
`logs/`; an absent cue alone does not prevent startup. Native input may fall back
to per-frame polling when ordered events are unavailable; very short taps can be missed.

## Checks and distribution

- `sh scripts/fast.sh` prepares fonts if needed, generates the manifest, runs the
  focused source checks, and runs `sh scripts/start.sh` to start and save a
  fresh campaign in default asset mode on Xvfb, then run native display probes
  and replay the ten-level campaign through a built desktop executable.
- `sh scripts/full.sh` runs the complete source suite, with race coverage outside
  the levels package. It is not run by the fast fallback. See [verification](docs/verification.md)
  for prerequisites and the 30-minute limit.
- `go run ./cmd/tbtdcontent generate` prepares changed pictures and writes the
  manifest. `tbtdcontent verify -mode release` and default `scripts/package.sh`
  are stricter than playback: missing cue exports still fail the distribution
  gate, as do missing required notices and other invalid deliveries. Neither
  command repairs source files. See [release](docs/release.md) for the archive contract.

The [screenplay](docs/the-last-receipt/screenplay.md),
[visual direction](docs/the-last-receipt/direction.md),
[picture schedule](docs/the-last-receipt/asset-schedule.md),
[architecture](docs/architecture.md) and [engine contracts](docs/engine/README.md)
are maintained with the game. Scripted routes and textual layout checks do not
constitute a review of composed game frames or a timing measurement of a first clear.

## Source headers

Each new non-generated Go source file begins with:

```go
// Copyright (C) 2026 crawter
// All rights reserved.
```
