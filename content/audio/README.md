# The Last Receipt — audio production handoff

This directory intentionally contains no media or production provenance. The generator
and tests are preparation, not generated assets, listening approval, playback evidence
or verified device playback. Audio production is a separate outstanding production step;
no executor has been assigned to it.

From the repository root, on a production machine:

```sh
go run ./cmd/tbtdaudio generate -ffmpeg <path>
```

Replace `<path>` with an installed FFmpeg executable built with **libvorbis**. Go and
the repository's native raylib build dependencies are also needed. FFmpeg is an
external production prerequisite, not a Go dependency and not supplied by the check
image. The official encoder documentation is `https://ffmpeg.org/ffmpeg-codecs.html#libvorbis`.
The generator explicitly selects `libvorbis` at quality 5 and fails if it is unavailable.
It never writes WAV data with an Ogg extension or substitutes one-shots for streams.
Use `-out <directory>` to produce an isolated bundle instead of writing here.

## Stable cue keys

`audiogen.Recipes()` is the canonical ordered inventory. These IDs are the keys for
later explicit event/asset bindings; do not infer cues from event-name prefixes.

| Family | Recipe IDs | Export |
| --- | --- | --- |
| amb-quay | amb-quay | Ogg Vorbis |
| amb-interior | amb-interior | Ogg Vorbis |
| amb-pumps | amb-pumps | Ogg Vorbis |
| music-bed (optional at playback) | music-bed | Ogg Vorbis |
| sfx-step | sfx-step-metal, sfx-step-wood | WAV |
| sfx-motion | sfx-motion-jump, sfx-motion-land, sfx-motion-evade | WAV |
| sfx-limb | sfx-limb-detach, sfx-limb-attach, sfx-limb-regenerate | WAV |
| sfx-hit | sfx-hit-body, sfx-hit-metal, sfx-hit-lethal-warning | WAV |
| sfx-throw | sfx-throw-release, sfx-throw-impact, sfx-throw-refill | WAV |
| sfx-gate | sfx-gate-open, sfx-gate-close, sfx-gate-cart-bell, sfx-gate-pump-bell | WAV |
| sfx-service | sfx-service-accept, sfx-service-saved, sfx-service-save-failed | WAV |
| sfx-knock | sfx-knock | WAV |

That is 26 original mathematical recipes, with no third-party recordings. Short cues
are signed 16-bit PCM WAV. All exports are 48 kHz mono. The four streams loop over
`[0, frames)`, in decoded sample frames, with the exclusive end recorded in provenance.
The generator decodes every encoded export through raylib, checks actual frame count,
channel count, sample rate, finite PCM, loop bounds and boundary discontinuity before
publishing any files. There are no persistent intermediate WAV streams.

`provenance.json` is written only by production, after all 26 exports have passed the
encoded round-trip checks. It records the synthesis version, complete recipe parameters
(including seeds, frequencies, envelopes and onset times), encoded SHA-256 hashes,
decoded dimensions, loops and measured levels. Each export is installed by rename;
provenance is installed last. An interrupted file-installation phase may leave a partial
bundle, which is not accepted media. Run production again and verify it before registration.
Do not edit provenance by hand or treat its existence as a listening review.

## Sound direction and acceptance boundaries

The knock is one dry pulse at 0.100 s, silence, then two at 0.850 s and 1.100 s;
each lasts 0.120 s. It has no echo or reverb. **Use the same `sfx-knock` file** in
Pier Nine and Vault, with a default-on caption identifying Sol as perceiver, not an
external source. Prefer silence during dialogue and the knock. Pump and cart bells,
lethal warning and failed-save feedback have separate recipes and distinct waveforms.
Steps must remain silent in air. These are playback-binding obligations, not behaviors
that this standalone generator wires into the game.

Mastering checks use unweighted whole-clip RMS in dBFS, not LUFS, and sample peak,
not reconstructed true peak. Recipe targets are -30 dBFS for streams, -22 dBFS for
ordinary cues and -26 dBFS for the sparse knock, peak-limited to 0.75 before encoding.
Decoded exports must remain between -42 and -12 dBFS RMS, at or below 0.89 sample
peak, and within 0.02 amplitude across the loop seam. These mechanical checks do not
establish perceived loudness, timbral quality, mix balance or an inaudible loop.

Focused checks (when a command runner is available):

```sh
go test ./cmd/tbtdaudio ./internal/tbtd/audiogen
go vet ./cmd/tbtdaudio ./internal/tbtd/audiogen
golangci-lint run ./cmd/tbtdaudio/... ./internal/tbtd/audiogen/...
```

The in-memory tests need no display, audio device, font download or production media.
The real FFmpeg production test uses test-owned temporary output and skips explicitly
when FFmpeg is absent; if FFmpeg is found but libvorbis or round-trip validation fails,
the test fails. A skipped test is not evidence of Ogg production.

Ogg production, qualitative listening and actual device playback remain unexecuted
unless their corresponding commands/tests are actually run and results recorded.
The game resolves events and captions through `content/data/audio/bindings.json`.
Manifest generation registers a file as accepted only after checking its recorded
recipe, hash, native decode, dimensions, loops and decoded signal measurements.
Present but invalid files fail; absent cues remain silent proxies in explicit
`development-proxy` mode, with captions independent of the device and volume controls.
Release remains fail-closed on missing, proxy or invalid assets.

After a production bundle is installed, refresh the generated release artifact explicitly:

```sh
go run ./cmd/tbtdcontent generate
go run ./cmd/tbtdcontent verify -mode development-proxy
```

`verify` is read-only; its default mode is `release`, which also requires accepted
visual assets, fonts and dependency notices. Generating a manifest is not listening
approval or evidence that audio production or native playback ran. No audio executor
has been assigned. The manual font offer does not assign audio production to the person.
