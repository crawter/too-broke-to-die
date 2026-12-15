# Verification and evidence

This record describes checks for The Last Receipt on the retained Go/raylib
engine. Procedures are not executions. See `g0-baseline.md` for the designated
base revision, unexecuted checks, environment limitations and evidence boundaries.
The accepted Revision 4 direction and the task's binding digest govern the
campaign; inherited qualification identifiers are not a second campaign.

## Status rules

- **Pass** requires an executed procedure on an identified candidate, with all
  required parameter sets meeting the expectation and reviewable evidence.
- **Fail** means an executed check violated its expectation; retain the actual
  output, affected candidate and defect.
- **Skipped** means the check did not cover its requested case. A zero process
  exit with skipped tests is not a whole-track pass.
- **Blocked / unexecuted** means prerequisites or execution evidence are absent.
  Identify the prerequisite. Missing tools, a missing display and authored tests
  that nobody ran are not passes.

Record source revision, executable hash and content digest, date, executor,
OS/driver/hardware, settings and devices, fixture and steps, expected and observed
results, logs/assertions/screenshots/measurements, status, defects and reviewer.
Do not invent missing identifiers or measurements. Automated, display-free and
scripted results do not establish human playthrough or perceptual acceptance.

## Manifest command contract

Run from the repository root:

```sh
# Explicit authoring operation: writes content/manifest.json atomically.
go run ./cmd/tbtdcontent generate

# Read-only source/development inventory check; unfinished media is allowed.
go run ./cmd/tbtdcontent verify -mode development-proxy

# Read-only release delivery and rights check; release is the default.
go run ./cmd/tbtdcontent verify -mode release
go run ./cmd/tbtdcontent verify
```

Only `generate` writes the committed generated artifact. `verify` generates the
inventory in memory, compares canonical bytes byte for byte with the committed
file, and applies the selected validation. Stale, malformed or missing committed
bytes, missing/invalid final exports and invalid modes fail without repair.
The only mode names are `development-proxy` and `release`. An omitted `-mode`
means release; a present flag without a value, an empty value or an unknown value
fails. A bare command or unknown subcommand prints usage and exits nonzero,
without writing. Additional positional arguments are rejected.

`content.VerifyMode` is shared by the verifier and validation callers.
Development-proxy initially retains the inherited non-strict checks; release
retains the strict final-delivery and rights checks. These names are the stable
extension points for later asset-status validation. Desktop callers retain
their existing validation strength here; desktop asset-mode selection is not
implemented by this step.

`content/manifest.json` remains a committed generated artifact. Do not edit it
by hand or regenerate it to make a verification pass. The planned generation
owners, in order, are asset binding, audio integration, then release packaging.
Per-level authored data does not own the manifest. Packaging and qualification
must use release verification by default. Passing development-proxy validation
is not release acceptance, and passing release validation cannot certify artistic,
legal, linguistic, accessibility or perceptual quality by itself.

## Source checks and isolated tests

`scripts/check.sh` uses `verify -mode development-proxy`, never `generate`,
before formatting, vet, build, tests and race tests. It does not repair a stale
manifest. Only the qualification step runs that script in full. Its existing
module-tidy operation is separate from the manifest contract.

The narrow checks for this change are:

```sh
go build ./...
go vet ./cmd/tbtdcontent ./internal/tbtd/content ./internal/tbtd/simulation ./internal/tbtd/desktop/...
go test ./cmd/tbtdcontent ./internal/tbtd/content ./internal/tbtd/simulation
go test -race ./internal/tbtd/desktop/...
go test -count=1 -v ./tests/qualification
gofmt -l cmd/tbtdcontent internal/tbtd/content/manifest.go internal/tbtd/content/manifest_test.go internal/tbtd/simulation/mechanics_constants_test.go internal/tbtd/desktop/startup_test.go internal/tbtd/desktop/assets/assets.go internal/tbtd/desktop/audio/audio.go tests/qualification
```

The lane also runs its fast check. No execution of these commands is asserted
by listing them. Tests are discovered by `go test ./...`. Content and command
tests use isolated fixture bytes and temporary files, never the current
committed manifest as their expected truth. They test both modes, successful
canonical comparison, stale/malformed input, incomplete/invalid final delivery,
usage errors and non-mutation on success and failure. They never run the
generator in the repository. `go test` therefore does not require the committed
artifact to be current; the explicit verifier enforces that separate obligation.

The baseline recorder archives the designated revision and logs actual probe
outcomes, including failures and skipped native checks. Its valid-record test
passing is not G0 qualification. Display-dependent startup skips without
`DISPLAY`; it uses no replacement media and supplies no human acceptance.

## Qualification still required

Keep build, native startup, mechanics, full source checks, complete campaign
routes, recovery, asset acceptance, packaged offline behavior and performance
as separate tracks. Scripted session routes are not human playtests. Human
visual/directorial approval, independent reviews, reference-hardware timings
and an Astra comparison require their own identifiable evidence. No identifiable
Astra build is established. USD 4 and a 45–75 minute first clear (including
reading and ordinary retries) are targets, not measurements.

Finished generated artwork and its integration remain outstanding under the
accepted action/credential/handoff blockers; proxies do not close those gates.
Release-mode refusal while final media is absent must be recorded as such,
never as successful release qualification. Publication, uploads and spending
are not authorized by a source-check result.
