# G0 baseline

Recorded 2026-12-13 UTC. **The automated baseline ran; G0 is not a native-gameplay pass.** The engine builds and its requested tests pass. Native startup failed without a supported display. The PR #49 integration findings and the differences below remain review inputs, not fixes or silently approved tuning.

## Source and procedure

The requested base is `hexforge/auto/1900eae1-desktop-lifecycle-a2`, full revision **`bd6125fd2ea541479ab70f9a277b5b853a00969f`** (PR #49 head). The initial supplied checkout was README-only `d981c4c68bcb9e4b11a29ec71076e359f6d4ba7d`; its prerequisite failure was reported. Following the instruction to continue, the locally available requested revision was applied without fetching or reconstructing the engine. Command containers do not preserve branch/HEAD changes, so the delivered files contain that base plus the local delta listed below; the baseline command used the named revision as HEAD inside its disposable container.

Before engine edits, the baseline command selected that exact source in the disposable container and created the required unchanged copy:

```sh
git checkout -f -B baseline-source bd6125fd2ea541479ab70f9a277b5b853a00969f
mkdir -p /tmp/tlr-g0-baseline && git archive HEAD | tar -x -C /tmp/tlr-g0-baseline
git rev-parse HEAD
cd /tmp/tlr-g0-baseline
```

`git rev-parse HEAD` printed `bd6125fd2ea541479ab70f9a277b5b853a00969f`. All baseline commands in the next table ran in the archive copy, not in the edited tree. The archive excludes Git metadata and the local report. In particular, the inherited content test's generator could only rewrite the copied manifest.

The setup provided Go **1.26.12**, Linux x86-64, a C compiler and the raylib native development dependencies. A subsequent environment command confirmed `go version go1.26.12 linux/amd64`, `Linux x86_64`, and unset `DISPLAY` and `WAYLAND_DISPLAY`. `xvfb-run` was unavailable. These are sandbox observations, not reference-hardware performance data.

Read before execution: the base README, `scripts/check.sh`, `docs/verification.md`, the manifest command/validator, the attached PDD §§2.1–2.9 and §§11–12, and PR #49's description and open findings. The base provides no Makefile, Taskfile, package scripts, CI workflow or `.golangci.yml`; the short commands are Go's package-scoped checks. The full check script is reserved for qualification.

## Unchanged-tree commands and actual outcomes

| Command | Exit / observed result |
| --- | --- |
| `git rev-parse HEAD` | 0; exact requested revision above. |
| `go build ./...` | 0; successful compilation/linking. |
| `go vet ./cmd/tbtdcontent ./internal/tbtd/content ./internal/tbtd/simulation` | 0; no diagnostics. |
| `go test ./internal/tbtd/simulation ./internal/tbtd/campaign ./internal/tbtd/persistence ./internal/tbtd/session` | 0; simulation 53.305 s, campaign 2.087 s, persistence 9.554 s, session 13.445 s. These are test-command timings, not game duration. |
| `go test ./internal/tbtd/content ./cmd/tbtdcontent` | 0; content 28.738 s; the inherited command package had no test files. |
| `go test -race ./internal/tbtd/session ./internal/tbtd/desktop` | 0; session 68.497 s, desktop 32.261 s. No race reported in executed tests; this does not cover a running native frame loop. |
| `go build -o tbtd ./cmd/tbtd` | 0; native executable built in the temporary copy only. |
| `XDG_DATA_HOME="$(mktemp -d)" timeout 15s ./tbtd --windowed` | 1, **not a timeout**. Raylib 6.2 began initialization, GLFW reported error 65550, `Failed to detect any supported platform`, followed by platform initialization failure. The application reported `GraphicsUnavailable` and a diagnostic-log location. No playable frame or successful native shutdown was observed. |
| `XDG_DATA_HOME="$(mktemp -d)" timeout 15s xvfb-run -a ./tbtd --windowed` | Not run: `command -v xvfb-run` found no executable. No Xvfb success is inferred. |

The baseline wrapper continued after each command, printing its exit status. The wrapper's overall exit 0 does **not** turn the native startup exit 1 into a pass. No display, audio-device, input-device or GPU performance qualification ran.

## PR #49 findings rechecked as review inputs

The PR record names incomplete native orchestration rather than a completed integration. Its race-test omission was addressed by the baseline execution above, but a passing display-free test does not close the runtime findings.

| Review input | Source/test observation at the requested base | Disposition |
| --- | --- | --- |
| Input polling | `desktop/desktop.go:380` calls `rl.PollInputEvents`; `:475` calls `rl.EndDrawing`. The PR reports double polling and lost wheel pulses. | Both calls remain. Actual event delivery through the native frame loop was not exercised; do not declare polling fixed or qualified. |
| Scene loading | `desktop/desktop.go:312` constructs `session.New`, not `NewWithScenes`. | PR's scene-less composition finding is corroborated by source. Session scene tests do not establish desktop scene wiring. |
| Audio recovery | `newWithNative` returns on the error from `audio.New` (`:127–129`). `runFrames` returns errors from load-group/update operations (`:455–462`). | Source corroborates the early-exit paths. Silent continuation/retry orchestration is not established. |
| Settings recovery | `updateSettings` clears the pending ID and returns a failure code (`:505–510`); the frame loop returns that error (`:437–438`). | Failure does not remain in a responsive recovery loop on these paths. Successful settings tests are not failure/retry qualification. |
| Profile-lock cleanup order | `Program.close` joins the writer and closes the store before mixer, renderer, cache and window (`desktop.go:716–737`). `persistence.Store.finish` closes the profile lock (`persistence.go:354`). | Source corroborates profile-lock release before native cleanup. The existing renderer-before-window test does not prove profile ownership through all native cleanup. |
| Native acquisition fault coverage | `TestNativeCompositionRejectsMissingFinalFonts` reaches a missing-font rejection using a recording window. Other tests cover filesystem rollback and window acquisition/apply/close. | Passing tests establish those injected boundaries only. Texture, renderer and audio acquisition failures after successful final-font loading remain unexercised by that test. |
| Repeated window-close handling | `runFrames` uses `closeNow && !closeSeen` (`:381–383`). | Real repeated close requests after cancellation/confirmation were not exercised. Unit tests for repeated `Program.Close` are a different property. |
| Storage-error presentation | PR explicitly reports it incomplete; session/render recovery tests exist, but native startup never reached a frame. | Native storage-error presentation remains unverified. Do not infer it from source-only rendering tests. |

These desktop issues are recorded for the recovery work, not broadened into runtime changes here. Windows or other platform checks were not added: only Linux and Steam are in scope.

## Mechanics comparison with PDD §§2.1–2.9

“Covered” below means source comparison plus assertions in the executed simulation/campaign/persistence/session tests, not human play or native-device observation. `pdd_baseline_test.go` adds independent literal expectations through public tick/view boundaries and real combat/service actions; existing focused tests retain additional coverage. No source parameter was tuned.

| Contract | Applicable values and behavior compared | Evidence / result |
| --- | --- | --- |
| §2.1 body capabilities | Two/one/zero legs: run **320/230/120**, jump **760/620/0**, evade **650/440/0**. Arms and legs independently gate their capabilities. | Covered by `TestBodyCapabilityBaseline` and inherited all-mask movement/limb tests. Actual movement, jumps, evades and melee are exercised, not merely constant-to-string mappings. |
| §2.1 jump, gravity and determinism | **120 Hz** fixed integration; jump buffer **15** ticks; forgiveness **12** ticks (allowed at age 12, rejected at 13); one jump per contact; release cap **280**; gravity **2200**; downward cap **1000**. Invalid ticks do not mutate state. | Covered by `TestMovementTimingBaseline`, `TestJumpArcReleaseAndNoDoubleJump`, `TestForgivenessAndBufferedLanding`, `TestMotionDeterminismAndInvalidInput` and combat/limb rollback tests. Buffer is usable at age 14 and expires at 15. |
| §2.1 drop and evade | Down+jump excludes a marked one-way platform for **22** ticks. Evade lasts **22**, ordinary immunity the first **15**, cooldown **78** starting on launch; requires a leg, free action and expired cooldown; solid cover and lethal volumes still apply. | Covered by timing/capability baseline tests, inherited action-priority tests, `TestEvasionCooldownWallImmunityAndLethal`, `TestLethalChecksCommittedTravel` and `TestCrusherIsLethalDuringEvasion`. |
| §2.1 action control | Attacks limit running to **80%**; interaction/removal/hurt/death block horizontal input. Existing velocity brakes toward zero rather than being instantaneously erased. | Source: `movement.go` action/velocity branch. Inherited action/combat movement tests cover committed movement and cancellation. Instant stopping was not substituted for the existing solver. |
| §2.2 sockets/removal | Four independently selectable sockets; stationary grounded removal **350 ms = 42 ticks**; requires health **>8**, costs **8**; loose object and automatic carry if an arm remains; pain/blood/capability events. | Covered for all sockets by `TestLimbChannelsBaseline`, health 8/9 boundaries, `TestRemovalRejectionAndDamageBoundary` and `TestLimbOrderedEdgesWithinOneTick`. |
| §2.2 replace/regenerate/interruption | Matching empty-socket replacement **400 ms = 48 ticks**. Held regeneration **1500 ms = 180 ticks** restores limbs, clears loose/carried state, advances generation and does not heal; full-body regeneration is refused. Interruption cancels channels. | Covered by channel baseline and inherited replacement/regeneration interruption/stale-generation tests. Completion and damage on the same tick use the existing completion-before-damage ordering; damage before completion cancels. RF-12 evidence-specific refusal is absent, as described below. |
| §2.2 plate weight | Settled loose limbs weigh plates; airborne/carried/stale objects do not. Retrieval and regeneration remove weight. | Covered by `TestLimbProjectileBaseline`, `TestRegenerationRemovesPlateWeights`, `TestPlateWeightsLatchesAndRegeneration` and retrieval tests. A previously latched receptor is a separate persisted-in-attempt flag, not continued physical weight. |
| §2.3 melee | Windup **15**, active **10**, recovery **30** ticks, or **36** with no arms. Two/one/zero arms: damage **22/16/10**, reach **48/48/32**. Solid cover blocks; one hit per target per attack. | Covered by body baseline through actual damage and phase boundaries, `TestMeleeArmsAndPhases`, `TestStrikeReachHeightAndFacing` and `TestMeleeDoesNotCrossSolidCover`. |
| §2.3 health, civilians, enemies and hit order | Maximum health **100**; medical pickup **25**, retained at full health. Protected civilians can be incapacitated. Melee/ranged enemies telegraph and recover. Releases precede deterministic hit resolution. | Covered by `TestHealthAndThrowRefusalsBaseline`, pickup/damage-order/civilian tests, enemy timing tests, `TestThrowReleaseAndDamageOrdering` and same-tick defeat/release tests. Adult identity remains authored/narrative content, not a new age mechanic. |
| §2.4 counted throws/refill | Capacity **5**; requires arm and portion. Throw windup/active/recovery **12/6/30**; speed **600**, gravity **1400**; preview and real integrator agree. Unlimited station refill **180 ticks**; pickup adds **1**, retained at full capacity. Empty/no-arm/not-at-station refusal paths consume nothing. | Covered by resource/refill/refusal baseline tests and inherited capacity, exhaustion, refill-interruption and preview tests. Station presence/reach refusal is covered by `TestFecesRefillAndInterruption`. |
| §2.4 target effects | Regular-enemy damage **8**; distraction **144** ticks followed by **240** immunity. Receptor accepts bound impact; machinery blocks. Source stop **240**, cooldown **480**. Exposed boss damage **8**, stagger **30**; protected boss rejects. | Covered by `TestProjectileTargetsBaseline`, `TestFecesEnemyDistractionAndImmunity`, `TestFecesTargetsAndBossRecovery` and boss impact tests. **Deviation/ambiguity:** only stagger, not damage, is limited to once per recovery; see below. |
| §2.4 floor mark/footing | Non-damaging surface mark lasts **480** ticks. Existing footing behavior is a bounded slip, not damage. | `TestResourceFlightBaseline` checks lifetime against the actual impact tick. `TestSlipAndPropBounds`, `TestReactionCooldownRecoveryAndPitLip` and enemy reaction tests pass. Source uses a 42-tick slip at forced speed 180, 120-tick actor immunity, 240-tick same-source cooldown and a 32-unit lethal-edge exclusion; these are measured/source-pinned footing semantics, not new balance. |
| §2.5 limb projectile | Arm/leg speeds **650/600**, gravity **1600**, preview arc length **600**, flight timeout **240** ticks; arm/leg damage **25/35**; one terrain bounce at **35%** speed; marked receptor latching. | Covered by `TestLimbProjectileBaseline`, inherited flight-timeout, preview/sweep, limb-damage and authored-paddle tests. **Literal-spec difference:** a target hit does not immediately settle the limb; see below. |
| §2.6 interaction selection | Single input, range **48**; carried socket first, protected adult next; other service/loose/prop/refill candidates selected by distance with deterministic facing/ID ties. | Covered by `TestInteractionHoldBaseline` at 48/48.01 range, `TestInteractionSelectionBoundariesAndPriority`, `TestNoArmInteractionAndCivilianPriority` and carried-socket/refill priority tests. |
| §2.6 holds and props | Default hold **36** ticks with visible progress; movement, damage, release or leaving range cancel. Visible refusal preserves resources (grounded/weighted/threat/busy). Walking pushes props; prop/settled limb weights can enable a latch. | Covered by interaction baseline, inherited completion/interruption/threat tests, real-push tests and plate/latch tests. Authored moving interactions are an existing explicit exception to stationary holds, not a new mechanism. |
| §2.7 service lifecycle | Console completed hold; accept/reset/abandon; one active attempt; push-to-target, escorted passage with plate/gate/hazard, limb-to-receptor then switch, timed record then projectile strike. Status vocabulary `available`, `blocked`, `active`, `evidence_ready`, `pending`, `attempt_failed`, `certified`; evidence must precede certification hold; pending freezes; reset retains living player. | All four families covered by `TestServiceEvidenceCommitBaseline` using real action helpers, plus inherited console, reset, failure, privacy-order and rescue-hazard tests. Status production paths remain in `services.go`; no fifth family is introduced. Following remains bound to the active rescue actor and latched gate (`rescue.go`). |
| §2.8 durability/receipts | Validated authored catalogue; prepare does not persist; accept/reset/abandon/certification/boss proposals publish only after exact save acknowledgment. Receipt includes evidence, attempt, ordinal and consequence; retry is idempotent; conflicting payload refused; prerequisites gate acceptance; accepts/resets advance attempt; batch triggers emergency; ending rejects mutation. | Service/boss baseline save tests plus inherited campaign ordering/certification/recovery, persistence lost-ack/restart and session commit/freeze tests passed. These test the engine's inherited catalogue, not the new seven-ticket campaign. Catalogue/batch size is content slated for replacement. |
| §2.9 bosses | `dormant`, `telegraph`, `active`, `recovery`, `transition`, `pending`, `defeated`; protected except exposed recovery, with required relay protection. Targets lock once at telegraph end. Three phases; thresholds interrupt attacks. Zero health becomes pending, freezes combat, then saved acknowledgment publishes defeat; restored defeat stays defeated. Prerequisites, arena entry and post-victory closing hold. | Covered by protection/save baseline tests and inherited timing/target-lock/all-phase/threshold/relay/victory-restoration/closing tests. Current arena entry uses embedded geometry (`bosses.go`); this needs authored binding under RF-01, not balance changes here. |

### Deviations and limits to carry forward

1. **RF-12 is not present.** `startLimbChannel` refuses full-body regeneration but does not check unsaved evidence. `advanceLimbActions` clears all loose objects on regeneration. Existing plate-weight tests demonstrate weight removal, while paddle-latch tests demonstrate that an already-latched flag survives regeneration. These are different states; neither establishes the required evidence-protection refusal at start and completion. That correction belongs to the regeneration-refusal work, not to a fabricated G0 pass.
2. **Boss repeated-hit semantics differ from a literal “once per recovery” reading of §2.4.** `fecesImpact` applies 8 damage on each exposed hit and gates only the 30-tick stagger by recovery ID; `bossImpact` likewise bounds stagger. Inherited `TestBossThrownImpactsRespectProtection` explicitly expects two simultaneous exposed shots to deal 16 total damage, and `TestFecesTargetsAndBossRecovery` expects a second hit to deal 8 with zero additional stagger. No unapproved damage change was made.
3. **A limb is not immediately settled on every impact (§2.5).** A projectile-target impact clears damaging state but continues flight; first terrain impact bounces and second terrain impact (or the 240-tick limit) settles it. Source: `advanceLimbProjectiles`. Settled-only plate weighting is preserved. This distinction must not be hidden by presentation or by a regression test that assumes instant settlement.
4. **Inherited content is not the new campaign.** The base catalogue and validation retain 100 credit-producing deeds, four institutions/bosses, 16 batch emergencies, NAR-01–12 and the old ending stages. Source, English catalogue, seven tickets, two encounters, L6/L8 checkpoints and the single ending still need the agreed data-driven campaign work. Passing inherited tests is not a completed Last Receipt playthrough.
5. **RF-06 was a verified defect:** the inherited script ran `go mod tidy` and the implicit generator, and `TestGenerateManifestArtifact` rewrote the working checkout. The manifest split below addresses that behavior without accepting the missing media. No final export or rights review has been invented.
6. **Native integration remains incomplete:** the PR review table above and missing final-font rejection prevent treating the display-free source results as a functioning native game. The real no-display launch stopped at graphics initialization, before fonts/audio/frame behavior could be observed.

## Manifest change and post-edit evidence

The local implementation delta against the requested base is limited to:

- `cmd/tbtdcontent/main.go` and `main_test.go`: explicit `generate` versus `verify -mode dev-proxy|release`, root-confined atomic generation, real CLI tests in temporary inventories.
- `internal/tbtd/content/manifest.go` and `manifest_test.go`: stored-artifact reader/validator, named modes, success/failure immutability tests, complete synthetic final-delivery fixtures and missing/altered/proxy/invalid metadata rejection.
- **Outside the forecast:** `internal/tbtd/content/content.go`: share exact-field/duplicate-key validation while allowing the generated manifest's nullable pointer/slice fields and Go's untagged exported JSON field names. Authored document null rejection remains unchanged; its package tests pass.
- `internal/tbtd/simulation/pdd_baseline_test.go`: observable mechanics and save-boundary regression tests, without production tuning.
- `scripts/check.sh`: require an explicit verification mode, use `go mod tidy -diff`, never generate/repair the manifest.
- This report and `docs/verification.md`.

A recursive comparison to a fresh archive of `bd6125fd2ea5` reported exactly those nine paths as different/new. The rest of the delivered engine is the requested base. The maintained manifest was **not regenerated**.

Executed post-edit checks (all on the restored tree plus the implementation delta):

| Command | Actual result |
| --- | --- |
| `gofmt -l cmd/tbtdcontent/main.go cmd/tbtdcontent/main_test.go internal/tbtd/content/content.go internal/tbtd/content/manifest.go internal/tbtd/content/manifest_test.go internal/tbtd/simulation/pdd_baseline_test.go` | 0; no output after formatting. |
| `go build ./...` | 0. |
| `go vet ./cmd/tbtdcontent ./internal/tbtd/content ./internal/tbtd/simulation` | 0. |
| `go test ./cmd/tbtdcontent ./internal/tbtd/content ./internal/tbtd/simulation` | 0; one uncached implementation run recorded command 10.703 s, content 51.112 s, simulation 57.299 s; a subsequent final recheck also passed. |
| `go test ./internal/tbtd/campaign ./internal/tbtd/persistence ./internal/tbtd/session ./internal/tbtd/desktop ./internal/tbtd/desktop/assets ./internal/tbtd/desktop/audio ./internal/tbtd/desktop/render ./cmd/tbtd` | 0 for all eight direct-consumer/entry packages. Their display-free results do not imply that display-dependent portions ran. |
| `go run ./cmd/tbtdcontent verify -mode dev-proxy` | 0; `manifest verified (dev-proxy); no files written; manual qualification not implied`. |
| `go run ./cmd/tbtdcontent verify -mode release` | 1, expected rejection of inherited unfinished delivery: `COMP-DECODERS: content invalid: rights evidence review is not complete`. This is **not** a release pass. Complete synthetic fixture tests separately exercise successful release verification and missing exports/proxy rejection. |
| `sha256sum content/manifest.json` before and after both verification modes | Identical: `7cca8d71d10bfed6f987ec26daeb1778ccf1fc39859cf64286855e93d7b35ef9`. CLI tests also compare every fixture file's hash, mode and mtime after successful/failed verification. |
| `sh -n scripts/check.sh` | 0. |
| `git diff --check` | 0. The delivered source includes newly restored files; temporary archive comparison and explicit formatting checks supplement this tracked-diff check. |
| `golangci-lint run ./cmd/tbtdcontent ./internal/tbtd/content ./internal/tbtd/simulation` | 1: nine inherited staticcheck findings, reproduced unchanged on a separate archive of the exact base. No new finding was reported. Details below. |

The linter also ran on the unmodified base archive after discovering the findings: seven QF1003 tagged-switch suggestions in `content/campaign.go:250`, `content/geometry.go:1474`, `content/manifest.go:505,605`, `simulation/emergencies.go:244`, `simulation/recruitment_test.go:851`, `simulation/services.go:588`; two SA4000 expressions with stateful `bits.take` calls in `content/manifest.go:1000,1024`. Local insertions shift the four manifest locations to 517, 617, 1012 and 1036. These unrelated source lines were not rewritten or suppressed. No repository lint configuration or CI workflow exists in the base; the installed linter's defaults were used without weakening them.

No concurrent runtime package was changed relative to the requested base. The baseline session/desktop race run remains recorded above; no race pass is claimed for native execution. The full `scripts/check.sh` command was intentionally **not run**, as requested; qualification owns it.

## Unexecuted acceptance

- Successful native startup and normal window exit, repeated close requests, real input polling, scene integration, device recovery and storage-error presentation: **unverified**, because the attempted native launch failed at graphics initialization and Xvfb was unavailable.
- Physical controllers, audio-device behavior, real-display readability, production font/art/audio acceptance, complete campaign playthrough, 45–75 minute human first-clear duration and reference-hardware frame timing: **not run**. Automated tick tests are not substitutes.
- G2–G5 and the comparison with an identifiable actual Astra build: **not run**. No Astra build was used or substituted.
- Steam publication/account/upload: not performed and not authorized by this change. No platform beyond Linux/Steam was introduced.

The source baseline and RF-06/test foundation are available to the dependent work. Native defects, literal-spec differences and the missing production/gameplay evidence remain explicit; none is promoted to a pass by this report.
