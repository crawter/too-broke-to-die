# The Last Receipt — qualification

The checkout is playable in default asset mode with the committed pictures and
Noto Sans. Missing cue audio plays silently; delivered cues, pictures and fonts
are still validated. Source play, automated acceptance, strict release
verification, and distribution are separate boundaries. See [Verification and
evidence](verification.md) for the measured fast-check fallback and
[Linux distribution](release.md) for packaging policy. The [G0 baseline](g0-baseline.md)
is historical evidence for its identified revisions, not a result for the
pictured checkout.

## Executable coverage

| Procedure | What it establishes |
| --- | --- |
| `sh scripts/start.sh` | Builds the normal desktop entrypoint, runs it in default asset mode on Xvfb, sends keyboard confirmation on a clean local profile, waits for the first Quay save and checks clean shutdown. It also runs native renderer and display-setting probes and the desktop campaign replay. |
| `TestDesktopCampaignReplay` | Builds the same desktop entrypoint with an input-replay adapter available only under the `campaign_replay` build tag. It starts another empty profile in default asset mode, executes the continuous authored gameplay route, presents active sections with native textures, checks the delivered backdrop at each of the ten levels in order and presents the ending. The profile must contain the final seal, eight receipts, two victories and nine exit checkpoints. |
| `TestPackagedCampaignQualification` | Builds an executable for an isolated development archive, then runs the Quay and continuous ten-level session routes with only the archive's content. It checks delivered backdrop bindings under the default playback policy, the screenplay and the surviving progress at crash cuts. The route does not execute the archive's binary; this is not production packaging or installed native gameplay evidence. |
| `TestExtractedEntryOfflineAndProfileIsolation` | Uses controlled package fixtures and the actual extracted launcher with internet sockets denied. Help must work; ordinary startup must acquire an isolated profile and then fail with `GraphicsUnavailable` without a display. That expected failure does not establish native launch. |
| Textual layouts and native probes | Check picture bindings, bounds, proportions, menu focus, layout, readable text/caption states and selected native drawing behavior. Native probes without a display are skipped, not passes. Neither kind of test is a model review of composed frames at target size. |

The replay supplies commands after native input translation and controls when the
session can observe an actual disk-write result. It does not inject progress,
replace simulation, bypass save validation or require developer-proxy assets.
It samples native presentation instead of drawing at monitor refresh on every
scripted tick. The separate uninstrumented smoke test covers keyboard-driven
startup. Archive/session tests retain failed, mismatched and retried writes;
production persistence tests retain codec and profile recovery coverage.

The continuous route uses real collision geometry and all ten authored levels.
Its session assertions cover K1–K17 in order, Freight, Deposit, Witnessed Act and
Passage, reduced-limb retrieval and RF-12, Rook and interlock encounters, the
retryable equipment-clock trial, archive inspection and the fixed sealed ending.
Crash-cut tests exercise both sides of durable installation at each distinct
route save boundary. A controlled successful write whose acknowledgment was
not delivered is not the same as a filesystem write failure. Check execution
and skips must be established from actual logs, not from the existence of tests.

## Release verification and evidence

`go run ./cmd/tbtdcontent verify -mode release` checks the manifest read-only
against the current inputs under strict distribution policy. Pictures use file,
hash, geometry and binding checks; picture-rights records and human picture
sign-off are not required. Reference pictures do not ship as runtime art.
Noto Sans Regular/Bold retain the pinned provenance and unmodified OFL notice;
`go run ./cmd/tbtdaudio verify-fonts` verifies the bundle offline. Strict
verification and default packaging still require the authored audio exports
and their applicable handoffs. Default playback without them is not a proxy
run, a strict-verification pass, or a production-package result.

The read-only qualification runner never generates or repairs the manifest.
Its default mode runs release verification and packaging as independent probes;
explicit development-proxy mode adds separate records rather than relabeling
release outcomes:

```sh
sh scripts/qualify.sh --output /tmp
sh scripts/qualify.sh --mode development-proxy --output /tmp
```

For the explicit generation, manifest comparison, source checks and qualification
sequence, see `sh scripts/release-verify.sh --output /tmp` in
[Verification and evidence](verification.md). That maintenance entrypoint
intentionally generates once; the qualification and packaging commands do not.

The qualification output parent must exist and resolve outside the checkout.
The runner creates a `receipt-qualification-*` directory there. Keep that
directory with the exact revision/source snapshot, environment/setup record and
any independent review evidence. It contains:

- `commands.jsonl`: exact argv, timestamps, elapsed time, exit code, observed
  output and status. A check that did not start or did not run the required
  tests is unexecuted. A nonzero exit is a failure, not a skip or proxy success.
  Test JSON preserves individual pass, fail and skip events.
- `candidate.json`: executable, runtime-content and committed-manifest identities.
  An optional `--revision` supplies a label when Git identity is unavailable;
  it does not independently verify that label.
- The built `the-last-receipt` and any archives, only when their corresponding
  commands succeeded. An archive-backed fixture test is not a production archive.
- `performance.json`: an unverified result without a qualifying capture, or the
  capture and its calculated statistics with independent candidate attribution.

No command-level pass establishes all contained procedures if any of them were
skipped. Keep command records outside maintained application source. The fast
fallback is not evidence that `scripts/full.sh` has run on the same candidate.

## Representative performance

The provisional target is **60 mean presented FPS**. Scripted simulation ticks,
monitor refresh settings and command durations are not measurements of it.
Record actual present-to-present intervals on an identified reference system
with the executable/content hashes, revision/build, CPU, GPU, RAM, OS/kernel,
window system, driver, display mode, input and accessibility settings. Identify
active representative gameplay, including combat or busy warnings/effects,
the warm-up, sampling method, excluded intervals, executor and date.

The optional `--performance /absolute/path/capture.json` imports a
`qualification.GameplayMeasurement`. The runner preserves the original capture,
reports mean, nearest-rank p95, worst interval and `frames / summed seconds`,
and compares the result against 60 FPS. Invalid intervals, incomplete metadata
and absent captures cannot pass. An otherwise usable capture with nonmatching
candidate identities remains unattributed. A numeric target pass is not a
frame-pacing or general release approval.

No model review of the composed levels and menus, independent offline human
playthrough, or reference-machine performance result is implied by this
coverage. The 45–75 minute first-clear target and USD 4 target price are design
targets, not measured duration or a published price.
