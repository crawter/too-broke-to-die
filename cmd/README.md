# The Last Receipt command guide

Run these examples from the checkout root on Linux x86-64. Start with the
[build dependencies](../README.md#build-from-source) and, for source checks,
the [verification tools](../docs/verification.md#check-prerequisites).
Every script accepts `--help` without building or changing files. Each Go program
also has `-h`. The two offline wrappers require a populated Go module cache
for actual work.

## Play and test startup

| Command | When to use it |
| --- | --- |
| `sh scripts/play.sh -windowed` | Build and open the game on the current desktop using your usual profile. Remove `-windowed` for normal display settings. If the build fails, the script stops before opening any previous executable. |
| `CGO_ENABLED=1 go build -mod=readonly -o ./the-last-receipt ./cmd/tbtd` | Build the desktop program once beside `content/`. This is the build step used by the play script. |
| `./the-last-receipt -diagnostics` | Run an existing build with extra local diagnostics. Use `-reset-settings` to restore settings while preserving campaign progress. The default `-asset-mode release` allows absent cues to play silently, and `-asset-mode development-proxy` selects development assets explicitly. |
| `sh scripts/start.sh` | Build in a temporary directory, copy content and run on a private Xvfb display with a fresh profile. Check the first frame, opening save, shutdown, native probes and ten-level replay. This needs Xvfb, software OpenGL, a C compiler and X11 headers. |
| `./launch.sh -windowed` | Run this inside an extracted distribution, keeping its directory layout intact. The launcher fixes the archive’s asset mode. |

## Check a change

| Command | Scope and writes |
| --- | --- |
| `sh scripts/fast.sh` | Tidy modules, format Go files, fetch pinned fonts if requested and absent, and regenerate content. Check the fixed packages and packages with local Go or script changes, then run `start.sh`. Missing layout snapshots can be created. |
| `sh scripts/fast.sh --base origin/main` | Also test packages changed since the common ancestor with the supplied ref. Use the actual starting branch or commit for the task, especially on retries. A missing ref or common ancestor stops the run before formatting or generation. |
| `bash scripts/check-changes.sh HEAD^` | Run the focused source checks against the existing manifest, including changes from the specified commit to HEAD. Omit the argument for local changes only. This lower-level command takes a direct base commit and does not compute a merge base. |
| `sh scripts/check.sh ./internal/tbtd/levels` | Tidy modules, check formatting, lint, verify the existing manifest, vet and build the module, then test only the requested packages or patterns. Omit the arguments to test all packages. The levels package runs without race instrumentation, all others with it. |
| `sh scripts/full.sh` | Regenerate content and run the complete source suite through `check.sh`. This may create missing layout snapshots and update module files. Run `start.sh` separately to exercise the desktop. |
| `sh scripts/candidate-check.sh COMMAND [ARG ...]` | Run a command in a disposable worktree at the current `HEAD`, not on local edits. Report leftover changes before removing the worktree. |
| `sh scripts/regeneration-evidence.sh MODE` | Collect [regeneration evidence](../docs/verification.md#pull-request-regeneration-evidence) in a clean candidate worktree. Use `fonts [BASE]` for clean-bundle acquisition and pin verification (`BASE` defaults to `HEAD`), `replace-snapshot` or `reject-snapshot` for the full suite, or `direct-snapshot` for the renderer suite alone. The script restores the font or snapshot inputs it changes. |

Both evidence scripts accept `--help` and `-h` without touching the checkout
or creating a worktree.

Start from a clean checkout when recording a candidate result. Save the SHA
with `git rev-parse HEAD`, inspect `git status --short` after each command and
review any generated differences before accepting the result. To retest
the shell contracts alone, use the following command. The fixtures substitute
external programs and do not establish native startup.

```sh
go test -count=1 -run 'Test(FastCheck|FullCheck|FocusedLevels|CheckRejects|PlayBuilds|StartupSmoke|CandidateCheck|LinuxEvidence|RegenerationEvidence)' \
  ./internal/tbtd/qualification ./scripts
```

## Maintain content

| Command | Scope and writes |
| --- | --- |
| `go run ./cmd/tbtdcontent generate` | Process changed picture inputs and write their delivery data and `content/manifest.json`. Review the generated files before committing them. |
| `go run ./cmd/tbtdcontent verify -mode development-proxy` | Compare the manifest against current inputs without rewriting files. This mode permits unresolved deliveries while validating available files and references. |
| `go run ./cmd/tbtdcontent verify -mode release` | Require final deliveries and notices. This is the default for `verify` and fails when cue exports are absent. |
| `go run ./cmd/tbtdaudio fonts` | Download the pinned Noto Sans bundle, licence and provenance to `content/fonts`. Use `-out DIR` to select another destination. |
| `go run ./cmd/tbtdaudio verify-fonts` | Check the local bundle and provenance without fetching fonts. Use `-out DIR` to inspect another bundle. |
| `go run ./cmd/tbtdaudio generate -ffmpeg /usr/bin/ffmpeg` | Produce cue exports in `content/audio` using an installed FFmpeg with libvorbis. Supply the actual executable path and use `-out DIR` for isolated output. This production step is optional for local play. |

See the [manifest contract](../docs/verification.md#manifest-commands),
[font handoff](../content/fonts/README.md) and [audio handoff](../content/audio/README.md).

## Qualify and package

Run `go mod download` beforehand on the build host. The wrappers for
`cmd/tbtdqualify` and `cmd/tbtdpackage` disable Go network lookups, require
the local toolchain and pass arguments through to the Go programs.

| Command | Scope and outputs |
| --- | --- |
| `sh scripts/qualify.sh --mode development-proxy --output /tmp` | Record probes in a new directory under an existing external parent. Omit `--mode` for release checks. Optional flags select a source tree (`--root`), a revision label (`--revision`) or a frame capture (`--performance`). |
| `sh scripts/package.sh --mode development-proxy --output "$(mktemp -d)"` | Build a development archive in a fresh directory. Use `--root DIR` to select the source tree. The committed manifest must be current. |
| `sh scripts/package.sh --mode release --output "$(mktemp -d)"` | Require complete release media and build a Linux archive without overwriting an existing archive. The default output is `dist/` and an explicit mode overrides `PACKAGE_MODE`, which otherwise defaults to release. |
| `sh scripts/release-verify.sh --output /tmp` | Run release maintenance, including module tidying, content generation, strict verification, tests, development qualification and development packaging. The script records command statuses and logs under an existing external parent. Inspect failures and skipped tests before using the evidence. |

The [qualification record](../docs/qualification.md) explains the probes.
The [release guide](../docs/release.md) covers archive contents and offline tests.
