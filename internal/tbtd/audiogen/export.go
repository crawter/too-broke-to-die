// Copyright (C) 2026 crawter
// All rights reserved.

package audiogen

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
)

const (
	waveHeaderBytes = 44
	pcmBytes        = 2
	pcmFormat       = 1
	monoChannels    = 1
	pcmBits         = 16
)

// ErrVorbisUnavailable means no Ogg encoder was supplied at the command boundary.
// Short cues and the synthesis provenance can still be produced; streams must
// not be registered, packed or replaced with WAV files.
var ErrVorbisUnavailable = errors.New("ogg Vorbis production unexecuted: supply -ffmpeg with a maintainer-installed FFmpeg executable supporting libvorbis")

// ProductionStatus records production, never artistic acceptance.
type ProductionStatus string

const (
	// Produced means bytes were written and measured in this generator run.
	Produced ProductionStatus = "produced"
	// Unexecuted means synthesis exists but the required encoding did not run.
	Unexecuted ProductionStatus = "unexecuted"
	// Failed means encoding or validation was attempted but did not succeed.
	Failed ProductionStatus = "failed"
)

// Export records one integration candidate and its complete source parameters.
type Export struct {
	Recipe    Recipe           `json:"recipe"`
	Status    ProductionStatus `json:"status"`
	Path      string           `json:"path,omitempty"`
	SHA256    string           `json:"sha256,omitempty"`
	Bytes     int              `json:"bytes,omitempty"`
	Frames    int              `json:"frames"`
	LoopStart int              `json:"loop_start_sample"`
	LoopEnd   int              `json:"loop_end_sample"`
	Metrics   Metrics          `json:"source_pcm_metrics"`
	Decoded   *Metrics         `json:"decoded_ogg_metrics,omitempty"`
	Encoding  *Encoding        `json:"encoding,omitempty"`
	Blocker   string           `json:"blocker,omitempty"`
}

// Inventory is separate from the release manifest, which integration owns.
// It is generated only from actual synthesis and export operations.
type Inventory struct {
	Generator     string   `json:"generator"`
	Version       int      `json:"version"`
	SampleRate    int      `json:"sample_rate"`
	Channels      int      `json:"channels"`
	Source        string   `json:"source"`
	Qualification string   `json:"qualification"`
	Exports       []Export `json:"exports"`
}

// Generate writes original WAV cues and synthesis provenance beneath output.
// It returns ErrVorbisUnavailable after writing a truthful record of the
// unencoded streams. No runtime file is emitted for an unencoded stream.
func Generate(ctx context.Context, output string) (_ Inventory, err error) {
	defer mon.Task()(&ctx)(&err)

	return GenerateWithEncoder(ctx, output, nil)
}

// GenerateWithEncoder writes WAV cues, validated Ogg beds, and measured
// provenance. A nil encoder records stream production as unexecuted. Encoding
// failures never fall back to WAV or claim compressed qualification.
func GenerateWithEncoder(ctx context.Context, output string, encoder VorbisEncoder) (_ Inventory, err error) {
	defer mon.Task()(&ctx)(&err)

	root, err := openOutput(ctx, output)
	if err != nil {
		return Inventory{}, err
	}
	defer func() { err = errors.Join(err, root.Close()) }()

	inventory := Inventory{
		Generator:     "tbtdaudio",
		Version:       1,
		SampleRate:    SampleRate,
		Channels:      monoChannels,
		Source:        "Original mathematical synthesis in internal/tbtd/audiogen; oscillators and seeded xorshift32 noise; no third-party recordings. Audio follows the repository's copyright terms.",
		Qualification: "Sample peak, unweighted whole-buffer RMS, DC and source loop seam checked by generator. Produced Ogg streams additionally pass raylib decoding, exact frame count, and decoded levels/seam checks. These are not LUFS or listening approval. Qualitative listening and device playback unexecuted; stream production status is per export.",
	}
	var productionErr error
	for _, recipe := range Recipes(ctx) {
		pcm, synthErr := Synthesize(ctx, recipe)
		if synthErr != nil {
			return inventory, synthErr
		}
		metrics, validationErr := Validate(ctx, pcm)
		if validationErr != nil {
			return inventory, validationErr
		}
		export := Export{Recipe: recipe, Frames: len(pcm.Samples), LoopStart: pcm.LoopStart, LoopEnd: pcm.LoopEnd, Metrics: metrics}
		if recipe.Kind == Stream {
			streamErr := exportStream(ctx, root, pcm, encoder, &export)
			productionErr = errors.Join(productionErr, streamErr)
			inventory.Exports = append(inventory.Exports, export)
			if ctx.Err() != nil {
				return inventory, errors.Join(productionErr, ctx.Err())
			}
			continue
		}
		data, waveErr := WAV(ctx, pcm)
		if waveErr != nil {
			return inventory, waveErr
		}
		name := recipe.ID + ".wav"
		if err = root.WriteFile(name, data, 0644); err != nil {
			return inventory, fmt.Errorf("write %s: %w", name, err)
		}
		export.Status, export.Path = Produced, filepath.ToSlash(filepath.Join("content", "audio", name))
		export.Bytes, export.SHA256 = len(data), digest(ctx, data)
		inventory.Exports = append(inventory.Exports, export)
	}
	if err = writeJSON(ctx, root, "provenance.json", inventory); err != nil {
		return inventory, err
	}
	return inventory, productionErr
}

func exportStream(ctx context.Context, root *os.Root, pcm PCM, encoder VorbisEncoder, export *Export) (err error) {
	defer mon.Task()(&ctx)(&err)

	if encoder == nil {
		export.Status, export.Blocker = Unexecuted, ErrVorbisUnavailable.Error()
		return ErrVorbisUnavailable
	}
	export.Status = Failed
	defer func() {
		if err != nil {
			export.Blocker = err.Error()
		}
	}()

	stream, err := encoder.Encode(ctx, pcm)
	if err != nil {
		return fmt.Errorf("encode %s: %w", export.Recipe.ID, err)
	}
	metrics, err := ValidateVorbis(ctx, stream.Data, pcm)
	if err != nil {
		return fmt.Errorf("qualify %s: %w", export.Recipe.ID, err)
	}
	if stream.Encoding.Tool == "" || stream.Encoding.Version == "" || len(stream.Encoding.Args) == 0 {
		return errors.New("encoder omitted production provenance")
	}
	name := export.Recipe.ID + ".ogg"
	if err = root.WriteFile(name, stream.Data, 0644); err != nil {
		return fmt.Errorf("write %s: %w", name, err)
	}
	export.Status, export.Path = Produced, filepath.ToSlash(filepath.Join("content", "audio", name))
	export.Bytes, export.SHA256 = len(stream.Data), digest(ctx, stream.Data)
	export.Decoded, export.Encoding = &metrics, &stream.Encoding
	return nil
}

// WAV serializes validated mono PCM16 as a standard RIFF/WAVE file accepted by
// the desktop's LoadWaveFromMemory(".wav", ...) boundary.
func WAV(ctx context.Context, pcm PCM) (_ []byte, err error) {
	defer mon.Task()(&ctx)(&err)

	if _, err = Validate(ctx, pcm); err != nil {
		return nil, err
	}
	dataSize := len(pcm.Samples) * pcmBytes
	// Validate bounds the buffer to one minute, below uint32 RIFF sizes.
	data := make([]byte, waveHeaderBytes+dataSize)
	copy(data, "RIFF")
	binary.LittleEndian.PutUint32(data[4:], uint32(len(data)-8))
	copy(data[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(data[16:], 16)
	binary.LittleEndian.PutUint16(data[20:], pcmFormat)
	binary.LittleEndian.PutUint16(data[22:], monoChannels)
	binary.LittleEndian.PutUint32(data[24:], SampleRate)
	binary.LittleEndian.PutUint32(data[28:], SampleRate*pcmBytes)
	binary.LittleEndian.PutUint16(data[32:], pcmBytes)
	binary.LittleEndian.PutUint16(data[34:], pcmBits)
	copy(data[36:], "data")
	binary.LittleEndian.PutUint32(data[40:], uint32(dataSize))
	for i, sample := range pcm.Samples {
		// Validation bounds sample amplitude before rounding; uint16 preserves
		// the signed PCM16 two's-complement representation, including negatives.
		value := int16(math.Round(sample * pcmScale))
		binary.LittleEndian.PutUint16(data[waveHeaderBytes+i*pcmBytes:], uint16(value))
	}
	return data, nil
}

func openOutput(ctx context.Context, output string) (_ *os.Root, err error) {
	defer mon.Task()(&ctx)(&err)

	if output == "" {
		return nil, errors.New("output directory is required")
	}
	if err = os.MkdirAll(output, 0755); err != nil {
		return nil, fmt.Errorf("create output: %w", err)
	}
	root, err := os.OpenRoot(output)
	if err != nil {
		return nil, fmt.Errorf("open output: %w", err)
	}
	return root, nil
}

func writeJSON(ctx context.Context, root *os.Root, name string, value any) (err error) {
	defer mon.Task()(&ctx)(&err)

	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	return root.WriteFile(name, append(data, '\n'), 0644)
}

func digest(ctx context.Context, data []byte) string {
	defer mon.Task()(&ctx)(nil)

	hash := sha256.Sum256(data)
	return hex.EncodeToString(hash[:])
}
