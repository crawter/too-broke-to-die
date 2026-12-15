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
writing. Neither tests nor packaging require the checkout's manifest to be
current: tests generate isolated fixture manifests; production packaging rejects
a stale committed manifest. It never invokes generate implicitly.

The tarball contains the executable `the-last-receipt`, `launch.sh`, authored JSON
content and its unchanged manifest, accepted runtime exports, their evidence and
licences, README.md, these release/Steam instructions, Steam templates and
`SHA256SUMS`. Extract it, keep the layout intact, and run `./launch.sh` from any
working directory (spaces in the installation path are supported). The launcher
fixes the package's asset-mode literal and rejects overrides. Proxy presentation
retains the persistent DEV PROXY ART label, silent absent audio and the built-in
font fallback. Never present that package as accepted final media.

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

Only records with status accepted supply runtime media. Their file hashes,
measured dimensions, provenance and passing inspection remain in the manifest.
Reference-only, rejected and proxy image files, arbitrary loose images, source
canvases, production READMEs and old creative documents are not recursively copied.
The complete content and English catalogue are validated and scanned for
incompatible creative identity before writing; internal executable symbols keep
the permitted Go module/package identifiers. Automated scanning is not human
pixel inspection or literary review.

The desktop regenerates its inventory on startup. Consequently, all verification
inputs used at runtime must also be distributable. Use the approved flat runtime
export as a visual SourcePath (or another accepted export), and JSON/text receipts
for reference provenance, rather than making a source canvas or reference image
a runtime dependency. The packager refuses such dependencies rather than leaking
them or emitting a package that cannot start. Keep editable canvases, reference
pixels, rejected candidates and production histories in their artifact store;
record their artifact IDs/reference IDs in the handoff receipts. Non-image
synthesis parameters and font provenance required for offline verification ship.

The manual font handoff offered by the person is only:

```sh
go run ./cmd/tbtdaudio fonts
go run ./cmd/tbtdaudio verify-fonts
```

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
Re-run explicit manifest generation and read-only verification after delivery.
Generated-image production and integration, real audio and font delivery remain
outstanding; nothing in proxy packaging completes them.

## Profiles, recovery and offline checks

The Linux profile is `$XDG_DATA_HOME/hexforge/the-last-receipt`, or
`$HOME/.local/share/hexforge/the-last-receipt` when XDG_DATA_HOME is unset.
Use an absolute local writable directory. The program never imports another
product's profile. The content version and save compatibility are product-specific;
old saves are not migrated. Do not copy incompatible saves into the new profile.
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

## Maintainer checks

```sh
gofmt -l packaging/*.go cmd/tbtdpackage/*.go
go vet ./packaging ./cmd/tbtdpackage
go build ./...
go test ./packaging ./cmd/tbtdpackage
go test -race ./packaging
```

Only qualification runs scripts/check.sh in full. No command execution, produced
archive, native playthrough or release pass is claimed by this document. The
Revision 4 PDD was unavailable in the checkout; these release decisions implement
the supplied accepted digest, not a replacement creative plan.
