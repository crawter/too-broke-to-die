# The Last Receipt

An offline, single-player industrial noir for **Linux x86-64**, in English.
As Sol Varga, take paid jobs in Marrow Bay, trade the use of your grafts for
a way through each shift, and collect seven receipts over ten levels. Two
encounters lead to one fixed ending.

**Have an extracted game archive?** Keep its contents together and run
`./launch.sh` from the extracted game directory. For a recovery window use
`./launch.sh -windowed`. Skip the source setup below.

**Working from source?** Once the [build dependencies](#build-from-source)
are installed, run this from the checkout root on your desktop.

```sh
sh scripts/play.sh
```

This builds the game beside `content/` and opens it with your normal profile.
The minimum window is 1280×720. The checkout ships painted scenes and the
pinned Noto Sans Regular and Bold bundle. Missing sound cues play as silence.
Captions and visual timing cues remain available. No account, Steam client,
audio generation or proxy flag is required to play.

## Build from source

Use Go 1.26.0, a native C compiler and an OpenGL desktop. On Debian or Ubuntu,
install Go separately and check that `go version` reports the Go toolchain for
`linux/amd64`. Install the native development packages with the following commands.

```sh
sudo apt-get update
sudo apt-get install -y build-essential pkg-config libgl1-mesa-dev libx11-dev \
  libxi-dev libxcursor-dev libxrandr-dev libxinerama-dev libwayland-dev \
  libxkbcommon-dev libxxf86vm-dev libasound2-dev
```

For an explicit build or to launch the same executable again, run these
commands in the repository root. The first download needs network access
unless the modules are cached. Gameplay runs offline.

```sh
go version
go mod download
CGO_ENABLED=1 go build -mod=readonly -o ./the-last-receipt ./cmd/tbtd
./the-last-receipt
```

The game resolves `content/` relative to the **executable**. Keep the executable
in the checkout root. `go run ./cmd/tbtd` normally puts it in a temporary
directory where it cannot find those files. To play after a code change,
rerun `sh scripts/play.sh` or rebuild explicitly.

## First game and controls

Choose **Acknowledge** and then **New Game**. At a terminal, hold **E** and
open **Journal** when paused. Accept work there,
complete the objective, certify it and wait for **Saved**. A pending or failed
save does not count as a receipt. Save graft proof on a bound holder before
regenerating. Inspect evidence from safety and reread it in the ledger.
**Continue** loads an acknowledged save. Returning to a checkpoint keeps
the campaign.

| Default input | Action |
| --- | --- |
| A / D or left / right arrows | Move |
| Space or down + Space | Jump or drop through |
| Shift | Evade |
| Mouse, left click, right click | Aim, strike, throw |
| Q or wheel | Cycle payload |
| 1–4 | Select socket |
| Hold R / F | Remove a graft / regenerate |
| Hold E | Interact, replace a nearby graft or refill at a chest |
| Tab / Escape | Ticket ledger / pause, back or resume |

**Journal** contains available job actions, tickets, receipts and recorded
evidence. **Tab** goes directly to the ticket ledger. **Esc** returns one level.

In **Settings → Controls**, select a binding, then press the replacement.
**Esc** cancels capture. **Restore Default Controls** asks for confirmation.
Display and gameplay bindings apply immediately and persist after saving.
Menu rows scroll. Captions start enabled. Settings include text size, mixer
levels and reduced motion and shake.

## Stop, recover and troubleshoot

Choose **Quit** on the title screen or close the window. SIGINT and SIGTERM
also request shutdown. Allow time for the last save to finish.

The writable profile is `$XDG_DATA_HOME/hexforge/the-last-receipt`, normally
`~/.local/share/hexforge/the-last-receipt`. Only one process can open it at a
time. Close the game and back up the directory before replacing a campaign.
Restore a backup from a compatible content build. Older incompatible saves
are not migrated.

| Symptom | First check |
| --- | --- |
| No window after running a check | Use `sh scripts/play.sh -windowed` on your desktop. `start.sh` uses its own virtual display. |
| Display settings prevent play | Run `./the-last-receipt -windowed -reset-settings`. Campaign progress is preserved. |
| Startup fails | Check the adjacent `content/` directory, profile permissions and the profile’s `logs/`. Use `-diagnostics` for additional local logs. |
| Very short taps are missed | Native input may have fallen back to per-frame polling. Check the local diagnostics. |
| Missing Go modules in an offline command | Populate the module cache with `go mod download` on the same build host first. |
| Missing Noto Sans bundle | On a connected build host, `sh scripts/fast.sh` restores the pins when `content/fonts/FETCH` exists and provenance is absent. For acquisition alone, see the [font guide](content/fonts/README.md). |

## Development and verification

See the [command guide](cmd/README.md) for all scripts, flags, outputs and
maintenance tools. Source checks require [additional tools](docs/verification.md#check-prerequisites).
For the virtual display install `xvfb` and `libgl1-mesa-dri`.

| Goal | Command from the repository root |
| --- | --- |
| Check the current manifest without rewriting it | `go run ./cmd/tbtdcontent verify -mode development-proxy` |
| Build, exercise a fresh save and replay ten levels on Xvfb | `sh scripts/start.sh` |
| Format, regenerate, run focused checks and run the startup suite | `sh scripts/fast.sh` |
| Include commits from earlier attempts on the same branch | `sh scripts/fast.sh --base origin/main` with the appropriate base ref |
| Regenerate content and run the complete source suite | `sh scripts/full.sh` |
| Check final media and notices before packaging | `go run ./cmd/tbtdcontent verify -mode release` |

Ordinary render tests create missing [textual layout snapshots](docs/verification.md#render-layout-snapshots),
but report a mismatch without changing the existing fixture. Fast and full
checks can therefore write tracked files. The Linux game checks run on every
pull request. They report [font acquisition, snapshot replacement and rejection](docs/verification.md#pull-request-regeneration-evidence),
a full source check, and standalone startup as separate results on the same
PR head. The final readiness workflow also records full and startup results.
The scripts do not establish human playability, visual approval or first-clear duration.
Strict release verification and packaging require complete cue exports,
which the source checkout currently lacks.

## Project references

- [Verification and evidence](docs/verification.md), [qualification](docs/qualification.md) and [Linux release guide](docs/release.md)
- [Architecture](docs/architecture.md) and [engine contracts](docs/engine/README.md)
- [Screenplay](docs/the-last-receipt/screenplay.md), [visual direction](docs/the-last-receipt/direction.md) and [picture schedule](docs/the-last-receipt/asset-schedule.md)
- [Font acquisition, provenance and licence](content/fonts/README.md) and [audio production](content/audio/README.md)

## Source headers

Begin each new non-generated Go source file with these two lines.

```go
// Copyright (C) 2026 crawter
// All rights reserved.
```
