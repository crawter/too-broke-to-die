# Verification and evidence

The Last Receipt targets Linux x86-64 and Steam. Automated source checks are not a claim of a finished campaign, accepted media, native-device qualification or Steam publication. The attached PDD revision 3, with the owner's corrections, defines the game and G0–G5 acceptance. The inherited engine still contains replacement content; see [G0 baseline](g0-baseline.md) for executed checks and deviations.

## Manifest generation is an explicit write

From the repository root:

```sh
go run ./cmd/tbtdcontent generate
```

For an isolated source inventory:

```sh
go run ./cmd/tbtdcontent generate -root /path/to/source-inventory
```

Generation reads validated authored registers and fingerprints supplied files, then atomically replaces `content/manifest.json`. It prints counts of missing exports, unresolved final statuses and rights reviews to stderr. Generation does **not** make missing media final or qualify a release. No subcommand means an error, not implicit generation. An invalid catalogue leaves the existing artifact in place.

Only sequential content integration owns generation of the maintained artifact: art integration, then audio integration, then release integration. Parallel asset work must not regenerate it. Tests generate isolated artifacts in test-owned temporary directories, never in the working checkout.

## Read-only verification modes

Development must explicitly allow proxies:

```sh
go run ./cmd/tbtdcontent verify -mode dev-proxy
```

Release must require final delivery:

```sh
go run ./cmd/tbtdcontent verify -mode release
```

Both commands support `-root /path/to/source-inventory`. The inherited inventory includes fingerprints of authoritative campaign Go sources as well as content data; that root must include those sources. This is source-inventory verification, not independent qualification of an executable-only distribution archive.

Verification reads the **existing** `content/manifest.json`. A missing artifact is an error. It compares parsed metadata against an in-memory expansion of the authored registers and measured source/export files; it does not install that expansion, create temporary manifests, normalize JSON or repair stale hashes. Success and failure leave all input files, modes and modification times unchanged. The command fails on malformed/oversized/non-UTF-8 JSON, duplicate or unknown fields, wrong field spelling, invalid metadata, dangling references, missing previously fingerprinted exports or changed bytes.

- `dev-proxy` allows explicitly unfinished assets (`final: false`) and absent media when their absence is represented in the stored inventory. It still rejects stale/forged metadata, bad delivered formats and changes to previously recorded exports. An absent final export is not silently replaced by a proxy file.
- `release` also requires final status, delivered source and primary/additional exports, validated media headers, resolved handoff/loop/transition metadata, complete provenance and reviewed rights evidence with required licence notices. Non-final/proxy records are rejected even when their files exist. The inherited catalogue is deliberately **not release-ready**.
- `final` is the inherited delivery-status field, not proof of visual quality. Technical verification cannot detect a misleadingly labelled artistic proxy or certify authorship, licence suitability, production quality or human approval. Production acceptance remains separate.

The verifier never treats generating a fresh artifact as evidence that the stored artifact was valid. If verification fails, investigate the mismatch; regenerate only as an intentional integration action after the underlying inputs are correct.

## Source checks

The full qualification command requires an explicit mode:

```sh
scripts/check.sh dev-proxy
# Only for a candidate with all final exports and acceptance records:
scripts/check.sh release
```

The script verifies dependencies with `go mod tidy -diff` and verifies the stored manifest without rewriting either. It then checks formatting, vets, builds, tests and runs race tests. It does not generate the manifest. Do not run the full script for every implementation change; the full run belongs to qualification.

For the manifest and mechanics packages, the narrow implementation checks are:

```sh
gofmt -l cmd/tbtdcontent/main.go cmd/tbtdcontent/main_test.go \
  internal/tbtd/content/content.go internal/tbtd/content/manifest.go \
  internal/tbtd/content/manifest_test.go internal/tbtd/simulation/pdd_baseline_test.go
go build ./...
go vet ./cmd/tbtdcontent ./internal/tbtd/content ./internal/tbtd/simulation
go test ./cmd/tbtdcontent ./internal/tbtd/content ./internal/tbtd/simulation
golangci-lint run ./cmd/tbtdcontent ./internal/tbtd/content ./internal/tbtd/simulation
git diff --check
```

The command tests build the actual CLI once in a temporary directory and exercise explicit generation, both modes, missing artifacts/exports, altered exports and invalid metadata. They snapshot every fixture file's bytes, permissions and modification time to prove that verification does not write on success or failure. Content tests additionally use complete synthetic delivery fixtures to establish release-mode success and rejection of proxy records, changed/missing primary, source and additional exports, and forged digests. Those synthetic fixtures are tests, not production assets or rights evidence.

The simulation regression file pins independently specified movement/body/channel/projectile/interaction values through observable ticks and tests all four service families and boss save acknowledgment. Inherited focused tests cover further mechanics; the comparison and gaps are recorded in the baseline report. Run race tests for any concurrent packages changed. Display-dependent checks must either run with a real display/Xvfb or explicitly report their unexecuted portions.

## Evidence rules

- **Pass:** the identified command/scenario ran and met its specified assertions. A source test pass is not a manual gameplay pass.
- **Fail:** execution contradicted the expected result; retain the command, outcome and candidate identity.
- **Blocked:** a required prerequisite is absent. Blocked is not pass.
- **Not run:** no execution evidence exists. Not run is not pass.

Record source revision and local delta, commands and exit status, environment limitations, observed result and remaining checks. For playable candidates also record executable/content hashes, hardware, driver/display, settings, device, route and actual duration/frame-time measurements. Unit-test or scripted time is not human first-clear time. G5's comparison requires an identifiable actual Astra build under comparable conditions; otherwise it remains unverified. No such comparison or human playthrough is claimed here.
