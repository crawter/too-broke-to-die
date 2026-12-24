# Asset manifest inputs

The asset inventory is separate from campaign authoring and locale validation. `GenerateManifest` reads exactly these catalogue registers, plus files explicitly referenced by their delivery and rights records:

- `content/catalogue/visuals.json`: `{"schema_version":1,"records":[]}`, with independent `VisualRecord` requirements. `LoadVisualAssets(ctx, filesystem)` reads this register without a campaign or locale argument. It never synthesizes requirements from campaign IDs.
- `content/catalogue/audio.json` and `content/catalogue/fonts.json`: `{"schema_version":1,"records":[]}`, with explicit `ManifestRecord` entries carrying the existing Audio or Font requirement block. Audio kinds are music, ambience, effect, stinger, vocal, audio-tail and audio-mix; font records have kind font. Delivery/provenance is supplied through the provenance register. Records require explicit schema-2 status and Final values.
- `content/catalogue/provenance.json`: schema 1, review policy, deliveries, sources and optional components. The shared delivery, audio, font, rights, notices and component structures remain available. Runtime dependencies receive unresolved component review records; no font component is inferred without registration.

The media registers are intentionally empty pending asset binding and audio integration. With no registered fonts, development loading borrows the built-in face and marks it proxy without inventing manifest records; a partially populated or invalid font inventory never uses that empty-register fallback. Release loading still requires registered, accepted faces. Glyph discovery reads the shared and per-level English catalogue independently of manifest text records. Generation accepts empty inventories; release verification refuses an empty runtime inventory. Neither empty registers nor development-proxy verification establish completed release assets. No final artwork, audio or font is delivered by an inventory record.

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

Use the picture's scheduled size and background color. Full frames set `cutout` to `false` and omit `background`. For an opaque cut-out input, the declared key must be visible on the outer border within 8 values per RGB channel. The command keys that color throughout the image, including enclosed gaps. For input with any existing transparency it does not key any pixels, even pixels matching the declared color. It never guesses a key from the corners. An opaque cut-out with no declared key on its border fails without rewriting the picture.

The command crops zero-alpha margins (retaining a single alpha edge when a solid rectangular cut-out would otherwise become opaque), downsizes proportionally only when the cropped longer side exceeds 2048 pixels, and writes RGBA PNG in place. It adds `sha256` to the sidecar; a matching hash leaves the picture and sidecar untouched. The sidecar and the picture's presence do not register a runtime binding. Reference pictures and sidecars are not selected as runtime exports.

Verification never processes pictures in place. The delivered-picture test checks PNG format, dimensions, visible subject, sidecar digest and cut-out alpha and key removal without requiring any particular corner to be empty.
