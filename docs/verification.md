# Verification and evidence

This record distinguishes source checks from native startup, campaign qualification, production assets and human review. The accepted Revision 4 digest governs; its PDD is unavailable in this checkout and this record does not claim to have read it. See [G0 baseline](g0-baseline.md) for candidate identities, attributed upstream evidence, unexecuted commands and deviations.

## Check prerequisites

Before running `scripts/check.sh`, install Go 1.26.0 (including `gofmt`) and **golangci-lint v2.16.0**, with both `go` and `golangci-lint` available on `PATH`. Check availability with `go version` and `golangci-lint version`. Installing Go alone does not install golangci-lint. The script invokes `golangci-lint run ./...` directly; lint is required, not an optional check or a substitute for vet. The native Linux build dependencies are listed in the README's Build from source section. Prepare the module cache before offline checks; the script runs `go mod tidy`.

## Manifest commands

From the repository root:

```sh
go run ./cmd/tbtdcontent generate
go run ./cmd/tbtdcontent verify -mode development-proxy
go run ./cmd/tbtdcontent verify -mode release
```

There are exactly two subcommands. Only `generate` writes `content/manifest.json`, using a uniquely named, exclusively created `content/.manifest-<random>.tmp` staging file and atomic rename in the same directory. It loads and validates current authored inputs, fingerprints actual files and encodes deterministic bytes. Generation is not final-media acceptance. A failed generation preserves the installed manifest and attempts cleanup only of its own staging file if it acquired one; cleanup failures are returned alongside the generation error. A creation collision fails without deleting another generator's file. Concurrent generators use separate staging files and each installs complete bytes atomically; the last successful rename wins. Keep authored inputs stable during generation.

After an interrupted attempt, retry `generate` normally. An abandoned `.manifest-<random>.tmp` or the fixed `.manifest.tmp` does not block the retry and is neither read nor removed. No age or PID heuristic is used to decide whether another file is abandoned. Optional housekeeping must wait until all generators have stopped and ownership of each abandoned file has been confirmed; recovery does not require deleting any staging file. Never remove another active generator's staging file. Verification does not perform staging cleanup either.

`verify` defaults to **release** when `-mode` is omitted. It reads the committed artifact, regenerates in memory, compares bytes exactly (including whitespace), and validates the selected delivery mode. It never writes or repairs the artifact. Missing files, stale/malformed bytes, invalid mode values, missing flag values and invalid final exports fail with a nonzero exit. An absent or unknown subcommand prints usage and fails without writing. `generate` accepts no arguments and `verify` accepts no positional arguments.

The content contract is `VerifyMode`, `VerifyDevelopmentProxy`, `VerifyRelease`, `ValidateManifest(ctx, fs, manifest, mode)` and `VerifyManifest(ctx, fs, committedBytes, mode)`. Unknown and empty modes are invalid. Development-proxy initially applies the inherited non-strict checks: unresolved production deliveries/rights may remain, but authored references, declared file metadata and delivered technical formats must be valid. Release applies the inherited strict checks, requiring final media, source handoffs, rights, notices and resolved technical metadata. Neither mode certifies artistic quality, listening review, human glyph/readability approval or legal conclusions. Generation and byte encoding retain their existing interfaces.

`scripts/check.sh` calls `verify -mode development-proxy`, never `generate`. Its other source checks do not turn that explicit development verification into release qualification. Run release verification explicitly when qualifying or packaging; downstream packaging and qualification scripts default to release. A release failure is recorded as a failure, never relabeled a development pass.

## Generated-artifact ownership

The artifact inherited from lint-fix stays untouched here. Upstream lint-fix's generation and independent match check were not executed by this writer; its handoff reported only the fast-check result. Later authorized regeneration owners run in this order: engine-campaign, asset-binding, audio-integration, release-packaging. Level authors do not regenerate. Between those handoffs, stale committed bytes are possible and read-only verification must report them, not repair them.

`go test` does not require a fresh repository manifest and must never refresh it as a side effect. Content tests snapshot inputs independently of `content/manifest.json`; command tests write only in `t.TempDir()`. Complete synthetic final-media fixtures prove release success and failures independently of stale bytes; they do not ship or claim production media. The runtime derives its content digest from generated in-memory bytes, not by trusting the artifact.

When explicitly authorized to refresh an artifact, retain the generation command and result, run it again, and compare the two files byte-for-byte. Do not infer that comparison from a test silently repairing the repository. No regeneration or comparison is claimed in this record.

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
