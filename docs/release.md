# Linux distribution and release checks

The Last Receipt ships English, offline and single-player on Linux x86-64.
USD 4 is the target price. The first-clear design target is 45–75 minutes,
including reading and ordinary retries; neither target is a measured outcome.
No account, backend, online entitlement check or telemetry connection is needed
by the game. Steam distribution is optional, not a runtime dependency.

## Build and modes

Prepare Go 1.26.0, the module cache and the native dependencies listed in README.md
on a Linux x86-64 host. Build on the oldest intended target userspace, then qualify
the resulting executable there: this is not a static or universal-glibc promise.
No host shared libraries are copied. Record `ldd the-last-receipt`, compiler,
libc, display/driver and audio stack versions during target-machine qualification.
A working desktop/OpenGL stack and audio device must be checked on that machine.
Linux x86-64 is the only distribution target; other operating systems,
architectures and non-GLFW backends are unsupported release targets. The input
adapter tolerates unavailable native event attachment by polling per frame,
without reconstructing taps wholly between polls. This preserves a usable
fallback, not a claim of successful native startup on another target.

```sh
# Explicit content maintenance, only when inputs change:
go run ./cmd/tbtdcontent generate
# Read-only checks; a difference is a failure, never an automatic repair:
go run ./cmd/tbtdcontent verify -mode development-proxy
go run ./cmd/tbtdcontent verify -mode release

# Default: fail closed on absent, invalid or proxy final media and rights evidence.
./scripts/package.sh --output /tmp/receipt-release
# Explicit incomplete-media development distribution:
./scripts/package.sh --mode development-proxy --output /tmp/receipt-development
# Equivalent default selection, overridden by an explicit --mode:
PACKAGE_MODE=development-proxy ./scripts/package.sh --output /tmp/receipt-other
```

Output is `the-last-receipt-linux-x86_64.tar.gz`, or
`the-last-receipt-linux-x86_64-proxy.tar.gz`. Existing files are never overwritten;
use a fresh output directory to compare two builds. Output should be outside the
checkout. The command verifies the exact selected installation again before
writing. Tests generate isolated fixture manifests and do not require a fresh
checkout artifact. Production packaging requires the committed manifest to match
current inputs and rejects stale bytes. It never invokes generate implicitly.

The tarball contains the executable `the-last-receipt`, `launch.sh`, authored JSON
content and its unchanged manifest, accepted runtime exports, their evidence and
licences, README.md, these release/Steam instructions, Steam templates and
`SHA256SUMS`. Extract it, keep the layout intact, and run `./launch.sh` from any
working directory (spaces in the installation path are supported). The launcher
fixes the package's asset-mode literal and rejects overrides. Proxy presentation
uses drawn fallbacks for unavailable pictures, silence for absent audio, and the
built-in font fallback. Never present that package as accepted final media.

## Reproducibility and supply chain

The builder disables VCS stamping and Go build IDs, trims build paths, fixes
GOOS=linux, GOARCH=amd64, GOAMD64=v1, CGO_ENABLED=1, C optimisation/debug flags and
native linker build IDs. It refuses module downloads (GOPROXY=off, GOSUMDB=off),
uses read-only modules and the local Go toolchain. Cache preparation is separate;
no network is used by the packaging command's build or by the launcher. Archive
entries are sorted with uid/gid zero, fixed Unix-epoch timestamps and normalized
0644/0755 modes; gzip has no filename or wall-clock timestamp. SHA256SUMS hashes
all other files, including executable and manifest. It is an integrity inventory,
not a signature or evidence that a check ran.

Identical sources, accepted media, dependency cache, Go/C compiler and linker,
system headers/libraries and build environment must produce identical executable
bytes for an end-to-end reproducibility claim. The archive layer guarantees
identical bytes for identical selected inputs. Compare archives from two clean
output directories with `sha256sum` and `cmp`; record the actual commands,
revision, toolchain/container image and outcomes in the qualification artifact
store. Cross-host native reproducibility has not been measured here.

Dependency licence text is acquired from the pinned local module cache and the
Go distribution. Native raylib/GLFW/decoder legal comment blocks are preserved
verbatim, without shipping their source implementations. Manifest-named notices
and rights evidence are included unchanged, not replaced by a generic licence.
This mechanical collection is not legal approval; unresolved component rights
still fail release verification. Product rights are reserved in
`licenses/product.txt`.

## Media handoff and exclusion

Only records with status accepted supply runtime media. Picture exports retain
file hashes and measured dimensions in the manifest. Picture inspection, source
and rights records are not required. Reference-only, rejected and proxy images,
unbound pictures, sidecars, and separate source canvases are not runtime exports.
The complete content and English catalogue are validated and scanned for
incompatible creative identity before writing; internal executable symbols keep
the permitted Go module/package identifiers. Automated scanning is not human
pixel inspection or literary review.

An accepted visual may have a separate editable canvas. Source-tree generation,
read-only verification and pre-package checks read and fingerprint that canvas;
a missing canvas fails with the omitted-source error and changed bytes invalidate
the committed manifest. The packager omits a separate canvas but preserves
`source_path`, `source_file` (path, size, SHA-256), export measurements, provenance
and the exact verified manifest bytes. Its post-selection source overlay can
borrow only omitted canvases, never runtime exports, notices or other inputs.

Desktop startup first attempts normal generation. Only the omitted-source error
permits loading the canonical committed manifest with `LoadInstalledManifest`.
The loader validates safe, well-formed source metadata without opening a canvas;
it still validates exports, headers, notices, rights evidence and the selected
asset mode. Other generation failures do not permit this fallback. The same
loaded manifest flows through the asset and audio loaders and supplies the save
compatibility digest; no packaged manifest or provenance register is rewritten.

Rights evidence and licence notices must be distributable independently of an
omitted canvas. Packaging rejects a canvas also named as required evidence or a
notice rather than silently dropping it or shipping it. Use separate JSON/text
receipts with artifact/reference IDs. Keep reference pixels, rejected candidates
and production histories outside the runtime archive. Non-image synthesis
parameters and font provenance required for offline verification ship. Synthetic
archive-to-installed-loader tests establish this contract, not final-media approval.

The configured fast check acquires pinned Noto Sans through `content/fonts/FETCH`
before generating the manifest. It retains the bundle for dependent checks.
`go run ./cmd/tbtdaudio verify-fonts` is the standalone offline bundle check.

Cue audio production is a separate outstanding production operation with **no
assigned executor**:

```sh
go run ./cmd/tbtdaudio generate -ffmpeg /path/to/ffmpeg
```

It needs FFmpeg built with libvorbis; the generator never substitutes WAV for an
Ogg stream. See content/audio/README.md and content/fonts/README.md in the source
checkout. Once the real bundle exists, accepted Noto Sans regular/bold files,
the unmodified `content/fonts/OFL.txt` notice and provenance ship together.
Noto's upstream usage and OFL guidance is
`https://notofonts.github.io/noto-docs/website/use/`. No substitute font is final.
The fast check registers the acquired fonts in the manifest. Proxy packaging
alone does not qualify generated images or audio for release.

## Profiles, recovery and offline checks

The Linux profile is `$XDG_DATA_HOME/hexforge/the-last-receipt`, or
`$HOME/.local/share/hexforge/the-last-receipt` when XDG_DATA_HOME is unset.
Use an absolute local writable directory. The program never imports another
product's profile. The content version and save compatibility are product-specific;
old saves are not migrated. Do not copy incompatible saves into the new profile.
Schema-2 development saves containing retired campaign fields are explicitly
content-incompatible, even when those fields are empty; recovery must not
normalize or overwrite them. Legacy snapshots of this campaign without the
optional per-socket regrown mask still decode as zero tint, without a schema bump.
Committed socket tint survives transitions, checkpoint restoration and restart;
unsaved regeneration is not committed progress. Restoration fits all four grafts
and uses the committed mask, not loose-limb generation or an unconditional reset.
Back up this product's directory before deliberate campaign restart.
`./launch.sh -windowed` uses a recovery window; `-reset-settings` resets settings,
not campaign progress. `-diagnostics` enables additional local diagnostics, not
telemetry. Local logs belong to the product profile.

Packaging tests exercise deterministic archives, both policies, accepted export
selection and non-final exclusions, licence/evidence retention, read-only stale
manifest rejection, profile isolation and the extracted launcher entrypoint.
The integration test builds the real executable once, extracts it and performs
normal `-windowed` startup without DISPLAY. It requires acquisition of the new
profile, operational diagnostics tied to the extracted content digest, and the
expected `GraphicsUnavailable` failure. The old profile stays locked by the test;
its save bytes, permissions and modification times and its directory contents
must remain unchanged. Help parsing alone is not the startup check. A test-only
kernel seccomp filter denies internet sockets across exec and probes both IPv4
and IPv6 denial; local Unix sockets remain allowed. This needs Linux x86-64 kernel
seccomp support and the build host's C compiler/headers. It is not gameplay. Native first-frame, audio playback, muted accessibility,
controllers, active play, crash recovery, target hardware performance and a full
independent offline playthrough require their own qualification. Run the extracted
game with networking disabled by the host and complete all ten levels; record
fresh profile, accepted media revision, hardware/software, display/input settings,
method and actual result. Do not call a proxy, skipped test or session-only route
a release pass. Human first-clear duration, the 60 FPS performance target and the
Astra comparison remain unverified without the corresponding evidence/build.

## Release verification status

**Verification is pending; this is not a release-ready candidate.** The person
will regenerate the manifest and run the remaining checks separately. At their
explicit direction, the existing implementation, tests and maintenance tooling
are retained without another command-execution retry or any hand-edited generated
artifact. No new command results are claimed by this documentation update.
Completing the pending commands does not itself supply final media, human
approvals or representative performance evidence.

No explicit candidate release-command execution, produced archive, native
playthrough or release pass is evidenced here. The prior attempt's lane fast
check was reported as passing with six cached packages; its exact logs and skips
were not available, and it is not evidence of the separate release procedures.
The combined candidate's identity and command-by-command ledger are in
`docs/qualification.md`; each unexecuted procedure remains unexecuted. In
particular, the committed manifest still has an empty records array and has not
been regenerated by hand or by a test. Source inspection shows 59 registered
visual requirements, 26 bound audio cues and two automatic Noto Sans requirements,
not 87 delivered final assets. The audio/font registers themselves are empty;
the cue bindings and manual production handoff supply automatic requirements.
Generation and verification are outstanding, not successful inventory checks.

After finalizing inputs, `sh scripts/release-verify.sh --output /tmp` provides the
explicit maintenance sequence. It is not an ordinary check: it generates once,
freezes bytes externally, runs both verification modes and compares after each,
then records the original checks, qualification and development packaging
independently. Its independent test and race commands use `-json -count=1` to
retain per-test skips and execute without successful-result caching. A command
exit of zero does not pass a skipped procedure; record those as unexecuted.
Do not run manual generation first and then this entrypoint for
the same candidate. It has not been executed here. See `docs/verification.md`
for evidence-file semantics and the isolated fake-command tests, which are not
candidate results. The entrypoint does not generate production media or approve
human milestones.

When using individual commands instead, explicitly generate once, retain a copy
of the resulting bytes outside the checkout, and run development-proxy
verification and default release verification separately. Compare the retained copy after each read-only
check, including failed release verification. Do not regenerate to hide a stale
verification result. Run the original formatting, full lint, vet, build, tests and
race checks, the qualification runner and the development-proxy package command;
retain each exact argv, exit code, output and checked source identity outside
maintained source. A script stopping before vet/build/tests/race leaves those
procedures unexecuted unless separately run. The lane fast check alone does not
establish the original script or separate vet/race execution.

The Revision 4 PDD was unavailable in the checkout; these release decisions
implement the supplied accepted digest, not a replacement creative plan.
