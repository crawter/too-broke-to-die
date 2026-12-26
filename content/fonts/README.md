# The Last Receipt — Noto Sans handoff

The empty `FETCH` marker tells `scripts/fast.sh` to acquire the pinned bundle when
`provenance.json` is absent. The check retains both faces, `OFL.txt`, provenance and
the regenerated `content/manifest.json` in the checkout for subsequent runs.
For standalone acquisition the fast check uses this command:

```sh
go run ./cmd/tbtdaudio fonts
```

This command needs network access to the primary Noto distribution and Go with the
repository's native raylib build prerequisites. It acquires **Noto Sans Regular and Bold**
(static TrueType), plus the upstream Open Font License notice, without modifying or
subsetting them. It does not produce audio. Use `-out <directory>` for an isolated bundle.

The source is the Noto project's versioned distribution at
`https://github.com/notofonts/noto-fonts`, pinned to commit
`ffebf8c1ee449e544955a7e813c54f9b73848eac` (an archival, reproducible snapshot,
not a claim to the latest release). Source paths are
`hinted/ttf/NotoSans/NotoSans-Regular.ttf`,
`hinted/ttf/NotoSans/NotoSans-Bold.ttf`, and `LICENSE`.
Primary usage/licence guidance: `https://notofonts.github.io/noto-docs/website/use/`.
The entire upstream notice is acquired as `OFL.txt`; no notice is fabricated here.

Acquisition checks fixed upstream sizes and git blob identities over HTTPS before
installing anything. The explicit pins are in `audiogen.fontSources`; redirects are
refused by the command's HTTP client. All downloads have bounded sizes and deadlines.
The command records SHA-256, source URL, git blob identity, source revision, family and
OFL-1.1 in `provenance.json`. Both faces are decoded using raylib's in-memory font decoder
without creating a window or audio device. Provenance is installed last. A failed file
installation can leave an incomplete bundle; verification rejects it and acquisition
can be retried. Font files and the notice must remain together in distribution.

Read-only, offline verification:

```sh
go run ./cmd/tbtdaudio verify-fonts
```

The command calls the exported `audiogen.VerifyFonts(ctx, filesystem)` with a filesystem
rooted at this directory. It never downloads, writes, repairs or updates a hash. It
checks both font pins, the complete notice, every provenance field and SHA-256, then
decodes both fonts. Any missing artifact, wrong pin, malformed or changed provenance,
changed notice or corrupted face fails verification. It also fails when the entire
bundle is absent; it is not a release-mode bypass.

`TestBundledNotoSans` temporarily skips **only when all four generated artifacts are
absent**, explaining the standalone acquisition command. A partial or corrupt bundle fails, rather
than skipping. Once the bundle exists the test verifies it, decodes both faces and
checks corruption rejection with isolated copies. Ordinary tests never acquire fonts
or change the checkout. Run the focused tests with:

```sh
go test ./cmd/tbtdaudio ./internal/tbtd/audiogen
```

The verifier's sample glyph decoding is not coverage qualification for the complete
English catalogue. `TestBundledFontsCoverAllShippedEnglish` recursively discovers the
shipped English catalogue, including later additions, and checks both actual faces;
it skips only while the entire pinned bundle is absent. Partial or corrupt bundles fail.

Manifest generation verifies the pinned handoff before registering Regular and Bold
as accepted and includes `OFL.txt` in AdditionalExports. The optional SemiBold runtime
emphasis slot explicitly uses Bold when no separate face is registered; no third face
is claimed. Missing fonts use raylib's built-in font only in explicit development-proxy
mode. Present invalid fonts and release proxies fail closed.

After acquisition the fast check generates the manifest and verifies it read-only in
`development-proxy` mode. The default release verification still requires all other
release assets. The font checks do not establish readability or native display
qualification.

Cue production is separate; its FFmpeg prerequisite and command are documented in
`../audio/README.md`.
