# The Last Receipt

An English, offline single-player industrial-noir game for Linux x86-64.
Play Sol Varga through ten levels in Marrow Bay: practical paid work, removable
grafts, seven ordinary receipts, two encounters and one fixed ending. Progress
becomes durable only when its save is acknowledged.

Final generated images, their integration, real cue audio and the Noto Sans
bundle remain outstanding. Development proxies do not complete that work.
Release packaging fails closed until required exports and rights evidence pass.
Native and human qualification are not established by scripted session tests.

## Where things are

- [Architecture overview](docs/architecture.md): packages, the frame and save flow,
  the ten-level route, the visual asset path and the gaps before generated art can
  appear, with diagrams.
- [The Last Receipt PDD, revision 4](docs/the-last-receipt-pdd-r4.md): the
  requirements authority.
- [Screenplay](docs/the-last-receipt/screenplay.md),
  [direction](docs/the-last-receipt/direction.md) and
  [image production schedule](docs/the-last-receipt/asset-schedule.md).
- [Engine contracts](docs/engine/README.md), [verification](docs/verification.md),
  [release](docs/release.md), [qualification](docs/qualification.md) and
  [Steam templates](docs/steam.md).
- Content: levels and bosses in `content/data/`, English text in
  `content/catalogue/en/`, the visual, audio, font and provenance registers in
  `content/catalogue/`, and the generated `content/manifest.json`.

`docs/requirements.md`, `docs/phases.md` and `docs/production-dependencies.md` still
describe the retired predecessor game, not The Last Receipt.

## Play an extracted package

Keep the executable beside its content directory. From the extracted directory:

```sh
./launch.sh
./launch.sh -windowed
```

No game account, backend, telemetry requirement, Steam client or network connection
is required to play. A local writable profile and a working Linux graphics/audio
stack are needed. The minimum supported window is 1280×720. Development packages
have a `-proxy` archive suffix and show the persistent **DEV PROXY ART** label;
missing audio is silent and missing Noto Sans uses the built-in development font.
Linux x86-64 is the only distribution target. Other operating systems,
architectures and non-GLFW backends are not qualified release targets. When native
ordered-event attachment is unavailable, input uses per-frame polling; a tap
wholly between polls cannot be reconstructed. That fallback is not target approval.

Default keyboard/mouse controls: A/D or arrows move; Space jumps; Down plus jump
drops through; Shift evades; mouse aims; left click strikes; right click throws;
Q or wheel selects payload; 1–4 select a socket; hold R removes a graft; hold F
regenerates; hold E interacts, replaces a nearby graft or refills at a chest.
Tab opens the ledger; Escape pauses. Read Controls in the menu for controller
bindings and remapping. Settings include captions, mixer levels and reduced
flash, shake and motion. Captions are on by default; clues do not require sound.

Accept work at its terminal, perform the objective, certify, and wait for the
saved state. Pending or failed saves are not receipts. Reset or abandon a failed
attempt through its normal controls. Unsaved graft proof on a bound holder
cannot be regenerated: save it first. Inspect evidence from safety and reread it
in the ledger. Restarting a level is distinct from restarting the campaign.

## Build from source

Use Go 1.26.0 and a native Linux x86-64 C toolchain. On Debian-family build hosts,
the native development dependencies are build-essential, pkg-config,
libgl1-mesa-dev, libxi-dev, libxcursor-dev, libxrandr-dev, libxinerama-dev,
libwayland-dev and libxkbcommon-dev. Populate the module cache before an offline
build (`go mod download` is an explicitly networked preparation step).

```sh
go run ./cmd/tbtdcontent generate
go run ./cmd/tbtdcontent verify -mode development-proxy
./scripts/package.sh --mode development-proxy --output /tmp/receipt-packages
```

`generate` alone writes the manifest; verification and packaging never repair it.
The default package mode is `release`, not proxy. `PACKAGE_MODE` supplies a default
that `--mode` overrides. See `docs/release.md` for reproducibility, licences,
profile recovery, final-media handoffs and checks. See `docs/steam.md` for the
credential-free Steam templates; no upload is included.

Design targets, not measurements: **USD 4** and **45–75 minutes** for a first clear,
including reading and ordinary retries. Human duration and reference-hardware
performance remain unverified.

## Source headers

Each new non-generated Go source file begins with:

```go
// Copyright (C) 2026 crawter
// All rights reserved.
```
