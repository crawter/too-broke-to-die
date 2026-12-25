# Asset manifest inputs

The asset inventory is separate from campaign authoring and locale validation. `GenerateManifest` reads exactly these catalogue registers, plus files explicitly referenced by their delivery and rights records:

- `content/catalogue/visuals.json`: `{"schema_version":1,"records":[]}`, with independent `VisualRecord` requirements. `LoadVisualAssets(ctx, filesystem)` reads this register without a campaign or locale argument. It never synthesizes requirements from campaign IDs.
- `content/catalogue/audio.json` and `content/catalogue/fonts.json`: `{"schema_version":1,"records":[]}`, with explicit `ManifestRecord` entries carrying the existing Audio or Font requirement block. Audio kinds are music, ambience, effect, stinger, vocal, audio-tail and audio-mix; font records have kind font. Delivery/provenance is supplied through the provenance register. Records require explicit schema-2 status and Final values.
- `content/catalogue/provenance.json`: schema 1, review policy, deliveries, sources and optional components. The shared delivery, audio, font, rights, notices and component structures remain available. Runtime dependencies receive unresolved component review records; no font component is inferred without registration.

The visual register binds the painted runtime pictures from the schedule. Generation reads their processed exports and sidecars. It also discovers the bundled Noto Sans faces and their licence notice, and derives audio requirements from authored cue bindings even when no cue files are present. Glyph discovery reads the shared and per-level English catalogue independently of manifest text records. An empty-font built-in fallback is permitted only in development-proxy mode; default playback requires the accepted faces.

Manifest schema 2 retains Final exactly when Status is accepted. A proxy has no runtime export or accepted rights claim. Reference-only and rejected entries have no runtime exports. An explicit visual entry in `deliveries` supplies the export path and logical geometry for an authored runtime visual. The manifest validates the export, its measurements and its bindings. Neither `source_path` nor a `sources` entry nor an `inspection` is required for a picture, even in release mode. Non-picture delivery and component rights/notice checks still apply.

The content version comes from `ProductContentVersion`. Campaign identities remain an empty schema field, not an assembly of gameplay IDs or source-code fingerprints. Neither level/boss authoring nor English catalogue documents are manifest inputs; their own loaders validate them. Visual load groups derive from registered level bindings: exactly one level selects its `level-<id>` group; zero or multiple levels select shared.

Only `tbtdcontent generate` writes the manifest. `tbtdcontent verify` regenerates in memory, compares exact bytes and validates without writing; release is the default, and development-proxy requires explicit selection. The desktop hashes generated manifest bytes when source canvases are available and validates canonical committed bytes for an installation without them. See [verification](../verification.md) for the command and evidence contracts.

## Desktop playback

Default release-mode playback treats an absent cue export as silence. It still validates present audio and requires accepted pictures and fonts. Missing cue audio does not disable captions or other delivered effects. The game does not select the synthesized music and ambience beds during play. This playback policy applies to generated and installed manifests; release verification and packaging still require complete audio delivery.

## Picture preparation

`go run ./cmd/tbtdcontent generate` prepares every `content/art/<id>.png` before building the manifest, even if the picture has no runtime binding. Each PNG has a `content/art/<id>.json` sidecar. For example, a cut-out scheduled to draw at 96 by 128 logical pixels uses:

```json
{
  "cutout": true,
  "background": "#183e69",
  "logical_width": 96,
  "logical_height": 128
}
```

Use the picture's scheduled size and actual background color. Full frames set `cutout` to `false` and omit `background`. For an opaque cut-out without a traced outline, a pixel matching the declared screen must appear on the outer border. The command keys matching pixels throughout the image, including enclosed gaps. The usual match is within 8 values per RGB channel. A `#FFFFFF` screen also matches off-white pixels with all channels at least 239. A `#00FF00` screen also matches pixels whose green channel is at least 64 greater than both red and blue. Input with existing transparency is never colour-keyed. A green-screen cut-out without an outline may explicitly request colour correction on a pre-extracted source: `clean_green_fringe` neutralizes excess green on partially transparent pixels meeting the same 64-channel green margin; `clean_red_fringe` corrects abnormally red pixels on partial coverage or along the transparent contour using the nearest clean opaque paint, with neutralization as a fallback. Both preserve the original alpha channel and leave unflagged inputs alone. The command never guesses a key from the corners. Without an outline, an opaque cut-out with no matching declared screen on its border fails without rewriting the picture. For a nonuniform background that cannot be keyed by color, a cut-out sidecar may supply `outline` with the original PNG's `width`, `height` and `rings` of `[x, y]` vertices in source pixels. The outline replaces color keying for that source; nested rings clear enclosed gaps. Supersampled coverage softens the edge and multiplies any source alpha. For black mattes, the darkest retained paint is lifted just outside the reserved key range without reducing its coverage. Regenerating an outlined cut-out from scratch requires its original, uncropped PNG.

PNG inputs are limited to 67,108,864 pixels (64 Mi pixels) before decoding; reduce a larger source proportionally before importing it. The command crops zero-alpha margins (retaining a single alpha edge when a solid rectangular cut-out would otherwise become opaque), downsizes proportionally only when the cropped longer side exceeds 2048 pixels, and writes RGBA PNG in place. If averaging removes the last fully transparent pixels of a cut-out, the export gets a transparent edge without clearing the averaged paint or exceeding the size limit. It adds `sha256` to the sidecar; a matching hash leaves the picture and sidecar untouched. The sidecar and the picture's presence do not register a runtime binding. Reference pictures and sidecars are not selected as runtime exports.

Verification never processes pictures in place. The delivered-picture test checks PNG format, dimensions, visible subject, sidecar digest, and fully transparent pixels and key removal on cut-outs, without requiring any particular corner to be empty. It independently rejects green-screen residue at the 64-channel margin on every cut-out, regardless of its declared screen. For selected painted cut-outs, it also bounds the visible silhouette and checks landmarks for retained paint and clear gaps (for example, Sol's collars, the openings in the service grille, and the opening under the medical case handle).

From the repository root, run `go run ./cmd/tbtdcontent generate` to prepare art and `go test ./docs/the-last-receipt ./internal/tbtd/content ./cmd/tbtdcontent` to verify it. The schedule test checks for a regular PNG and sidecar for every row, checks sidecar sizes and source keys, and rejects extra files in `content/art`. Use the processed PNGs and their sidecars with the [picture schedule](../the-last-receipt/asset-schedule.md) for binding; only runtime rows are eligible for registration. For a generation error, use the name printed by the command to check the sidecar against the scheduled row and the original source; to re-extract a cut-out, restore its original before generating again.
