# The Last Receipt — qualification evidence

Record date: December 15, 2026. **G2–G5 are not accepted and final release qualification is not established.** This document records evidence boundaries and executable procedures, not a replacement creative plan. The Revision 4 PDD at `e194cd53ac8d` is unavailable in this checkout and was not read; the supplied accepted digest governs.

## Candidate and inherited evidence

The inspected starting HEAD is `5794973296f94e6277fc99487fad190516863b8b` (December 15, 2026), retaining the release work from `1b2bf083aa50f72fc752162f7c333366c5350843` over the dependency-joined tree `978928783217` and its renderer/menu integration. Its history includes the reconciled manifest tooling, campaign tint, simulation, content, authored levels, session, desktop/audio, persistence, packaging and qualification changes over `d85fe75f1c45`, plus the release fixtures and maintenance entrypoint. The candidate described here is that HEAD plus the maintained source changes below, **not a newly command-tested revision**. The unknown `68b4e5a` and `Cargo.lock` are not identities for any evidence here; this project uses Go modules.

Supplied predecessor reviews report approved changes and passing lane fast checks for world rendering, ledger menus, desktop runtime/audio, manifest tooling, qualification identity, accepted-export packaging and persistence compatibility. The packaging predecessor also attributes offline/profile-isolation execution to `aafbaf8de2cfe4d3c1f31984360dcc1068c2e032`. These are **attributed upstream results**, not new executions on the combined candidate. Display-dependent procedures, independent manifest generation/comparison, separate vet/race runs and the original check script are not established by those summaries.

The supplied prior-attempt handoff reports a passing lane fast check for the source snapshot retained in `1b2bf083aa50`, with six packages using cached results. That is attributed evidence, not a fresh run or a per-test skip inventory. The repository checks query returned no checks for this commit, so no exact command log, exit code or display-dependent result was available to inspect through that boundary. It supplies no evidence of manifest generation, separate vet/race execution, the original script, qualification or a production package.

The committed release work includes platform-support documentation, packaging evidence selection and fixtures, discoverable `release_verify_test.go` coverage in content, levels and packaging, and the explicit maintenance entrypoint with its isolated orchestration tests. Independent full-suite test commands retain uncached JSON events so later evidence can identify skipped procedures rather than infer execution from an aggregate pass. This continuation edits only `docs/release.md`, `docs/qualification.md` and `docs/verification.md` to record the verification handoff. Existing code and tests, the generated manifest, dependencies, mechanics and media are preserved. File/Git reads identify the starting revision, not a clean-tree attestation; retain the actual final revision, status/diff and complete source artifact with any execution results.

## Source checks and release evidence

The configured fast check prepares the pinned fonts, regenerates and verifies the manifest in development-proxy mode, and runs focused package tests and the startup smoke check. The post-merge full check runs the complete source suite. See [Verification and evidence](verification.md) for package selection, prerequisites and artifact ownership.

The start smoke check is distinct from native visual approval. Release-mode verification, independent byte comparisons, qualification and packaging require their own execution records. A source-check result does not establish those procedures, final-media delivery or representative performance.

[G0 baseline](g0-baseline.md) remains the baseline record, with its deviations intact:

- Designated technical base: `bd6125fd2ea5`; inherited lint-fixed candidate: `5405d4e3516207d5899773a2ed3dadf419526305`. Candidate results cannot qualify an isolated designated-base checkout.
- The G0 writer had no runner. It did not execute build, native startup, mechanics, formatting, vet, full lint or the full check. Its native probe skips without DISPLAY. G0 remains unaccepted.
- Upstream lint success was reported, but an independent manifest generation and byte comparison were not reported. That omission is not a pass. Qualification does not generate or repair the committed manifest.
- A source test, synthetic asset fixture, proxy frame or successful native constructor is not a human playthrough, visual approval, delivered final media or reference-machine measurement.

The qualification writer also has **no shell or command runner**. No build, test, formatter, linter, package, manifest verification, native process, full `scripts/check.sh`, gameplay capture or human review was executed by this writer. The installed-tool list is setup information, not an observed environment or measurement. Nothing below upgrades an unexecuted procedure to a pass. Lane results must be retained separately with the exact checked revision and logs.

## Candidate command ledger

Every row below is **unexecuted**: this writing environment exposes file/Git-reading and editing tools, not a shell. There is no observed exit code or output for any of these commands, no produced candidate archive and no candidate manifest byte comparison. Setup declarations are not execution evidence. The current overlay's lane fast-check result is pending outside this record; the prior attempt's reported pass above does not establish these command results, separate vet, race, script or native-display execution. Preserve the actual per-test skips from its logs.

| Procedure / exact command | Actual result on this candidate |
| --- | --- |
| `sh scripts/release-verify.sh --output /tmp` (alternative explicit maintenance entrypoint) | Unexecuted; writes no evidence until actually run. Its isolated fake-boundary tests do not execute the candidate commands. |
| `go run ./cmd/tbtdcontent generate` (once, after final inputs) | Unexecuted; `content/manifest.json` remains the inherited empty inventory. Never hand-edited. |
| `go run ./cmd/tbtdcontent verify -mode development-proxy` | Unexecuted; stale source bytes are not a match. |
| Retain generated bytes outside the checkout and `cmp` them with `content/manifest.json` after each verify invocation | Unexecuted; read-only behavior is covered by isolated tests, not an observed candidate comparison. |
| `go run ./cmd/tbtdcontent verify` (default release) | Unexecuted; must remain distinct from proxy verification. Proxy/missing media and unresolved rights remain release blockers. Do not report an anticipated rejection as an executed failure. |
| `go mod tidy` | Unexecuted; no generated dependency files edited by hand. |
| `find . -name '*.go' -type f -exec gofmt -l {} +` (nonempty output fails formatting) | Unexecuted. |
| `golangci-lint run ./...` | Unexecuted on the candidate; inherited lint-fix success is not this result. |
| `go vet ./...` | Unexecuted. |
| `go build ./...` | Unexecuted. |
| `go test -json -count=1 ./...` (full tests, uncached with per-test events) | Unexecuted here; discoverable coverage is described below, not claimed passed. The unchanged original script also invokes `go test ./...`. |
| `go test -race -json -count=1 ./...` (full race tests, uncached with per-test events) | Unexecuted. The unchanged original script also invokes `go test -race ./...`. |
| `sh scripts/check.sh` | Unexecuted, including every component above; no later component can be credited from a script that did not run or stopped early. |
| `sh scripts/qualify.sh --mode development-proxy --output /tmp` | Unexecuted; it also attempts release verification and release packaging independently. |
| `sh scripts/package.sh --mode development-proxy --output /tmp/receipt-development` | Unexecuted; no production candidate archive exists as evidence. |
| Native startup/first frame, installed native loaders and directed-world display probes | Unexecuted; when DISPLAY is absent the tests skip and the corresponding procedures remain unexecuted. No display availability was measured here. |

After generation, keep the inputs frozen. Record each command's real argv, status, output, source revision/overlay and generated manifest digest in the designated artifact store. Run the original checks independently as needed to record checks that an earlier failure prevented the script from reaching. The qualification runner continues its independent probes after failures, but its single script record is not a separate result for every internal command. No test invokes the full script or recursively runs the suite. Do not run image, font or cue-media production as part of release verification.

## Evidence ledger

| Track | Current evidence/status | Executable procedure and boundary |
| --- | --- | --- |
| Build | Unexecuted here | Runner records Go version/environment, kernel information, `go build -mod=readonly ./...`, a testable native executable and executable/committed-manifest SHA-256. A build is not startup. |
| Package entry/offline | Unexecuted here; upstream test result attributed above | `TestExtractedEntryOfflineAndProfileIsolation` builds the actual executable, extracts a controlled package and invokes its launcher with internet sockets denied by the Linux seccomp helper. Help must work; normal startup must acquire the isolated product profile and then **fail** at `GraphicsUnavailable` without a display. The subprocess failure is expected by this narrow test; it is not a successful native gameplay launch. The test uses isolated synthetic delivery fixtures, not accepted production media. |
| Native construction and first screen | Unexecuted; display-dependent | `TestNativeStartup` and `TestNativeQuayFirstFrame` skip when DISPLAY is absent. With a display, acquisition/draw/cleanup errors fail. A captured proxy frame is still not human approval of body rig, scale, interface or first gameplay screen. |
| Scripted first-level route | Unexecuted here | `TestPackagedCampaignQualification/quay…` runs `RunLanternQuay` on archive entries only: detach/replace, Freight, pending freeze, failed/mismatched/exact acknowledgment, interrupted certification, restart before K1, safe K1/K2 reading/rereading and normal atomic exit. |
| Scripted Act I | Unexecuted here | The same archive-backed continuous route runs L1 then L2–L5 in order. Freight, Deposit, Witnessed Act and Passage use the real session and physical geometry; reduced-limb recovery, Rook, its post-boss Passage, receiver/plate RF-12 and Ansel's authored off-screen departure are asserted by the existing route helpers. |
| Scripted Act II | Unexecuted here | The continuous route runs L6–L10: ticket-free clinic/hall exits, pumps, retryable failed/passing equipment-clock trial, archive documents, declaration, powered interlock, final receipt, sealed ending and restart. No elapsed test duration is a human duration. |
| Saves/recovery | Unexecuted here | Archive-backed route helpers probe failed and mismatched writes before exact publication. `verifyCampaignCrashCuts` restarts before installation and after installation without delivered acknowledgment at every unique save boundary of the completed route; interrupted certifications require fresh physical work. This models an already-installed successful result, not a failed filesystem write. `TestCampaignProposalsSurviveProductionCodec` passes each distinct physical-route proposal through the production codec and checks exact state, history and stable bytes. Persistence failure-injection tests separately cover failed writes/acknowledgments and tint rollback. Repeated certification is idempotent and conflicting payloads fail. Committed observations, receipts and checkpoints are compared after restoration; transient following and protection are not restored. The runner requests session/persistence race tests; no result is claimed here. |
| Body/RF-12/following/encounters | Unexecuted here | Simulation, session, content and level regressions are run as distinct procedures. Coverage details follow below; a test's existence is not execution evidence. |
| Accessibility | Automated properties unexecuted here; human readability unverified | Renderer/settings/audio tests check text and semantic state without an audio device, including muted captions, explicit perceiver, refusal cross, static save states, non-colour-only markers, reduced effects and 1280×720 layout bounds. Native readability and human visual approval remain separate. |
| Assets | Unexecuted here; final media outstanding | Asset/content/audio tests check explicit bindings, technical formats, font provenance and glyphs when present, missing/corrupt media and proxy policy. Tests that skip pending real fonts or FFmpeg remain unexecuted for those procedures. Proxies are not final media. |
| Release verification and package | Unexecuted here; predecessor reports stale manifest and final-media blockers | Runner executes read-only **default release** verification and release packaging independently. Nonzero exits are recorded as **fail**, not hidden as proxy successes. Explicit proxy verification/package results have their own records. Tests of rejection can pass while actual release verification fails. |
| Full source check | **Unexecuted** here | Runner invokes `sh scripts/check.sh` once, outside tests. No focused test or upstream fast-check report establishes that this command ran on this candidate. |
| Performance | **Unverified**, no representative run or reference machine supplied | No frame timing or observed FPS exists here. Optional actual presented-frame captures are reported separately as described below; 120 Hz simulation ticks and command durations cannot substitute. |

## Archive-backed route scope

`go test -v ./internal/tbtd/levels -run '^TestPackagedCampaignQualification$' -count=1` is discoverable by the normal fast check. It builds one real Linux x86-64 executable, creates a development-proxy package with `packaging.New`, writes the actual tar/gzip format, then reconstructs the session's filesystem solely from those archive entries. It validates the selected campaign and manifest again. There is no fallback to source content. All mutable profiles, executables and archive bytes are test-owned.

The source's committed manifest is verified read-only and its **actual** result is logged before creating the route fixture. To keep ordinary `go test` independent of stale committed bytes, a separate manifest is generated **only in memory over isolated inputs**. That package is an archive-selection test fixture, not successful production packaging of the committed candidate. The real production packaging command still fails on stale bytes. Its full dependency-notice collection is not claimed by the fixture, which includes the real Go notice. No manifest, WAV, Ogg, font, notice or provenance is written into the checkout by qualification tests.

The continuous session reuses the authored campaign helpers rather than implementing a substitute campaign or injecting prerequisite receipts. It checks the supplied screenplay, K1–K17 first-presentation order, seven ordinary receipts plus closing certification, two victories, nine exit checkpoints and the fixed sealed ending. Crash cuts use that same archive filesystem and the actual proposals from the route. The external progress-store fake is controlled test storage, not the production disk adapter; disk recovery is qualified separately by persistence tests. None of these sessions execute the packaged application or establish independent offline full-game play.

## Regression coverage retained and exercised by the runner

- **Body and reduced limbs:** `simulation/mechanics_constants_test.go`, movement, limbs, combat and projectile tests retain literal mechanic expectations. The campaign helpers perform safe dock replacement, reduced-leg ledges/retrieval, regeneration before required crossings and throws, and reset/retry after failed work. No mechanic is retuned by qualification.
- **RF-12:** `simulation/evidence_test.go` covers receiver and plate protection at regeneration start and completion, including proof settling on the completion tick. Attached/loose limbs, generation and holders/latches must survive. Exact attempt/proposal acknowledgment is required. Session and campaign tests retain protection through pending, failed and mismatched saves, clear it on exact acknowledgment, and retire reset/abandon bindings only after commit. Object interaction is not a bypass.
- **Following:** `content/complete_test.go` rejects following outside the two Passage tasks. `simulation/levelworld_test.go` and the Passage route helpers check the bound actor/gate/attempt, safe flood windows and termination on reset, abandon, failure, death and certification. Loft departure remains a placement, never following/pathfinding.
- **Encounters:** `simulation/levelboss_test.go` checks warnings, locked targets, active damage, all three phases, threshold interruption, relay actions (not distraction), physical restraint and exposure conditions, zero-health pending victory and durable defeat/restoration for both actors/equipment. Campaign helpers physically defeat Rook and the interlock and test pending save publication.
- **Evidence/disclosure:** `levels/screenplay_test.go` checks the actual session transcript, not just a catalogue inventory. Campaign assertions preserve Sol's perceived knock without a source/Ansel response; the clock certifies equipment intervals, not the old clearance, signature, consent or fire cause. The archive retains no ignition finding, Sol's admission and the original clearance; the ending stays the sale without a causal revelation or epilogue.
- **Presentation/accessibility:** `render/directed_test.go` checks all socket masks/asymmetries, first-frame rig/scale/interface, default proxy label, explicit asset resolution, minimum logical 1280×720 bounds, muted essential text/captions, static refused/pending/failed/saved signs, markers and reduced effects. Settings tests enforce the supported window boundary. Layout tests use an explicit measurement function and are not native glyph/readability approval. Actual display-dependent first-frame tests skip without DISPLAY; real-font glyph coverage skips only when its entire bundle is absent, failing partial/corrupt bundles.
- **Committed socket tint:** `campaign/regrown_test.go` covers optional-mask validation, proposal identity/digests, nil versus explicit zero and legacy omission. `session/level_transition_test.go` and `world_commit_test.go` cover each socket through acknowledged exit/restoration, checkpoints, services, bosses and closing, plus unsaved regrowth, failed/mismatched saves and exact retry. `levels/regrown_restart_test.go` crosses the real file codec/profile boundary for each socket; its held-poll case delays delivery after storage has succeeded, not a failed storage acknowledgment. `persistence/regrown_test.go` covers all 16 masks and failed/canceled write stages, exact retry and legacy bytes. A fully installed successful revision remains durable even if the UI has not consumed its result. These are available regressions, not executed results here; arbitrary process death during filesystem compensation is not demonstrated by controlled returned-error tests.
- **Assets/release:** content/command/packaging tests exercise default release, explicit proxy opt-in, stale/malformed manifest and missing/invalid image/audio/font exports without rewriting checked bytes. `TestCombinedRegistrationsRequireExplicitManifestRefresh` changes visual direction and adds synthetic audio/font registrations beside automatic cue/font requirements, checks stale rejection, then checks fresh bytes read-only. `TestArchiveManifestLoadsWithoutSourceOverlay` validates an actual archive selection through the installed loader, retaining byte-identical source/export provenance without a canvas or source overlay. `TestPackageRejectsCanvasRequiredAsRightsEvidence` refuses a handoff that would omit required evidence; licence-notice conflicts remain refused too. Packaging tests exclude reference-only/rejected/proxy images. Existing content and desktop installed-loader tests cover safe source metadata without canvas reads, noncanonical bytes, invalid exports/headers/notices/evidence, release-mode violations and fallback only for omitted sources. Isolated synthetic accepted images prove validator behavior, not acceptance of proxy art or delivery of final images.
- **Font handoff:** `TestVerifyFontAbsencePartialAndCorruption` distinguishes a wholly absent bundle from partial/corrupt bundles; controlled offline decoder tests exercise successful acquisition/verification with test-owned bytes. `TestBundledNotoSans` skips only when the whole real bundle is absent; an available bundle is verified and both faces decoded, with corrupt-copy failures asserted. No font or Ogg production is part of these release changes. Native font/readability and actual bundle execution remain unexecuted here.

## Runner and durable artifacts

For the full explicit generation/check sequence, the separate maintenance
entrypoint is `sh scripts/release-verify.sh --output /tmp`. Run it only after
finalizing inputs, instead of first invoking generate manually. It generates
once, freezes manifest bytes externally, compares them after both verification
modes, records each original check separately, then invokes the existing
qualification and development-package boundaries. Independent test/race runs use
`-json -count=1`, retaining every test event without successful-result caching;
the aggregate source script is recorded separately with its own unchanged argv. Failures remain failures;
unavailable commands and dependent comparisons remain unexecuted. Its
NUL-delimited argument files, logs, exit/status/time files, initial/final source
status/diff and manifest hashes are described in `docs/verification.md`.
The entrypoint and its tests are **unexecuted here**. Its tests substitute only
external commands and do not run the real check script or recursively run the
suite. Adding that executable procedure does not refresh the committed artifact
or supply any human/media/performance evidence.

The qualification runner itself remains read-only and never invokes generate.
From a **disposable checkout** with the module cache and declared native build prerequisites already installed:

```sh
./scripts/qualify.sh --output /tmp
./scripts/qualify.sh --mode development-proxy --output /tmp
```

Git metadata is optional for source archives. Supply `--revision <identified-source-revision>` when available; an explicit label is recorded as supplied, not independently verified. With neither Git nor an explicit revision, unrelated checks still execute and revision identity remains unavailable. The runner records `candidate.json` with independently calculated executable and runtime-inventory hashes. Performance captures are compared automatically with that candidate revision and both hashes; a mismatch or unavailable identity leaves candidate attribution unverified even when the capture's numeric target comparison passes.

The first command defaults to release. Proxy mode must be explicit and adds separate proxy checks; it never omits or relabels release failures. The runner attempts each independent command after a prior failure and exits nonzero if any started command fails or an executable cannot start. Each command has a finite budget. No tests execute this full procedure or recursively invoke `scripts/check.sh`; recorder tests use tiny external processes only. The inherited full check includes `go mod tidy`, so run on a disposable checkout and retain its source diff; manifest verification itself stays read-only. Qualification never invokes the manifest generator or media-production commands.

A uniquely named `receipt-qualification-*` directory is created beneath the selected existing parent, which must resolve outside the checkout (including through symlinks). Retain it in the designated CI/release artifact store with the source snapshot, untracked files if any, setup log and reviewer identity. It contains:

- `commands.jsonl`: revision/working-tree label, track, **exact argv**, combined output, status, explanatory detail, UTC observation/start times, elapsed nanoseconds and actual exit code. `null` exit code and absent start time mean the procedure did not start or is an in-process observation; `-1` denotes a signaled process, not a zero exit. Command wall time measures only that command.
- `go test -json` output is retained inside the corresponding command record. A zero exit with skipped tests or no matched test executions is recorded **unexecuted**, with passing-event count and skipped names, not a blanket pass. A failing exit remains a failure even if some tests skipped. Individual pass/skip/fail events remain available for narrower claims.
- `the-last-receipt`: independently identified build, if successful; its hash is recorded along with the committed manifest hash. It is not evidence that the packaged game ran.
- Optional release/development package outputs, only if their real packaging commands succeed. A failed command does not produce a success record merely because route fixtures worked.
- `performance.json`: explicit unverified status when no valid representative capture is supplied, or the original capture plus calculated results. Tests verify failed commands, missing executables, cancellation, signal exits, skips, no matched tests, observed output, timing fields and continuation after failure.

Do not paste generated logs into maintained source as proof of execution. This document is intentionally not automatically rewritten by tests or the runner. Independent human procedures are always emitted as unexecuted placeholders until separately performed; no automatic result confers milestone approval.

## Representative performance procedure

The provisional target is **60 FPS**. Actual representative performance is currently **unverified**. A display, identified reference machine and representative gameplay run were not available. No numeric frame timing/FPS in a unit-test fixture is a production measurement.

On the reference machine, retain the exact executable/content hashes and build revision/options. Record CPU, GPU, RAM, OS/kernel, graphics driver/window system, toolchain, display mode/resolution/refresh/VSync, input device/remapping, mixer/captions, text scale and reduced-effect settings. Play a representative active scenario (including combat and the busiest authored warnings/effects); identify level/section, warm-up, sampling interval, how monotonic **present-to-present** timestamps were captured, and any excluded intervals. Retain the raw capture, executor and date. Do not use scripted session tick rate, target FPS, menu idle time, total command time or human first-clear duration as presented-frame samples.

The runner can import that actual capture with `--performance /absolute/path/capture.json`. The JSON contract is `qualification.GameplayMeasurement`: required fields `revision`, `executable_sha256`, `content_sha256`, `build`, `reference_machine`, `hardware`, `software`, `display`, `input`, `settings`, `scenario`, `method`, `executor`, RFC3339 `observed_at`, and `frame_nanoseconds` (positive consecutive presented-frame intervals). Capture metadata describes its own measured build. The runner requires its revision, executable hash and runtime-content hash to match `candidate.json` before attributing performance to the candidate. The committed manifest hash is recorded separately; a stale committed file cannot supply the runtime content identity. Missing or mismatched identities leave attribution unverified, retaining the capture's statistics and separate target comparison. Importing JSON does not prove the run happened or independently authenticate its provenance.

The report retains every interval and metadata value and computes sample count, summed interval duration, mean, nearest-rank p95, worst frame milliseconds and `frames / summed seconds` FPS. It compares **mean presented FPS** against 60; a below-target capture is recorded as failure and makes the runner exit nonzero. A mean pass alone does not approve frame pacing or G5. Zero/negative/overflowing intervals, missing metadata, invalid hashes, malformed/trailing JSON and absent captures cannot become a performance pass. Invalid captures return an error and retain an unverified report with the reason. Reference-hardware results remain unverified until actual capture provenance is reviewed.

## Outstanding approvals and production

- G1 literary and directorial independent reviews: unexecuted. No separate professional role or review is claimed.
- G2 human body-rig/scale/interface/first-screen anchors and readable K1: unverified. No mass art or dependent variants are approved by a proxy or automated test.
- G3/G4 human Act I/Act II playthroughs and G5 independent full offline playthrough: unexecuted. Scripted routes alone do not pass these gates.
- Muted-audio human readability at the supported 1280×720 minimum, native display/input/device/audio approval and visual acceptance: unexecuted. Automated layout bounds are not human readability or a measured native-display result.
- Final generated images, accepted references, provenance/inspection and integration: outstanding; no authorized production credential or accepted image handoff is supplied. Proxy art is not accepted final media.
- Real Noto Sans: outstanding. The person offered `go run ./cmd/tbtdaudio fonts`; read-only verification is `go run ./cmd/tbtdaudio verify-fonts`. No font acquisition was run here.
- Real cue audio: outstanding, **no executor assigned**. Production command: `go run ./cmd/tbtdaudio generate -ffmpeg <path>`, requiring FFmpeg with libvorbis. The font offer does not assign WAV/Ogg production to the person. See the separate font/audio handoff READMEs; qualification generates neither.
- Astra comparison: unverified; no identifiable comparison build is available.
- Human first-clear duration: unverified. **45–75 minutes including reading and ordinary retries** is the design target, not a recorded result and never the duration of a scripted route. **USD 4** is the target price, not a measured or published selling price.

Final G5 acceptance still requires accepted final media, successful release verification, measured representative performance, the independent full offline playthrough and the required human/independent approvals. The runner deliberately does not output an overall milestone-pass claim.
