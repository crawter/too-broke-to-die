# Original audio production

`go run ./cmd/tbtdaudio generate` synthesizes The Last Receipt's audio from
`internal/tbtd/audiogen`. It opens no playback device, uses no network, samples
or third-party recordings, and does not modify the content manifest or catalogue.
Use `-out DIRECTORY` to produce audition material outside the checkout.
Only intentional runtime exports and their reproducible provenance belong here.

The generator writes 22 short mono PCM16 WAV cues at 48 kHz and
`provenance.json`. This is production metadata for audio-integration, not a
release manifest or artistic acceptance. It records every pulse's duration,
frequency sweep, gain, noise mix, seed and envelope decay, every loop partial,
the target peak, exact frames, loop bounds, SHA-256, bytes and measured levels.
The mathematical model and attack/release fractions are versioned in the Go
source. Original synthesized audio follows the repository's copyright terms;
Noto's separate OFL notice does not license the audio.

## Stream encoding prerequisite

The supplied check image has no Ogg Vorbis encoder, and this implementation adds
no encoder dependency or installer. **Ogg production is unexecuted until the
production command actually runs with an encoder.** With no `-ffmpeg` option,
`generate` returns non-zero with `ErrVorbisUnavailable` after exporting the short
cues and a provenance inventory. The four stream recipes are synthesized and
source-validated in memory, recorded as `unexecuted` with no export path or hash,
and never substituted by WAV files.

A maintainer can supply an FFmpeg installation built with libvorbis, then run:

```
go run ./cmd/tbtdaudio generate -ffmpeg /usr/bin/ffmpeg
```

The Go adapter passes validated WAV bytes through pipes with fixed Vorbis quality
6, mono 48 kHz, bitexact muxing, serial offset 0, and LOOPSTART/LOOPEND comments.
It records the actual build banner and full arguments in each produced stream's
provenance. It invokes no shell, installs nothing, has bounded output buffers,
and enforces a 30-second deadline per process. A requested but missing executable
fails before creating outputs. An encoding or validation failure is recorded as
`failed`, never `produced` or `unexecuted`, and makes generation fail.

Before any Ogg file is written, raylib decodes it without opening a playback
device. The generator requires the exact source frame count, mono 48 kHz, and
valid decoded RMS, peak, DC and loop seam, recording the decoded measurements
separately from source PCM measurements. Source checks alone do not qualify
compressed boundaries. The encoder tests run on an equipped check image and
explicitly skip as unexecuted when FFmpeg is absent. No Ogg success is mocked.
Reproducibility is checked by producing each stream twice using the same tool
build; a different FFmpeg/libvorbis build may produce different bytes.

Primary encoder documentation: FFmpeg Codecs, section “libvorbis”; FFmpeg
Protocols, section “pipe”; FFmpeg Formats, sections “Format Options” and “ogg”.

The four eight-second periodic stream recipes are `amb-quay`, `amb-interior`,
`amb-pumps` and optional `music-bed`. Each loop uses [0, 384000), an exclusive
sample-index end, at 48000 Hz. Integer oscillator cycles keep the source seam
continuous without an artificial fade-to-silence on every loop.

## Integration direction

- Grounded footsteps: `sfx-step-metal` and `sfx-step-wood`; do not trigger in air.
- Motion: `sfx-motion-jump`, `sfx-motion-evade`, `sfx-motion-land`.
- Collars: `sfx-limb-remove`, `sfx-limb-replace`, `sfx-limb-regenerate`.
- Combat: `sfx-hit` and the separate three-pulse rising
  `sfx-hit-lethal-warning`; `sfx-throw` and `sfx-throw-impact`.
- Machinery: `sfx-gate` (service grille, never the boarded historical gate),
  `sfx-gate-cart`, single bright `sfx-gate-cart-bell`, and lower
  `sfx-gate-pump-bell`. Repeat the pump bell at the two authored cycle events;
  no gameplay timing is baked into its file.
- Service: `sfx-service-accept`, `sfx-service-pending`, `sfx-service-saved`,
  `sfx-service-failed-save`, `sfx-service-refused`. Only an exact durable save
  acknowledgment may trigger the saved chime. Failed save uses two descending
  rough contacts, not the saved ascending three-note chime.
- `sfx-knock` is shared byte-for-byte by `pier-nine` and `vault`: contact at
  0.10 s, pause, contacts at 1.30 s and 1.58 s. Each lasts 0.12 s in a 2.4 s mono
  buffer. No delayed signal, reverberation, stereo placement or implied entity.
  The caption must name **Sol's perception**, not an objective external source.

Audio-integration owns runtime bindings, captions, groups (master/music/SFX),
priority and silence during dialogue and the knock. Warnings and evidence must
remain understandable with all audio muted. It must not register unexecuted
records. The accepted presentation and sound direction supplies the source,
perspective and priority, with the Library's `visual-director.md`, “Interactive
and sound direction”, as supporting context.

## Validation and audition

Source/export checks use a sample peak ceiling of 0.5 (at least 6 dBFS headroom),
whole-buffer unweighted RMS in [-48, -14] dBFS, absolute DC at most 0.005 and a
loop seam at most 0.002. Cues have zero-valued ends and are peak-normalized before
PCM16 quantization; measurements are made on those quantized samples. These are
explicit engineering checks, **not** integrated LUFS, true-peak certification,
listening approval or a guarantee against clipping when multiple cues mix.

Focused checks, to run in an equipped image:

```
go build ./cmd/tbtdaudio ./internal/tbtd/audiogen
go vet ./cmd/tbtdaudio ./internal/tbtd/audiogen
go test ./cmd/tbtdaudio ./internal/tbtd/audiogen
gofmt -l cmd/tbtdaudio internal/tbtd/audiogen
```

Tests use the actual raylib WAV and Ogg decoders without opening a display or device.
They generate files only in test-owned temporary directories, never repair this
checkout, and do not establish device playback or human listening approval.
Qualitative listening and device playback require separate qualification.
Materialize and commit the WAV files and generated provenance before
integrating this directory. This README describes production and validation;
it is not an execution record or listening approval.
