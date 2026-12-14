# G0 baseline

Recorded 2026-12-14 UTC, continuing the supplied draft. **The automated baseline ran; G0 is not a native-gameplay pass.** The engine builds and its requested tests pass. The no-display launch failed; a subsequent rootless Xvfb/Mesa run successfully initialized native graphics, then the application rejected the incomplete content inventory and closed the window during startup rollback. Missing display support is no longer the blocker. The PR #49 integration findings and the differences below remain review inputs, not fixes or silently approved tuning.

## Continuation recheck

On 2026-12-14 UTC the continuation started at `2bdae510bd2d856df5cb4cbce716ea2ad3fb5647`, on `hexforge/auto/6db55bc3-g0-baseline-a3`, retaining the supplied implementation rather than rebuilding it. The sections below retain the earlier draft/engine execution record; their revision IDs and timings are historical, not results attributed to this continuation. A fresh `git diff --stat bd6125fd2ea541479ab70f9a277b5b853a00969f` again showed only the same nine paths. PR #49 and the relevant R3/R4 mechanics and acceptance sections were reread.

Before this continuation's first edit, each command group recreated the unchanged tree with `mkdir -p /tmp/tlr-g0-baseline && git archive HEAD | tar -x -C /tmp/tlr-g0-baseline`. `git rev-parse HEAD` printed the full `2bdae510bd2d856df5cb4cbce716ea2ad3fb5647` revision. Checks ran inside that copy:

| Command | Observed result |
| --- | --- |
| `go build ./...` | Exit 0. |
| `go vet ./cmd/tbtdcontent ./internal/tbtd/content ./internal/tbtd/simulation` | Exit 0; no diagnostics. |
| `go test ./internal/tbtd/simulation ./internal/tbtd/campaign ./internal/tbtd/persistence ./internal/tbtd/session` | Exit 0; simulation 60.883 s, campaign 2.025 s, persistence 11.050 s, session 16.316 s. |
| `go test ./internal/tbtd/content ./cmd/tbtdcontent` | Exit 0; content 58.576 s, command 7.964 s. |
| `go test -race ./internal/tbtd/session ./internal/tbtd/desktop` | Exit 0; session 74.762 s, desktop 36.935 s. |
| `go build -o tbtd ./cmd/tbtd` | Exit 0. |
| `XDG_DATA_HOME="$(mktemp -d)" timeout 15s ./tbtd --windowed` | Exit 1, `GraphicsUnavailable`; not a timeout. |
| `XDG_DATA_HOME="$(mktemp -d)" timeout 15s xvfb-run -a ./tbtd --windowed` | System `xvfb-run` absent. Repeated with the cached rootless tools and namespace method below: exit 1, `ContentInvalid`; not a timeout. |

Go was `go1.26.12 linux/amd64`; both display environment variables were unset. For the Xvfb retry, cached Debian packages under `$HOME/.cache/tlr-native/archives` were extracted into a temporary directory, without downloading/installing packages or changing the maintained tree. The documented `timeout 25s unshare -Urnm` wrapper bound the merged executable directory, ran `xvfb-run -a glxinfo -B`, then the exact launch command above with `LIBGL_ALWAYS_SOFTWARE=1`. GLX reported Mesa 25.0.7, llvmpipe LLVM 19.1.7, OpenGL 4.5 core, `Accelerated: no`. Raylib initialized X11 and a 1280×720 window, then unloaded resources and closed it before reporting `ContentInvalid`. No application frame, player input, audio initialization or normal gameplay exit was reached. Executable SHA-256 was `4a340935b4220b822a4351b02d6afad65a03181758a7e163ce7f44e31e5926ac`; manifest SHA-256 remained `7cca8d71d10bfed6f987ec26daeb1778ccf1fc39859cf64286855e93d7b35ef9`.

The pre-edit linter again reported the same nine inherited staticcheck findings listed below. No runtime/media fix or acceptance bypass is made here. The continuation strengthens release-verification tests to distinguish stale fingerprints from an accurately recorded missing final source, primary export or additional export: development may permit recorded absence, while release must still refuse it. All fixtures stay test-owned; the maintained manifest is not regenerated.

### Continuation post-edit checks

| Command | Observed result |
| --- | --- |
| `gofmt -l cmd/tbtdcontent/main.go cmd/tbtdcontent/main_test.go internal/tbtd/content/content.go internal/tbtd/content/manifest.go internal/tbtd/content/manifest_test.go internal/tbtd/simulation/pdd_baseline_test.go` | Exit 0; no output. |
| `go test -count=1 -v ./internal/tbtd/content -run '^TestVerifyReleaseDeliveryIntegrity$'` | Exit 0; all ten scenarios passed, including the three accurately recorded absence cases; 23.781 s. |
| `go build ./...` | Exit 0. |
| `go vet ./cmd/tbtdcontent ./internal/tbtd/content ./internal/tbtd/simulation` | Exit 0. |
| `go test ./cmd/tbtdcontent ./internal/tbtd/content ./internal/tbtd/simulation` | Exit 0; command 11.284 s, content 71.074 s, simulation 66.771 s. |
| `go test ./internal/tbtd/campaign ./internal/tbtd/persistence ./internal/tbtd/session ./internal/tbtd/desktop ./internal/tbtd/desktop/assets ./internal/tbtd/desktop/audio ./internal/tbtd/desktop/render ./cmd/tbtd` | Exit 0 for all eight packages. These are display-free test results, not native gameplay qualification. |
| `go run ./cmd/tbtdcontent verify -mode dev-proxy` | Exit 0; verified without writing. |
| `go run ./cmd/tbtdcontent verify -mode release` | Exit 1; expected rejection, `COMP-DECODERS: content invalid: rights evidence review is not complete`. Not a release pass. |
| `sha256sum content/manifest.json` before and after both modes | Unchanged, `7cca8d71d10bfed6f987ec26daeb1778ccf1fc39859cf64286855e93d7b35ef9`. |
| `sh -n scripts/check.sh` and `git diff --check` | Exit 0 for each. |
| `git diff --exit-code HEAD -- content/manifest.json go.mod go.sum` | Exit 0; no generated artifact or dependency change. |
| `golangci-lint run ./cmd/tbtdcontent ./internal/tbtd/content ./internal/tbtd/simulation` | Exit 1; the same nine pre-edit findings, with no additional finding. |

Only `internal/tbtd/content/manifest_test.go`, this report and `docs/verification.md` changed during this continuation. No concurrent package or production implementation changed; the pre-edit race results above cover the retained runtime. The full `scripts/check.sh` run remains reserved for qualification. Native gameplay and media acceptance remain unverified for the explicit prerequisites recorded below; G0 is not promoted to a pass.

## Native media and access investigation

The requested follow-up investigated whether the native content barrier could actually be removed in this run, rather than merely repeating the generic startup error. `go test -count=1 -v ./internal/tbtd/desktop -run '^TestNativeCompositionRejectsMissingFinalFonts$'` passed (1.062 s), reproducing the maintained inventory's initial rejection. No application runtime or media-validation rule was changed.

### Real-font native probe

A separate `git archive HEAD` copy of `2bdae510bd2d856df5cb4cbce716ea2ad3fb5647` received the unmodified **Noto Sans Regular, SemiBold and Bold** TTF files and upstream `LICENSE` from `notofonts/noto-fonts` revision `ffebf8c1ee449e544955a7e813c54f9b73848eac`. The official repository's contents API supplied the file locations; the accompanying notice identifies the Noto Project Authors and SIL Open Font License 1.1. These are real font files, not the raylib default font or synthetic test fonts.

| Downloaded file (upstream path) | Measured SHA-256 |
| --- | --- |
| `hinted/ttf/NotoSans/NotoSans-Regular.ttf` | `b85c38ecea8a7cfb39c24e395a4007474fa5a4fc864f6ee33309eb4948d232d5` |
| `hinted/ttf/NotoSans/NotoSans-SemiBold.ttf` | `87a8b90ece1e89746b544e4e086f85a3710e41485a8078f9be874837dfad45d5` |
| `hinted/ttf/NotoSans/NotoSans-Bold.ttf` | `c976e4b1b99edc88775377fcc21692ca4bfa46b6d6ca6522bfda505b28ff9d6a` |
| `LICENSE` | `0dab92d0544f7b233403f14b84a663bdbfa746982eda629e7f4f9ffe1b036feb` |

Only that temporary inventory received font delivery/provenance entries. Those three actual delivered fonts used `final: true`, with the accompanying notice and rights review explicitly **pending**; no visual proxy was created or labelled final. The first diagnostic generation attempt used an invalid review-status value and exited 1; correcting it to the validator's supported `pending` value allowed `go run ./cmd/tbtdcontent generate` to exit 0. It reported **1,488 records, 787 missing exports, 1,485 unresolved final statuses and 1,488 open rights reviews**. This was explicit generation in the isolated experiment, not verification or repair of the maintained artifact.

To expose the actual constructor error without changing the shipped executable, a temporary `cmd/nativeprobe` process locked its initial OS thread and called the real `desktop.New` with the copied content root and a fresh profile. It would call `Run` and `Close` only if construction succeeded. `go build -o nativeprobe ./cmd/nativeprobe` exited 0. Using the same extracted Xvfb tools and namespace setup recorded above, `timeout 25s unshare -Urnm` ran `timeout 15s xvfb-run -a ./nativeprobe` with Mesa software rendering.

**Observed result: exit 1, not a timeout.** Native font loading succeeded three times, each at 32 pixels with **167 glyphs**. Startup then returned **`content invalid: AN-GRI-BOTH-ARM-LOSS: unresolved final PNG export`**. All three acquired font textures and the window were unloaded on rollback. The inherited production code, including glyph/name checks and final-PNG requirements, remained unchanged. This demonstrates that supplying real fonts reaches the next visual-export barrier; it is **not** a playable-game or completed native-G0 pass. No frame, input, audio or normal gameplay-exit result is inferred. Downloads, the probe process and its modified inventory stayed outside the maintained checkout; no partial font integration or manifest regeneration was merged into the sequential art/audio/release integration chain.

### Verified image-generation access blocker

The environment check printed credential **availability only**, never a secret: **`OPENAI_API_KEY: absent`**. A non-generating `GET https://api.openai.com/v1/models` without credentials returned **HTTP 401**, with `Missing bearer authentication in header`. It did not list models or generate any image, and no generation success is claimed. No image-generation tool is supplied to this session. The Library search supplied no project media; the art-branch prefix lookup returned no branch. Neither search establishes that media cannot exist elsewhere, but neither supplied a usable production source here.

The agreed art workflow requires the existing authorized OpenAI credential and separately generated/accepted runtime artwork; it explicitly excludes procedural proxy substitutes for production graphics. New accounts, payment arrangements and terms acceptance are not authorized. Therefore the remaining native-gameplay acceptance needs an access prerequisite only the owner/environment can supply: **inject the authorized OpenAI credential into the command environment, or supply the already accepted runtime exports and register entries**. With that access, model discovery, generation, inspection and sequential integration still have to execute; no future success is promised. Working Xvfb, more command time, the real fonts alone, or changing final-status flags cannot establish that acceptance. The maintained native-startup failure remains honestly recorded rather than bypassed.

## Source and procedure (earlier draft review)

The requested engine base is `hexforge/auto/1900eae1-desktop-lifecycle-a2`, full revision **`bd6125fd2ea541479ab70f9a277b5b853a00969f`** (PR #49 head). This run started with the supplied draft at **`688d73bc90b1ab5715bd60b14781f6ebe4dfaef3`**, on `hexforge/auto/6db55bc3-g0-baseline-a2`. The draft is a restored snapshot, not a Git descendant of the engine base. `git diff --name-only bd6125fd2ea541479ab70f9a277b5b853a00969f` confirms exactly the nine implementation/report paths listed below differ. All other engine files match the user-named base. No work was rebuilt on main and no engine implementation was recreated.

Before the first edit in this run, the required unchanged draft copy was made and checked:

```sh
mkdir -p /tmp/tlr-g0-baseline && git archive HEAD | tar -x -C /tmp/tlr-g0-baseline
git rev-parse HEAD
cd /tmp/tlr-g0-baseline
```

`git rev-parse HEAD` printed `688d73bc90b1ab5715bd60b14781f6ebe4dfaef3`. Each command container is fresh, so the archive command was repeated for each group of baseline commands. To distinguish the inherited mechanics from the draft, the same checks also ran on an independent archive of the exact PR #49 head:

```sh
mkdir -p /tmp/tlr-engine-baseline
git archive bd6125fd2ea541479ab70f9a277b5b853a00969f | tar -x -C /tmp/tlr-engine-baseline
git rev-parse bd6125fd2ea541479ab70f9a277b5b853a00969f
cd /tmp/tlr-engine-baseline
```

The second revision command printed `bd6125fd2ea541479ab70f9a277b5b853a00969f`. Both copies exclude Git metadata. The inherited content test's generator could only rewrite the engine archive's manifest, never the maintained artifact. Executables and temporary profiles stayed in command-owned temporary directories.

The setup provided Go **1.26.12**, Linux x86-64, a C compiler and the raylib native development dependencies. Execution confirmed `go version go1.26.12 linux/amd64`, `Linux x86_64`, and unset `DISPLAY` and `WAYLAND_DISPLAY`. `command -v xvfb-run` initially found no executable. The native follow-up below provisions it without root privileges and records actual Xvfb launches. These are sandbox observations, not reference-hardware performance data.

Read for this review: README, `scripts/check.sh`, `docs/verification.md`, the manifest command/validator/tests, the attached PDD R3 §§2.1–2.9 and §§11–12, PR #49's description/open findings, and the accepted R4 document in PR #50 (`e194cd53ac8d399a6ea3b645deb62d7d8b5f79d8`). R4 is the maintained requirements authority with the owner's later decisions; it is not rewritten here. Neither base nor draft provides a Makefile, Taskfile, package scripts, CI workflow or `.golangci.yml`; the short checks are Go's package-scoped commands. The full check script is reserved for qualification.

## Unchanged-tree commands and actual outcomes

All commands below ran in both temporary trees before this run's first edit. Timings are test-command output, not game duration.

| Command | PR #49 engine archive | Supplied unchanged draft archive |
| --- | --- | --- |
| Revision identification | 0; `git rev-parse bd6125fd2ea541479ab70f9a277b5b853a00969f` printed the exact engine revision. | 0; `git rev-parse HEAD` printed `688d73bc90b1ab5715bd60b14781f6ebe4dfaef3`. |
| `go build ./...` | 0. | 0. |
| `go vet ./cmd/tbtdcontent ./internal/tbtd/content ./internal/tbtd/simulation` | 0; no diagnostics. | 0; no diagnostics. |
| `go test ./internal/tbtd/simulation ./internal/tbtd/campaign ./internal/tbtd/persistence ./internal/tbtd/session` | 0; simulation 73.928 s, campaign 2.323 s, persistence 13.124 s, session 22.161 s. | 0; simulation 64.718 s, campaign 2.258 s, persistence 12.372 s, session 18.080 s. |
| `go test ./internal/tbtd/content ./cmd/tbtdcontent` | 0; content 36.209 s; command package had no test files. | 0; content 53.362 s, command 8.999 s. |
| `go test -race ./internal/tbtd/session ./internal/tbtd/desktop` | 0; session 79.822 s, desktop 41.873 s. | 0; session 68.734 s, desktop 34.310 s. |
| `go build -o tbtd ./cmd/tbtd` | 0. | 0. |
| `XDG_DATA_HOME="$(mktemp -d)" timeout 15s ./tbtd --windowed` | 1, not a timeout; `GraphicsUnavailable` after GLFW platform initialization failed. | Same failure, exit 1, not a timeout. |
| `XDG_DATA_HOME="$(mktemp -d)" timeout 15s xvfb-run -a ./tbtd --windowed` | Initially not run; native follow-up below ran it: exit 1, `ContentInvalid`. | Initially not run; native follow-up below ran it: exit 1, `ContentInvalid`. |

Both initial no-display launches initialized raylib 6.2, then GLFW reported error 65550, `Failed to detect any supported platform`, followed by platform initialization failure. The application reported `GraphicsUnavailable` and a diagnostic-log location. No playable frame or normal native window shutdown was observed. The startup wrappers printed the application's exit status; wrapper exit 0 is **not** a startup pass. No display, audio-device, input-device or GPU performance qualification ran. Race checks reported no race in executed tests, not in a running native frame loop.

### Native follow-up with a working virtual display

The missing-display finding was actively investigated rather than left at an absent `xvfb-run` executable. All preparation and execution stayed outside the maintained checkout:

| Preparation / diagnostic | Observed outcome |
| --- | --- |
| System `apt-get update` / install attempt | Permission denied for `/var/lib/apt/lists/partial`; no sudo executable. The attempted launch without the package exited 127. |
| Rootless APT update and download-only installation with user-owned lists/cache | Exit 0; Debian trixie packages downloaded, not installed into the system. An APT cleanup hook reported permission denied on the system cache; downloaded packages remained usable. |
| Extracted `xvfb-run -a glxinfo -B` without a namespace | Exit 1; Xvfb could not execute the compiled-in `/usr/bin/xkbcomp` path. This was not a successful virtual display. |
| PRoot wrapper experiment | Killed at the command's 600-second limit; no result or pass inferred. |
| `unshare -Ur true` | Exit 0; user namespaces available. |
| Extracted tools plus a merged `/usr/bin` bind mount inside `unshare -Urnm`, then `xvfb-run -a glxinfo -B` | Exit 0; real X11/GLX display, Mesa **25.0.7**, **llvmpipe (LLVM 19.1.7, 256 bits)**, OpenGL **4.5 core**, `Accelerated: no`. |

The successful rootless method is reproduced in [verification instructions](verification.md#native-startup-with-a-virtual-display). It uses downloaded Xvfb **21.1.16** packages, existing Mesa software rendering, an isolated user/mount namespace, and temporary files only. PRoot is not required by that method. No GPU/reference-hardware performance result is claimed.

Both source archives were recreated from their exact revisions and built with `go build -o tbtd ./cmd/tbtd` (exit 0). Inside each copied tree, after extracting tools and setting `TLR_NATIVE`, `LD_LIBRARY_PATH` and `LIBGL_ALWAYS_SOFTWARE=1`, the executed launch was:

```sh
timeout 25s unshare -Urnm sh -ec '
  mount --bind "$TLR_NATIVE/bin" /usr/bin
  profile=$(mktemp -d)
  set +e
  XDG_DATA_HOME="$profile" timeout 15s xvfb-run -a ./tbtd --windowed
  result=$?
  set -e
  printf "Xvfb application exit: %s\\n" "$result"
  test "$result" -eq 1
'
```

The explicit exit-1 assertion records the observed startup failure, **not** acceptance of a playable game. Both launches finished before either timeout:

| Source revision | Executable SHA-256 | Actual native result |
| --- | --- | --- |
| PR #49 `bd6125fd2ea541479ab70f9a277b5b853a00969f` | `ff56a44299fc24e85833b5cf6f06316a5b0089e95a99c2a5c693ecdefdc9e17f` | Exit 1, `ContentInvalid`, after successful native initialization and window rollback. |
| Supplied draft `688d73bc90b1ab5715bd60b14781f6ebe4dfaef3` | `4a340935b4220b822a4351b02d6afad65a03181758a7e163ce7f44e31e5926ac` | Same exit 1 and startup/rollback behavior. |

Raylib reported `Device initialized successfully`, X11 platform initialization, successful shader compilation, a **1280×720** window on a **1280×1024** virtual display, and loaded its default font. It then unloaded the default resources and reported `Window closed successfully`, followed by the application's `ContentInvalid` diagnostic. This establishes real native graphics acquisition and cleanup on the startup-failure path. The raylib default font is **not** a delivered Noto Sans face. No application frame, player input, playable scene, audio initialization or normal gameplay exit was reached.

The maintained inventory contains **1,488 records, all non-final**, with **790 missing exports**, including **597 visual**, **3 font** and **190 audio/score** exports. All three required Noto Sans records have `final: false`, empty source/export paths and null file metadata. `assets.loadFonts` (`internal/tbtd/desktop/assets/fonts.go:106–122`) rejects the first required face before renderer/audio construction. This explains the first content barrier; visual loading would also reject the unfinished PNG exports (`textures.go:98–99`). No media status was forged, no fallback was substituted, and the manifest was not regenerated. Its SHA-256 remains `7cca8d71d10bfed6f987ec26daeb1778ccf1fc39859cf64286855e93d7b35ef9` in both archives and the maintained tree.

Corroborating narrow tests ran uncached and passed:

- `go test -v -count=1 ./internal/tbtd/desktop -run '^TestNativeCompositionRejectsMissingFinalFonts$'` — exit 0; verifies the same content rejection with a recording window and profile-lock rollback. It is not native-frame-loop coverage.
- `go test -v -count=1 ./internal/tbtd/desktop/assets -run '^TestProductionMissingFontIsContentFailure$'` — exit 0; verifies the production inventory's missing required face.

**Remaining prerequisite:** playable startup requires real delivered font and visual exports plus their authored integration. This baseline step records the inherited rejection; substituting proxies labelled final or weakening the native loader would violate the agreed manifest/media contract rather than verify the unchanged game. The downstream media integration and desktop recovery work must supply a playable candidate before native gameplay, input and normal-exit qualification can pass.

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
| §2.1 body capabilities | Two/one/zero legs: run **320/230/120**, jump **760/620/0**, evade **650/440/0**. Arms and legs independently gate their capabilities. | Covered by `TestBodyCapabilityBaseline` with independently specified expectations for all 16 masks, plus inherited movement/limb tests. Actual movement, jumps, evades and melee are exercised, not merely constant-to-string mappings. |
| §2.1 jump, gravity and determinism | **120 Hz** fixed integration; jump buffer **15** ticks; forgiveness **12** ticks (allowed at age 12, rejected at 13); one jump per contact; release cap **280**; gravity **2200**; downward cap **1000**. Invalid ticks do not mutate state. | Covered by `TestMovementTimingBaseline`, `TestJumpArcReleaseAndNoDoubleJump`, `TestForgivenessAndBufferedLanding`, `TestMotionDeterminismAndInvalidInput` and combat/limb rollback tests. Buffer is usable at age 14 and expires at 15. |
| §2.1 drop and evade | Down+jump excludes a marked one-way platform for **22** ticks. Evade lasts **22**, ordinary immunity the first **15**, cooldown **78** starting on launch; requires a leg, free action and expired cooldown; solid cover and lethal volumes still apply. | Covered by timing/capability baseline tests, inherited action-priority tests, `TestEvasionCooldownWallImmunityAndLethal`, `TestLethalChecksCommittedTravel` and `TestCrusherIsLethalDuringEvasion`. |
| §2.1 action control | Attacks limit running to **80%**; interaction/removal/hurt/death block horizontal input. Existing velocity brakes toward zero rather than being instantaneously erased. | `TestBodyCapabilityBaseline` checks a running melee attack caps speed at **256/184/96** for two/one/zero legs, independently of arms. Source: `movement.go` action/velocity branch. Inherited action/combat movement tests cover committed movement and cancellation. Instant stopping was not substituted for the existing solver. |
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
6. **Native integration remains incomplete:** the PR review table above and missing final-font rejection prevent treating the display-free source results as a functioning native game. The no-display launch stopped at graphics initialization. The subsequent real Xvfb launch passed graphics acquisition, then stopped with `ContentInvalid` before application frames/audio; missing required final fonts and visual exports are measured in the native follow-up above.

## Manifest change and post-edit evidence

The local implementation delta against the requested base is limited to:

- `cmd/tbtdcontent/main.go` and `main_test.go`: explicit `generate` versus `verify -mode dev-proxy|release`, root-confined atomic generation, real CLI tests in temporary inventories.
- `internal/tbtd/content/manifest.go` and `manifest_test.go`: stored-artifact reader/validator, named modes, success/failure immutability tests, complete synthetic final-delivery fixtures and missing/altered/proxy/invalid metadata rejection. Malformed-artifact cases include wrong field spelling, null scalar values, nested duplicate keys, invalid UTF-8 and oversized input.
- **Outside the forecast:** `internal/tbtd/content/content.go`: share exact-field/duplicate-key validation while allowing the generated manifest's nullable pointer/slice fields and Go's untagged exported JSON field names. Authored document null rejection remains unchanged; its package tests pass.
- `internal/tbtd/simulation/pdd_baseline_test.go`: observable mechanics and save-boundary regression tests, without production tuning.
- `scripts/check.sh`: require an explicit verification mode, use `go mod tidy -diff`, never generate/repair the manifest.
- This report and `docs/verification.md`.

`git diff --name-only bd6125fd2ea541479ab70f9a277b5b853a00969f` reports exactly those nine paths as different/new. The rest of the delivered engine is the requested base. The maintained manifest was **not regenerated**; `git diff --exit-code 688d73bc90b1ab5715bd60b14781f6ebe4dfaef3 -- content/manifest.json go.mod go.sum` passed.

This continuation retains the draft production implementation, strengthens the body/melee regression to all 16 independent arm/leg masks and the 80% attack cap, extends malformed-artifact immutability cases, and refreshes the evidence and R4 reference. No production mechanic was tuned.

Executed post-edit checks (restored base plus the implementation delta; repeated after the final documentation edit):

| Command | Actual result |
| --- | --- |
| `gofmt -l cmd/tbtdcontent/main.go cmd/tbtdcontent/main_test.go internal/tbtd/content/content.go internal/tbtd/content/manifest.go internal/tbtd/content/manifest_test.go internal/tbtd/simulation/pdd_baseline_test.go` | 0; no output after formatting. |
| `go build ./...` | 0. |
| `go vet ./cmd/tbtdcontent ./internal/tbtd/content ./internal/tbtd/simulation` | 0. |
| `go test ./cmd/tbtdcontent ./internal/tbtd/content ./internal/tbtd/simulation` | 0; uncached run recorded command 15.440 s, content 83.244 s, simulation 90.937 s; final recheck passed. |
| `go test ./internal/tbtd/campaign ./internal/tbtd/persistence ./internal/tbtd/session ./internal/tbtd/desktop ./internal/tbtd/desktop/assets ./internal/tbtd/desktop/audio ./internal/tbtd/desktop/render ./cmd/tbtd` | 0 for all eight direct-consumer/entry packages. Their display-free results do not imply that display-dependent portions ran. |
| `go run ./cmd/tbtdcontent verify -mode dev-proxy` | 0; `manifest verified (dev-proxy); no files written; manual qualification not implied`. |
| `go run ./cmd/tbtdcontent verify -mode release` | 1, expected rejection of inherited unfinished delivery: `COMP-DECODERS: content invalid: rights evidence review is not complete`. This is **not** a release pass. Complete synthetic fixture tests separately exercise successful release verification and missing exports/proxy rejection. |
| `sha256sum content/manifest.json` before and after both verification modes | Identical: `7cca8d71d10bfed6f987ec26daeb1778ccf1fc39859cf64286855e93d7b35ef9`. CLI tests also compare every fixture file's hash, mode and mtime after successful/failed verification. |
| `sh -n scripts/check.sh` | 0. |
| `git diff --check` | 0; no whitespace diagnostics. |
| `golangci-lint run ./cmd/tbtdcontent ./internal/tbtd/content ./internal/tbtd/simulation` | 1: nine inherited staticcheck findings, reproduced unchanged on a separate archive of the exact base. No new finding was reported. Details below. |

The linter also ran on the unmodified base archive after discovering the findings: seven QF1003 tagged-switch suggestions in `content/campaign.go:250`, `content/geometry.go:1474`, `content/manifest.go:505,605`, `simulation/emergencies.go:244`, `simulation/recruitment_test.go:851`, `simulation/services.go:588`; two SA4000 expressions with stateful `bits.take` calls in `content/manifest.go:1000,1024`. Local insertions shift the four manifest locations to 517, 617, 1012 and 1036. These unrelated source lines were not rewritten or suppressed. No repository lint configuration or CI workflow exists in the base; the installed linter's defaults were used without weakening them.

No concurrent runtime package was changed relative to the requested base. The baseline session/desktop race run remains recorded above; no race pass is claimed for native execution. The full `scripts/check.sh` command was intentionally **not run**, as requested; qualification owns it.

## Unexecuted acceptance

- Playable native startup and normal gameplay exit, repeated close requests, real input polling, scene integration, device recovery and storage-error presentation: **unverified**. Xvfb/Mesa now works and actual native graphics acquisition/startup rollback ran on both source revisions, but the application exits with `ContentInvalid` before its first frame because required final media is absent. This is no longer an unavailable-display finding.
- Physical controllers, audio-device behavior, real-display readability, production font/art/audio acceptance, complete campaign playthrough, 45–75 minute human first-clear duration and reference-hardware frame timing: **not run**. Automated tick tests are not substitutes.
- G2–G5 and the comparison with an identifiable actual Astra build: **not run**. No Astra build was used or substituted.
- Steam publication/account/upload: not performed and not authorized by this change. No platform beyond Linux/Steam was introduced.

The source baseline and RF-06/test foundation are available to the dependent work. Native defects, literal-spec differences and the missing production/gameplay evidence remain explicit; none is promoted to a pass by this report.
