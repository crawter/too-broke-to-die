# G0 baseline — The Last Receipt

## Candidate and authority

Recorded on 2026-12-14 UTC by the implementation writer. The designated base is
`hexforge/auto/1900eae1-desktop-lifecycle-a2`, revision
`bd6125fd2ea541479ab70f9a277b5b853a00969f` (2026-11-14, desktop lifecycle wiring).
The revision was identified through repository history, not inferred from the
current default branch. The conductor reports 45 commits ahead of `main`.

This is a fresh inventory of evidence for that base, not a reuse of the
unmerged historical G0 record. No results from `612d573275b5` or PR reviews are
credited as executions here. Repository checks reported no check results for
the designated revision when inspected; that establishes no pass or failure.

The accepted direction is The Last Receipt Revision 4, selected in chat and
accepted in the brief; it was not personally selected by the user as PR #50.
The Revision 4 source document is unavailable to this run. The supplied task's
mechanics and qualification digest governs this work. This record does not
create a replacement campaign or qualify the inherited story as the new game.

## Execution record

**G0 is not qualified by this record.** The writer has repository read/edit tools
but no shell or command runner. No build, test, formatter, linter or native
startup was executed by the writer. Having a test in the tree is not execution
evidence. Subsequent lane results belong to their actual candidate revision;
they must not silently be credited to the designated base.

| Track | Procedure / command | Observed outcome in this record | Status |
|---|---|---|---|
| Build | `go build ./...` | No command execution available | Unexecuted |
| Mechanics | `go test -count=1 ./internal/tbtd/simulation` | Regression assertions authored; not run | Unexecuted |
| Native construction and close | `go test -count=1 ./internal/tbtd/desktop -run '^TestNativeStartup$'` | No native execution; test skips when `DISPLAY` is absent | Unexecuted |
| Source vet | `go vet ./cmd/tbtdcontent ./internal/tbtd/content ./internal/tbtd/simulation` | Not run | Unexecuted |
| Formatting | `gofmt -l` on changed Go files | No formatter available to the writer | Unexecuted |
| Lint | `golangci-lint run` on affected packages | Not run; no repository `.golangci.yml` was present in the inspected root | Unexecuted |
| Manifest development check | Read-only `VerifyManifest` with `development-proxy` on the base filesystem and its original committed bytes | No executed comparison | Unexecuted |
| Manifest release check | Read-only `VerifyManifest` with `release` on the same bytes | No executed comparison; final-delivery acceptance is not established | Unexecuted |
| Full source check | `sh scripts/check.sh` on the implementation candidate | Not run by this step; reserved for qualification | Unexecuted |
| Playthrough | Human first clear, reading and ordinary retries included | No human run or duration measurement | Unexecuted |
| Recovery | Campaign crash/restart and device/storage recovery qualification | No qualification run credited | Unexecuted |
| Assets | Generation, integration, provenance and human visual/audio acceptance | No finished generated images or acceptance evidence credited | Unexecuted |
| Performance | Reference-hardware timing, memory, endurance and packaged offline run | No identifiable measured candidate or hardware | Unexecuted |
| Astra comparison | Comparison against an identifiable build | No identifiable Astra build supplied | Unverified / unexecuted |

No executable hash, content digest, display/driver/hardware description,
first-clear measurement, screenshot, or independent approval is invented.
USD 4 is the target price. 45–75 minutes is the first-clear design target, not
a measured duration or the duration of an automated route.

## Candidate check feedback

The lane supplied a failed implementation-candidate check on 2026-12-14; no
candidate revision identifier was supplied. This is not an execution on the
designated base and does not change the base statuses above. The reported command
was:

```sh
export CGO_ENABLED=1; go mod tidy && go mod download && go mod verify && go fmt ./... && go build ./... && go install ./... && golangci-lint run ./... && go test ./...
```

Its reported exit status was 1. Output included `all modules verified`, followed
by two staticcheck diagnostics: QF1001 at `internal/tbtd/campaign/story.go:239:65`
(De Morgan simplification) and QF1003 at
`internal/tbtd/content/campaign.go:250:3` (tagged switch). The final `go test`
command was not reached because the commands are joined with `&&`. No test,
native-startup or manifest-verification pass follows from this feedback.

Both affected source files match the designated base byte for byte according to
the repository diff inspected by the writer. They are fingerprinted manifest
inputs (`internal/tbtd/content/manifest.go`, `expandCampaignIdentities`). Applying the
lint simplifications changes those fingerprints. This step may neither
regenerate the artifact nor weaken lint, so the reported lint failure remains
unresolved rather than being traded for a stale manifest or a lint exclusion.
The invalid-export verifier fixtures arrange their invalid exports before
generating the compared bytes; their rejection assertions therefore cannot be
satisfied merely by artifact staleness. Execution of those tests remains
unobserved by the writer.

## Reproducible source probes

`go test -count=1 -v ./tests/qualification -run '^TestDesignatedBase$'` is a
fast-check-discoverable evidence recorder. It archives the pinned Git object
into a test-owned temporary directory and overlays only the mechanic regression
and native-startup test files. Production source, content and dependency files
remain the base revision. Its build and vet probe that base; its simulation
probe runs the inherited suite plus the pinned mechanics. It does not run the
full check script, generate the repository manifest or alter maintained records.
The manifest probe uses the read-only verifier from the implementation candidate
against the base's authored inputs and original artifact; it is not evidence
that the base's write-by-default command was read-only.

The recorder prints JSON outcomes into the Go test log and writes a temporary
`baseline.json`. Retain the `go test -json` output in the qualification artifact
store with the checked candidate revision and run environment. The temporary
file is not a committed report and will be removed with the test directory.
No such output has been observed by the writer. If Git or the pinned object is
unavailable, the recorder skips and says the probes are unexecuted. A missing
tool is unexecuted, a nonzero process is a failure, and a successful test command
containing any skipped case is recorded as skipped, not as a whole-track pass.
A passing recorder test only establishes correct recording, not successful G0.
`TestProbeRecordsRealOutcomes` exercises success, nonzero exit, skip, no-tests
and missing-executable recording with isolated child processes. A successful
JSON test command with no completed test cases is unexecuted, not a pass.

`TestNativeStartup` uses a fresh temporary profile and real desktop construction
and close. Without `DISPLAY` it skips before acquiring devices. A missing font,
content error or native-device failure with a display is a failure, never a
silent fallback or an accepted startup. Even successful construction and close
would not prove main-loop operation, input, audio perception, recovery, a
playthrough or visual acceptance. The setup lists native development libraries,
but does not provide Xvfb or a running display.

## Mechanics pinned without retuning

`internal/tbtd/simulation/mechanics_constants_test.go` exercises the retained
solver and action/channel implementations with independent numeric expectations:

- Deterministic 120 Hz integration; leg-dependent run 320/230/120,
  jump 760/620/unavailable and evade 650/440/unavailable (both one-leg sides).
- Gravity 2200, fall cap 1000, jump buffer 15 ticks, coyote boundary 12 ticks,
  release cap 280, drop exclusion 22 ticks; evade 22 ticks, immunity 15 and
  cooldown 78 ticks.
- Grounded 350 ms removal, eight-health cost and more-than-eight precondition;
  400 ms replacement and 1500 ms regeneration hold.
- Melee windup/active/recovery 15/10/30 ticks (36 recovery without arms),
  damage 22/16/10 and reach 48/48/32; initial health 100 and medical +25 capped
  at 100.
- Five projectile portions, throw 12/6/30 ticks, speed 600, gravity 1400,
  180-tick refill, eight-damage hit, 144-tick distraction then 240-tick immunity;
  receiver, machinery, source, floor and protected/exposed boss impacts.
- Thrown arm/leg speeds 650/600, damage 25/35, maximum 240-tick flight;
  arm-dependent ammunition and limb throw availability.
- Interaction range 48 and actual 36-tick hold completion.

Existing interruption, collision, service and persistence tests remain in
place. This step changes no simulation production values. Unsaved-evidence
regeneration protection is subsequent work, not a baseline pass claimed here.

## Deviations and evidence boundaries

The inherited check script and artifact test generated the manifest before
checking it. That is source-inspected behavior, not a successful artifact check.
This change removes that repair path. The committed `content/manifest.json` is
intentionally not regenerated here. Its freshness is enforced separately by the
read-only command and must not become a prerequisite of `go test`.

The designated base still contains inherited content and media requirements;
this baseline does not represent them as The Last Receipt's shipped identity.
Native startup, finished assets, complete new campaign, human qualification and
performance remain unqualified. Generated artwork and its integration are still
outstanding: the accepted action contract provides neither accepted direction
on its base nor an evidenced file handoff, and no usable credential is evidenced.
Proxy presentation does not complete or cancel those requirements.
