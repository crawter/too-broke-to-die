# Verification and evidence

This record distinguishes source checks from native startup, campaign qualification, production assets and human review. The accepted Revision 4 digest governs; its PDD is unavailable in this checkout and this record does not claim to have read it. See [G0 baseline](g0-baseline.md) for candidate identities, attributed upstream evidence, unexecuted commands and deviations.

## Check prerequisites

Use the [Linux build dependencies](../README.md#build-from-source), Git,
Bash 4 or later, GNU coreutils, Go 1.26.0 with gofmt, and golangci-lint v2.16.0.
The startup suite also needs Xvfb and software OpenGL. From the checkout root
on a connected Debian or Ubuntu build host, prepare the tools and module cache.

```sh
sudo apt-get install -y git bash coreutils xvfb libgl1-mesa-dri
go version
go mod download
go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.16.0
gobin=$(go env GOBIN)
export PATH="${gobin:-$(go env GOPATH)/bin}:$PATH"
golangci-lint version
```

The check scripts invoke the linter directly. They also run `go mod tidy`,
which can change module files. See the [command guide](../cmd/README.md) for
the difference between building, playing and collecting evidence.

## Manifest commands

From the repository root:

```sh
go run ./cmd/tbtdcontent generate
go run ./cmd/tbtdcontent verify -mode development-proxy
go run ./cmd/tbtdcontent verify -mode release
```

There are exactly two subcommands. The `generate` command can update changed pictures and their delivery data. It writes `content/manifest.json`, using a uniquely named, exclusively created `content/.manifest-<random>.tmp` staging file and atomic rename in the same directory. It loads and validates current authored inputs, fingerprints actual files and encodes deterministic bytes. Generation is not final-media acceptance. A failed generation preserves the installed manifest and attempts cleanup only of its own staging file if it acquired one; cleanup failures are returned alongside the generation error. A creation collision fails without deleting another generator's file. Concurrent generators use separate staging files and each installs complete bytes atomically; the last successful rename wins. Keep authored inputs stable during generation.

After an interrupted attempt, retry `generate` normally. An abandoned `.manifest-<random>.tmp` or the fixed `.manifest.tmp` does not block the retry and is neither read nor removed. No age or PID heuristic is used to decide whether another file is abandoned. Optional housekeeping must wait until all generators have stopped and ownership of each abandoned file has been confirmed; recovery does not require deleting any staging file. Never remove another active generator's staging file. Verification does not perform staging cleanup either.

`verify` defaults to **release** when `-mode` is omitted. It reads the committed artifact, regenerates in memory, compares bytes exactly (including whitespace), and validates the selected delivery mode. It never writes or repairs the artifact. Missing files, stale/malformed bytes, invalid mode values, missing flag values and invalid final exports fail with a nonzero exit. An absent or unknown subcommand prints usage and fails without writing. `generate` accepts no arguments and `verify` accepts no positional arguments.

The content contract is `VerifyMode`, `VerifyDevelopmentProxy`, `VerifyRelease`, `ValidateManifest(ctx, fs, manifest, mode)` and `VerifyManifest(ctx, fs, committedBytes, mode)`. Unknown and empty modes are invalid. Development-proxy permits unresolved deliveries while checking authored references and delivered technical formats. Strict release verification requires complete media, applicable handoffs and licence notices. It checks the scheduled runtime pictures without requiring separate picture-rights or human inspection records. Default desktop playback is distinct from strict verification: it uses delivered pictures and fonts and permits absent cue files as silence. Neither verification mode certifies artistic quality, listening review, human glyph/readability approval or legal conclusions.

`scripts/check.sh` calls `verify -mode development-proxy`, never `generate`. `scripts/full.sh` generates the manifest and then runs `scripts/check.sh`. With no package arguments, `scripts/check.sh` runs two test groups concurrently after read-only verification and the other source checks: `internal/tbtd/levels` without the race detector, and every other package with it. It waits for both groups and fails if either fails. These source checks are not release qualification; downstream packaging and qualification scripts default to release.

The final readiness workflow runs `sh scripts/full.sh` (90-minute budget) and
then `sh scripts/start.sh` (10-minute budget) as separate checks on the same
final integrated candidate. Full does not launch the game; startup exercises it
on a private display. The workflow records their results separately. The fast
check is not a substitute. A pull-request result establishes only the named
check on the exact head in its log.

## Generated-artifact ownership

The configured `sh scripts/fast.sh` formats Go sources, acquires pinned Noto Sans
when the empty `content/fonts/FETCH` marker is present and font provenance is
absent, then generates the manifest. It retains both font faces, `OFL.txt`,
`provenance.json` and the manifest in the checkout. `TestBundledNotoSans` in the
focused suite verifies the on-disk bundle and its pins, not the simulated
shell acquisition. The fast check needs the prerequisites above and network
access for a fresh font fetch. It runs the focused source suite before startup;
a failed acquisition, source check or startup fails the check.
`sh scripts/play.sh` builds and opens the game on the current desktop using the
bundled assets and the player's normal profile. By contrast, `sh scripts/start.sh`
uses a fresh profile and needs Xvfb, software OpenGL and X11 development
headers (`libx11-dev` on Debian-family hosts). The smoke test uses the game's
default asset mode and waits for its first successful frame. It sends keyboard
confirmation to the built executable on the private X server and waits for the
opening Quay save before timing play and requesting a clean shutdown.
The same display then runs the native startup, settings, Noto and rendered-world
probes, including pixel readback of fitted and empty collars on Sol, Rook and
the bailiff, and native backdrop draws for all ten level entries. It then runs
`TestDesktopCampaignReplay`. The replay builds the desktop entrypoint with the
`campaign_replay` tag, starts with a separate empty profile and runs the authored
route through all ten levels in default asset mode. It substitutes sampled
commands, schedules real save acknowledgments, presents native frames and
checks the sealed campaign on disk. The normal binary has no replay input.
The separately exercised archive-backed test checks the continuous route and
save recovery using only the archive's content; it does not execute the archive's
binary. See [Qualification](qualification.md) for the boundaries of each test.
None of these checks is a model review of composed frames at target size.

The focused suite always includes `./cmd/tbtdcontent`, `./internal/tbtd/content`,
`./docs/the-last-receipt`, `./internal/tbtd/desktop/render`,
`./internal/tbtd/qualification` and `./internal/tbtd/audiogen`. It also includes current packages affected by
staged, unstaged or untracked Go files and changes under `scripts/*.sh`.
For a retry that starts from earlier commits use `sh scripts/fast.sh --base REV`.
Choose the starting ref of the work. Git must have enough history to resolve
its common ancestor with HEAD. Without this option only local edits extend
the fixed set. A changed package does not automatically select its dependents.

`check.sh` resolves package patterns with `go list`. Focused tests get a 22-minute
Go test timeout per package. A full run uses 45 minutes per package. The levels
package runs separately without `-race`, including when it is the only selection.
Both fast and full run the race tests uncached so missing snapshots can be
rebuilt. Per-package test timeouts do not bound the entire check. The smoke
script bounds display startup and gives the private display a short grace
period before forcing it to stop.

`go test` does not require a fresh repository manifest and must never refresh it as a side effect. Content tests snapshot inputs independently of `content/manifest.json`; command tests write only in `t.TempDir()`. Complete synthetic final-media fixtures prove release success and failures independently of stale bytes; they do not ship or claim production media. Source startup derives its content digest from generated in-memory bytes. An installation missing an editable visual canvas may use only the canonical, validated `LoadInstalledManifest` result after the omitted-source error; that result retains the source provenance and exact packaged bytes for its digest. This is not a general fallback for malformed or missing runtime inputs.

For the final combined artifact, execute `go run ./cmd/tbtdcontent generate` once after inputs are final, retain the generated bytes outside the checkout, and compare that copy after each read-only verification. Isolated tests cover deterministic repeated generation without writing the checkout. Do not infer an actual candidate match from those tests or from a test repairing the repository. No candidate regeneration or byte comparison is claimed in this record.

## Render layout snapshots

The display-free renderer tests keep text fixtures in
`internal/tbtd/desktop/render/testdata/layout/`. Each frame lists the drawing
operations in paint order at 1280×720. Boxes use `x,y width×height`; lines
use endpoints and stroke width. Text includes its Noto Sans ink bounds.
Picture IDs such as `p1` refer to the resource list at the top of the fixture,
which includes source dimensions and identifies synthetic pictures. A picture
placement always lists its destination. Without overrides it uses the full
source, a zero pivot and rotation, and white tint. Nonzero transforms also
show the transformed bounds. The active clip applies to every indented
operation; `reuse clip N` repeats that numbered block, including its scissor,
exactly at that position in paint order.

Ordinary renderer tests create missing fixtures, including when run directly
with `go test`. No environment switch is required. An existing mismatch fails
without overwriting the file. For an intentional layout change, removing its
fixture lets the next `sh scripts/fast.sh` or `sh scripts/full.sh` run write
its replacement. The full suite tests both behaviors with a copy of a drawn
title fixture in a test-owned directory.

The Pier Nine boarded gate keeps its full, uniformly scaled painting grounded.
Its left edge meets the near face of the unchanged barrier at world X=1000,
and the painting extends right past X=1020. Masonry spans the barrier's width
from the 400-unit top down past the painting's upper edge, overlapping the
capstone without a gap. `TestBoardedGateKeepsItsPaintedJambs` checks the full
source, uniform fit, ground contact and drawn alignment.
`TestPierNineBoardedGateCoversSolJump` projects the live collision bounds into
the drawn frame to check that Sol approaches the painted edge and stops at it
while walking and jumping. It also compares the gate's top edge with Sol's
rendered torso and rotated limbs throughout the held jump. A detached arm
thrown during a held jump must bounce back at the same horizontal edge above
the capstone, where continuous masonry covers the impact.

## Pull-request regeneration evidence

The **Linux game checks** workflow runs `verify` for every pull request, logs
its checked-out head, and runs each check in a disposable worktree at that
revision. A failed procedure remains a failure and does not skip later checks
whose tool prerequisites succeeded. The regeneration exercises run the real
scripts through `scripts/regeneration-evidence.sh`:

- **Fonts:** remove Regular, Bold, `OFL.txt` and `provenance.json`, leaving
  the empty `content/fonts/FETCH` marker. Run `scripts/fast.sh` with the PR base
  so it acquires the pinned bundle and runs its normal focused source, startup
  and replay checks. Require all four outputs, run the read-only
  `tbtdaudio verify-fonts` command, then compare each output with its committed
  bytes. Missing output, fast-script failure, pin failure and byte difference
  each fail the check with a diagnostic.
- **Missing snapshot:** make the tracked Brass Stairs layout outdated, delete
  it and run `scripts/full.sh`. Require the full suite to pass and the layout
  to reappear byte-for-byte as committed.
- **Altered snapshot:** change the tracked Pier Nine layout and run
  `scripts/full.sh` separately. Require the Pier Nine layout-comparison failure
  with no other failing test or package, and require the altered bytes to be
  unchanged before restoring the committed fixture. A generic nonzero exit is
  not sufficient.

Each exercise restores the font or fixture paths it changes on exit. The
workflow also runs the direct renderer deletion check, `scripts/full.sh` on
unmodified inputs, and `scripts/start.sh` on unmodified inputs, each as its
own step. It reports unexpected writes before disposing of a check's worktree.
The evidence is the step result and log for that exact PR head, not a result on
an earlier revision. Until a result is recorded for that head, the check is
pending, not passed. Qualification tests cover the step configuration, failure
propagation and clean inputs for later steps with controlled commands in test-owned
Git checkouts. They do not recursively run the suites or provide candidate
execution evidence. The separate readiness workflow also records full and
startup results on its own identified candidate.

## Explicit release maintenance

After all combined inputs are final, use **either** the individual generation and
verification commands above **or** this single explicit maintenance entrypoint,
not both in the same candidate run:

```sh
sh scripts/release-verify.sh --output /tmp
```

The output parent must already exist outside the checkout; symlinks are resolved
before accepting it. The script creates a private `receipt-release-*` evidence
directory there. Unlike the read-only qualification runner, this entrypoint
intentionally invokes `go run ./cmd/tbtdcontent generate` **once**, after module
tidying. It saves the generated bytes externally, performs proxy and default
release verification separately, and compares the frozen bytes after each,
including a failed release check. It never regenerates to hide a mismatch.

Formatting, full lint, vet, build, tests, race tests, the original check script,
the qualification runner and development-proxy packaging each receive separate
records. The independent full-suite commands are `go test -json -count=1 ./...`
and `go test -race -json -count=1 ./...`: they disable successful-result caching
and retain individual pass, fail and skip events in `tests.log` and `race.log`.
The `scripts/check.sh` run remains a separate record; its plain summary cannot
identify all skipped procedures. Independent commands continue
after a failure, and any failed or
unavailable command makes the overall exit nonzero. Qualification's own full
source check can still stop early; the independent original-check records show
what actually ran outside it. The generation step can update changed picture
deliveries in the checkout. It does not create new artwork, download fonts
or generate audio. The script does not edit release records or grant approvals.

For each command, `.argv` contains NUL-delimited exact arguments, `.log` contains
combined output, and `.status` records `PASS`, `FAIL`, `UNEXECUTED` or `RUNNING`.
Started commands also receive UTC `.started`, `.finished` and numeric `.exit`
files when those observations are available. `RUNNING` without a completion is
an interrupted/uncompleted observation, not a pass. An unavailable executable
has no fabricated start or exit. A snapshot/comparison dependent on failed
generation stays unexecuted. `PASS` describes the command exit only: a zero-exit
test command can include skips. Record every skipped/display-dependent procedure
as unexecuted using `tests.log`, `race.log` and the qualification test-event logs;
never copy the command-level status to every contained test. Preserve
the start/end source status/diff, untracked-file list, frozen manifest and hashes
with the exact candidate source artifact, including untracked source bytes.
Do not put these execution artifacts in maintained source.

`TestReleaseMaintenanceFreezesGeneratedBytesAndRecordsFailures`,
`TestReleaseMaintenanceRetainsUncachedTestEvents` and
`TestReleaseMaintenanceRejectsCheckoutEvidencePaths` exercise the actual
maintenance script only in test-owned directories, with fake command boundaries.
They do not invoke the real full check script, recursively run tests, package a
candidate or produce media. Their existence is not a candidate execution result.
Check records, not this guide, identify which procedures ran on a candidate.

## Focused source verification

```sh
go build ./...
go vet ./cmd/tbtdcontent ./internal/tbtd/content ./internal/tbtd/simulation ./internal/tbtd/qualification ./internal/tbtd/desktop/...
go test ./cmd/tbtdcontent ./internal/tbtd/content ./internal/tbtd/simulation ./internal/tbtd/qualification
go test -race ./internal/tbtd/desktop/...
go test -v ./internal/tbtd/desktop -run '^TestNativeStartup$' -count=1
```

Format changed Go files with gofmt and lint them with the repository's lint configuration. No baseline lint outside owned files is repaired by this work. The qualification probes run build, retained-mechanics tests, focused vet and read-only `gofmt -l` on changed Go files only. They never recursively run `scripts/check.sh` or qualification tests. Native startup runs in a bounded subprocess and skips without DISPLAY. Preserve failure logs and skipped/unexecuted outcomes as such. Full `scripts/check.sh` execution belongs to qualification, not an incidental test subprocess.

## Evidence rules

- **Pass**: the exact named procedure ran on the identified candidate and met all its specified parameters.
- **Fail**: execution ran and violated the expected result, including cleanup or deadline failure.
- **Unexecuted**: it did not run or a prerequisite was unavailable. A skipped test is not a pass for the skipped procedure.
- **Unverified**: a proposed comparison, target or approval lacks the required external evidence.

For each actual run retain revision/source snapshot, executable hash and content digest where applicable, toolchain, OS, hardware/driver/display/input/settings, procedure, expected and observed result, logs or measurements, executor, date and reviewer. Identify missing fields instead of inventing them. JSON probe logs name the procedure and candidate and carry observed output/status/date; the lane must retain the source artifact and environment log alongside them. Logs are not committed execution reports and do not update documentation automatically.

Build, native construction, mechanics and focused vet are separate G0 tracks. A working-tree candidate is not the designated base. Full checks, human playthrough, restart/recovery, first-frame/visual approval, final-media/provenance acceptance, offline packaged-game use and reference-hardware performance require their own evidence. Source success, scripted routes and test durations cannot establish those outcomes.

## Campaign and production qualification

The planned campaign has ten levels, seven ordinary tickets, two encounters and one committed sealed ending. Its scripted routes, save/retry/crash boundaries, RF-12 proof protection, following restrictions and encounters need their own qualification. An independent offline human playthrough, literary/directorial review, muted-audio and non-colour-only readability checks, controls and smallest-window checks, accepted final images/audio/fonts and Linux package validation remain separate. None is passed by this baseline.

The 60 FPS performance target needs an identified reference environment, display settings, scenario, method and measured result. The Astra comparison is unverified without an identifiable build. USD 4 and a 45–75 minute first clear including reading and ordinary retries are design targets. Human first-clear duration remains unverified until measured; an automated session route is not that measurement. Publication, accounts and uploads are not authorized by verification.
