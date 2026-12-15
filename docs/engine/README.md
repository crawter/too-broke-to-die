# The Last Receipt engine

The engine implements the accepted Revision 4 digest on the retained deterministic game system. It is not a replacement creative plan. The Revision 4 PDD is unavailable in this checkout and was not read; the supplied digest and Lantern Quay screenplay govern. Only Lantern Quay is shipped as an authored playable level here. The canonical registry describes the full ten-level campaign without pretending that absent levels are installed.

## Content entry points

1. `content.LoadLevels(ctx, filesystem)` discovers `content/data/levels/*.json` and `content/data/bosses/*.json`. Every direct JSON child is strictly decoded; filenames equal identities. There is no template-bay or institution expansion and no special exemption for other boss formats.
2. `content.LoadEnglish(ctx, filesystem)` discovers the shared `content/catalogue/en/*.json` documents and `en/levels/*.json` text. `Text.Entry`, `ForReference` and `Render` retain lookup, source order and exact named substitutions. RF-12 keeps `TXT-REASON-REGEN-EVIDENCE`: **Save the proof before regenerating.**
3. `set.Validate(content.Incremental, text)` checks geometry, ownership, canonical references, scene units, recovery declarations and text keys while permitting registered references to absent levels. `content.Complete` requires all ten levels, seven ordinary receipts, two bosses, the separate declaration, closing certification and one ending, with every reference resolved. Numeric mode 1 is reserved and refused.
4. `content.NewLevelCampaign(ctx, set)` freezes validated data and adapts task bindings to the retained services. `campaign.New`, `simulation.NewLevelWorld` and `session.NewWithLevels` consume it. There are no synthetic tickets, batch encounters or story-stage rewards. Acceptance, reset, abandonment, certification, observations, checkpoints, boss victories and closing remain prepare/commit/publish operations. Only exact snapshot acknowledgment publishes proof; closing seals further mutation.

See [data-contract.md](data-contract.md) for schemas and canonical IDs; [campaign.md](campaign.md), [level-world.md](level-world.md), [level-session.md](level-session.md) and [bosses.md](bosses.md) describe the runtime contracts. Movement, limb channels, combat, service mechanics and the 120 Hz tick are retained, not retuned. English objective, rejection and state keys carry presentation meaning without renderer-side rules inferred from prose. Receiver/plate evidence protection remains keyed by attempt, limb and holder through both regeneration boundaries and releases only on exact proof acknowledgment.

[Lantern Quay](lantern-quay.md) is the delivered three-section route: safe detach/replace tutorial and traversal, Freight with a private pending receipt and saved toll gate, then ordered readable evidence and atomic normal exit. Its authored data and English screenplay live in `content/data/levels/lantern-quay.json` and `content/catalogue/en/levels/lantern-quay.json`. Later level authors use the registry, level model and catalogue structure without changing canonical IDs.

`internal/tbtd/contenttest` holds synthetic retained-behavior fixtures, not shipped story content. `internal/tbtd/levels` supplies the display-free session harness, controllable in-memory progress boundary and reusable `RunLanternQuay` route for repository or packaged filesystems. It drives real session input, proposals, failures, mismatches, acknowledgment and restart; it does not replace the implementation with a mock campaign.

## Manifest generation and read-only handoff

From the repository root:

```sh
go run ./cmd/tbtdcontent generate
go run ./cmd/tbtdcontent verify -mode development-proxy
```

Only **generate** writes `content/manifest.json`, through its staging/atomic-install contract. **verify** generates canonical bytes in memory, compares the committed bytes exactly and validates the selected mode without repairing anything. Release is the default (`verify` or `verify -mode release`); development-proxy is explicit opt-in. Regenerate after authorized register changes, then verify the installed artifact. A stale, malformed or invalid artifact fails rather than being rewritten by a check. Tests use isolated inputs and never depend on the checkout artifact being current.

Schema 2 retains Final exactly when status is accepted. Proxy records have no runtime export or accepted provenance; release rejects them. Reference-only and rejected records have no runtime export and are not loaded. The four manifest inputs are the visual, audio, font and provenance registers in `content/catalogue/`, plus explicitly referenced deliveries and evidence. They are intentionally empty until production registration. Level, boss and English-text documents are **not** manifest inputs. The runtime digest hashes generated manifest bytes rather than trusting the artifact. [manifest.md](manifest.md) and [verification](../verification.md) give the detailed contracts.

Asset-binding takes the campaign IDs, level model, schema-2 generator/modes and artifact, populates explicit visual bindings and inspection records, and regenerates. Audio-integration regenerates after that; release-packaging regenerates last. Audio/font generation and media directories are independently owned; this engine does not deliver or generate final images, audio or fonts. Development proxies are not accepted final media, and release correctly refuses an empty runtime inventory. Runtime loaders use shared plus the current `level-<level-id>` group. The renderer consumes loaded proxy status without another mode flag; renderer-presentation owns the persistent DEV PROXY ART label.

## Regression and evidence boundaries

Ordinary Go tests in `internal/tbtd/content` include a recursive identity scan of every shipped file under `content/` (including paths, asset records and the manifest) and every repository Go source. Root documentation and Git metadata are excluded, not unknown filenames or large content. The scan checks retired identities/APIs and Cyrillic, including escaped string values; internal module imports, package names, new presentation keys and retained family codes are not creative contamination. JSON, text and Markdown exports with invalid UTF-8 fail closed rather than bypassing inspection. Binary export paths are checked without interpreting compressed media as text; this does not replace visual inspection. Deliberately contaminated isolated fixtures test the scanner itself. Symlinks fail closed rather than hiding uninspected content.

Focused checks include:

```sh
go test ./internal/tbtd/content ./internal/tbtd/contenttest ./cmd/tbtdcontent
go test ./internal/tbtd/campaign ./internal/tbtd/simulation ./internal/tbtd/session
go test -race ./internal/tbtd/levels ./internal/tbtd/platform ./cmd/tbtd
go vet ./internal/tbtd/content ./internal/tbtd/platform ./cmd/tbtd ./cmd/tbtdcontent
go build ./...
```

Use gofmt and the repository lint configuration on changed files. The lane's fast check discovers these ordinary tests; no test runs the full check script recursively or repairs a generated artifact. The inherited mechanics pins and RF-12 suites remain required. Display-dependent tests skip without DISPLAY, and a skip is not a pass.

These are procedures and scripted coverage, not execution results. No command execution is claimed by this document. Human approval of the first frame, body rig, scale, UI, native playback and muted/smallest-window readability is separate and unexecuted here. Scripted route success cannot establish those approvals, a human first-clear duration, final asset production, independent literary/directorial approval or release qualification. See [G0](../g0-baseline.md) for its separately recorded evidence limits.
