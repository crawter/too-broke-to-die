# G0 baseline — The Last Receipt

Recorded December 15, 2026. This is an evidence boundary, not a replacement creative plan or a claim that G0 passed.

## Candidate identity and authority

- Designated technical base: `hexforge/auto/1900eae1-desktop-lifecycle-a2`, revision `bd6125fd2ea5`.
- Inherited lint-fixed candidate: `hexforge/auto/df6aaf17-lint-fix-a1`, revision `5405d4e3516207d5899773a2ed3dadf419526305`. The inspected history places it immediately above the designated base.
- Historical G0 probe candidate: the working-tree changes over that lint-fixed revision. This is not the combined release candidate identified in `docs/qualification.md`. Probe logs identify their own HEAD and explicitly label the working-tree overlay; they are not evidence from an isolated designated-base checkout. Retain the lane's checked revision and source artifact with those logs. No later candidate pass backfills designated-base evidence.
- The Revision 4 PDD at `e194cd53ac8d` is unavailable in this checkout and was not read. Implementation follows the supplied accepted mechanics, manifest and qualification digest. The stopped `566cdd9fca37` implementation was not fetched or tested; its described qualifying recorder, tests and command interface are reimplemented here.
- The supplied lint handoff reports a passing fast check including full lint and content tests. That is attributed upstream evidence only. It does not report an independent generator run and byte comparison. This record does not upgrade that omission to a pass.

## Observations and executions

The writer has file and Git-reading tools but no shell or command runner. No build, test, formatter, lint, generation, verification or native probe was executed by the writer. The setup declares Go 1.26.0, golangci-lint 2.16.0 and Linux native development libraries; it does not provide a display server. Actual hardware, display, drivers and runtime tool versions have not been observed.

| Track | Designated base | Lint-fixed working candidate | Procedure and evidence boundary |
|---|---|---|---|
| Build | Unexecuted | Unexecuted by writer | `go build ./...`; `TestBaselineCandidateProbes/build` executes this on the candidate, records combined output and fails on nonzero exit. |
| Native startup | Unexecuted | Unexecuted by writer | `go test -v ./internal/tbtd/desktop -run '^TestNativeStartup$' -count=1`; an owned subprocess calls the real native constructor and closes acquired resources. Without DISPLAY the parent records unexecuted and skips. With DISPLAY any constructor, subprocess, timeout or close failure is a failure, not a skip or expected-success surrogate. |
| Mechanics | Unexecuted | Unexecuted by writer | `go test -v ./internal/tbtd/simulation -run '^TestRetained' -count=1`; also invoked by `TestBaselineCandidateProbes/mechanics`. Literal expectations pin retained values and timing boundaries; no simulation implementation is retuned. |
| Focused source checks | Unexecuted | Unexecuted by writer | `go vet ./cmd/tbtdcontent ./internal/tbtd/content ./internal/tbtd/simulation ./internal/tbtd/qualification ./internal/tbtd/desktop ./internal/tbtd/desktop/assets ./internal/tbtd/desktop/audio`; `TestBaselineCandidateProbes/vet` records only this command, not full lint or the full check script. |
| Manifest | Unexecuted | Unexecuted by writer; inherited artifact not regenerated | `go run ./cmd/tbtdcontent verify -mode development-proxy` compares existing bytes read-only. Isolated command/content tests cover the verifier without depending on the committed artifact being fresh. |
| Full source check | Unexecuted | Upstream fast-check success reported; current full check unexecuted | `scripts/check.sh` is not invoked from tests. Its formatter, lint, read-only verification, vet, build, tests and race steps require their own execution log. A focused vet pass does not pass this row. |

Run `go test -v ./internal/tbtd/qualification -count=1` to execute the three focused candidate probes, the read-only `TestBaselineFormatting` probe (`gofmt -l` on changed Go files) and recorder tests. Formatting output is a failure even when gofmt exits zero; no test formats the working tree. JSON records go to the test log, never maintained source. The recorder distinguishes commands that cannot start (unexecuted), started commands that fail (fail), and completed successful commands (pass). Recorder tests exercise real successful, failing and unavailable processes and round-trip their recorded statuses. Capture `go test -json` output in the lane's artifact store together with the checked revision, source snapshot and setup log; no generated report is committed as proof.

## Coverage and deviations

The retained-mechanics tests cover deterministic 120 Hz integration; both single-leg sides and no-leg actions; gravity, fall cap, jump forgiveness/buffering, release and drop; evade duration, immunity and cooldown; removal health/ground requirements and channel boundary; replacement and regeneration boundaries; arm-dependent melee damage, reach and phases; initial health and medical healing; projectile capacity, launch integration, arm availability, refill, impact categories and distraction/immunity; thrown-limb speeds, damage and flight limit; and interaction range and completion.

The native constructor probe is startup/acquisition/cleanup evidence only. It does not exercise the full process entrypoint, draw a first frame, run a campaign, prove readable presentation, or approve audio. Missing final fonts/art may prevent construction; if observed, preserve that error as a failure. The inherited content and identity remain baseline inputs, not the creative identity of The Last Receipt; their replacement belongs to campaign implementation.

G0 requires successful build, startup, mechanics and check evidence on the designated base. Those executions are not available here, so **G0 remains unaccepted**. Candidate probe results must not be attributed to the designated base. No historical unmerged probe is credited as evidence for either revision. Checks not represented by an executed probe remain unexecuted.

## Separate qualification tracks

- Human playthrough and first-frame/visual approval: unexecuted.
- Full-campaign and crash/recovery qualification: unexecuted; these mechanics tests do not qualify durable-commit recovery.
- Final image, font, audio, provenance and offline distribution acceptance: unexecuted/outstanding; synthetic fixtures are not delivered assets.
- Performance against the 60 FPS target: unverified. No reference machine, display, workload or timing measurement is available.
- Astra comparison: unverified; no identifiable comparison build is available.
- Human first-clear duration: unverified. The 45–75 minute design target includes reading and ordinary retries and is not inferred from test duration. USD 4 is a target price, not a measured or published price.

See [verification](verification.md) for read-only command semantics and the manifest handoff chain.
