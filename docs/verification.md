# Verification and evidence

The Last Receipt targets Linux x86-64 and Steam. Automated source checks are not a claim of a finished campaign, accepted media, native-device qualification or Steam publication. The accepted PDD revision 4 (`docs/the-last-receipt-pdd-r4.md` in PR #50, revision `e194cd53ac8d399a6ea3b645deb62d7d8b5f79d8`), with the owner's later decisions, defines the game and G0–G5 acceptance. That document is maintained separately; it is not copied or rewritten here. The inherited engine still contains replacement content; see [G0 baseline](g0-baseline.md) for executed checks and deviations.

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

The command tests build the actual CLI once in a temporary directory and exercise explicit generation, both modes, missing artifacts/exports, altered exports and invalid metadata. They snapshot every fixture file's bytes, permissions and modification time to prove that verification does not write on success or failure. Content tests additionally use complete synthetic delivery fixtures to establish release-mode success and rejection of proxy records, changed/missing primary, source and additional exports, and forged digests. Missing-file cases cover both stale stored fingerprints (rejected by both modes) and accurately recorded absence (allowed only by development verification). Generation of an accurate inventory is not evidence of complete final delivery. Those synthetic fixtures are tests, not production assets or rights evidence.

The simulation regression file pins independently specified movement/body/channel/projectile/interaction values through observable ticks, exercises all 16 arm/leg masks independently (including the 80% running-attack cap), and tests all four service families and boss save acknowledgment. Inherited focused tests cover further mechanics; the comparison and gaps are recorded in the baseline report. Run race tests for any concurrent packages changed. Display-dependent checks must either run with a real display/Xvfb or explicitly report their unexecuted portions.

## Native startup with a virtual display

A working Xvfb display is not evidence that the application reached gameplay. Keep native launch results separate from source-test passes, and record both the application's exit code and the last initialization stage. The unchanged inherited inventory currently rejects startup after native window acquisition because required final media is missing; see the [native baseline follow-up](g0-baseline.md#native-follow-up-with-a-working-virtual-display).

On a provisioned Linux machine, build and launch from an isolated source copy, keeping the executable beside its content:

```sh
mkdir -p /tmp/tlr-g0-baseline
git archive HEAD | tar -x -C /tmp/tlr-g0-baseline
cd /tmp/tlr-g0-baseline
go build -o tbtd ./cmd/tbtd
XDG_DATA_HOME="$(mktemp -d)" LIBGL_ALWAYS_SOFTWARE=1 \
  timeout 15s xvfb-run -a ./tbtd --windowed
```

For this Debian sandbox, system package installation was denied but user/mount namespaces were available. The following rootless preparation was used successfully; it does not alter the game, install system packages, or need PRoot. It needs Debian APT sources, `dpkg-deb` and permitted `unshare -Urnm`/bind mounts. Run preparation and launch in the **same command container**:

```sh
cache="$HOME/.cache/tlr-native"
mkdir -p "$cache/lists/partial" "$cache/archives/partial"
apt-get -o "Dir::State::lists=$cache/lists" \
  -o "Dir::Cache::archives=$cache/archives" -o Debug::NoLocking=1 update
apt-get -o "Dir::State::lists=$cache/lists" \
  -o "Dir::Cache::archives=$cache/archives" -o Debug::NoLocking=1 \
  -o APT::Get::Download-Only=true -y --no-install-recommends \
  install xvfb xauth libgl1-mesa-dri libglx-mesa0 mesa-utils
native=$(mktemp -d)
for package in "$cache/archives/"*.deb; do
  case "$package" in */proot_*|*/libtalloc2_*) continue ;; esac
  dpkg-deb -x "$package" "$native"
done
mkdir "$native/bin"
cp -a /usr/bin/. "$native/bin/"
cp -a "$native/usr/bin/." "$native/bin/"
export TLR_NATIVE="$native"
export LD_LIBRARY_PATH="$native/usr/lib/x86_64-linux-gnu${LD_LIBRARY_PATH:+:$LD_LIBRARY_PATH}"
export LIBGL_ALWAYS_SOFTWARE=1
timeout 25s unshare -Urnm sh -ec '
  mount --bind "$TLR_NATIVE/bin" /usr/bin
  xvfb-run -a glxinfo -B
'
```

The private `/usr/bin` mount lets Xvfb execute its compiled-in `xkbcomp` path without writing to the host's `/usr/bin`. In the copied source tree, use that same namespace for `XDG_DATA_HOME="$(mktemp -d)" timeout 15s xvfb-run -a ./tbtd --windowed`. In this run `glxinfo` reported Mesa llvmpipe with no acceleration, and both the PR #49 and draft application launches exited 1 with `ContentInvalid` after window initialization/rollback. A timeout (124), startup error (1), missing command (127), or preparation failure is not a playable-startup pass. Do not bypass media validation to change that result.

## Evidence rules

- **Pass:** the identified command/scenario ran and met its specified assertions. A source test pass is not a manual gameplay pass.
- **Fail:** execution contradicted the expected result; retain the command, outcome and candidate identity.
- **Blocked:** a required prerequisite is absent. Blocked is not pass.
- **Not run:** no execution evidence exists. Not run is not pass.

Record source revision and local delta, commands and exit status, environment limitations, observed result and remaining checks. For playable candidates also record executable/content hashes, hardware, driver/display, settings, device, route and actual duration/frame-time measurements. Unit-test or scripted time is not human first-clear time. G5's comparison requires an identifiable actual Astra build under comparable conditions; otherwise it remains unverified. No such comparison or human playthrough is claimed here.
