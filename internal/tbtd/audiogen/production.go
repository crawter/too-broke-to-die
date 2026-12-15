// Copyright (C) 2026 crawter
// All rights reserved.

package audiogen

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
)

var _ clipDecoder = nativeClipDecoder{}

const synthesisVersion = "receipt-synthesis-v1"

var cueName = regexp.MustCompile(`^[a-z][a-z0-9]*(-[a-z0-9]+)*$`)

// AudioExport records actual encoded bytes and decoded measurements, not approval.
type AudioExport struct {
	Recipe       Recipe       `json:"recipe"`
	File         string       `json:"file"`
	SHA256       string       `json:"sha256"`
	Frames       int          `json:"frames"`
	SampleRate   int          `json:"sample_rate"`
	Channels     int          `json:"channels"`
	LoopStart    int          `json:"loop_start_sample"`
	LoopEnd      int          `json:"loop_end_sample"`
	Measurements Measurements `json:"decoded_measurements"`
}

// AudioProvenance retains parameters and checks for later asset registration.
// It does not certify listening quality or device playback.
type AudioProvenance struct {
	Generator string        `json:"generator"`
	Source    string        `json:"source"`
	Encoder   string        `json:"stream_encoder"`
	Exports   []AudioExport `json:"exports"`
}

// Generator owns production orchestration and borrows its external stream encoder.
type Generator struct {
	encoder StreamEncoder
	decoder clipDecoder
}

// clipDecoder is the native encoded-audio boundary.
type clipDecoder interface {
	Decode(ctx context.Context, format Format, data []byte) (Clip, error)
}

type nativeClipDecoder struct{}

func (nativeClipDecoder) Decode(ctx context.Context, format Format, data []byte) (Clip, error) {
	return Decode(ctx, format, data)
}

// New requires an Ogg encoder even when production starts with one-shots.
func New(encoder StreamEncoder) (*Generator, error) {
	if encoder == nil {
		return nil, errors.New("ogg vorbis encoder is required")
	}
	return &Generator{encoder: encoder, decoder: nativeClipDecoder{}}, nil
}

// Generate produces every cue, validating the encoded round trip before writing.
// The provenance file is installed last. No output is written on synthesis/encoding failure.
func (generator *Generator) Generate(ctx context.Context, directory string) (err error) {
	defer mon.Task()(&ctx)(&err)

	return generator.generate(ctx, directory, Recipes())
}

func (generator *Generator) generate(ctx context.Context, directory string, recipes []Recipe) (err error) {
	defer mon.Task()(&ctx)(&err)

	if generator == nil || generator.encoder == nil || generator.decoder == nil {
		return errors.New("audio generator requires a stream encoder")
	}
	provenance := AudioProvenance{Generator: synthesisVersion, Source: "original mathematical synthesis; no recordings", Encoder: "FFmpeg libvorbis; quality 5; 48000 Hz mono"}
	files := make(map[string][]byte, len(recipes)+1)
	order := make([]string, 0, len(recipes)+1)
	for _, recipe := range recipes {
		if !cueName.MatchString(recipe.ID) {
			return errors.New("invalid cue identifier")
		}
		name := recipe.ID + "." + string(recipe.Format)
		if _, exists := files[name]; exists {
			return fmt.Errorf("duplicate cue %s", recipe.ID)
		}
		data, record, renderErr := generator.render(ctx, recipe)
		if renderErr != nil {
			return fmt.Errorf("produce %s: %w", recipe.ID, renderErr)
		}
		files[name] = data
		order = append(order, name)
		provenance.Exports = append(provenance.Exports, record)
	}
	data, err := json.MarshalIndent(provenance, "", "  ")
	if err != nil {
		return err
	}
	files["provenance.json"] = append(data, '\n')
	order = append(order, "provenance.json")

	return installFiles(ctx, directory, order, files)
}

func (generator *Generator) render(ctx context.Context, recipe Recipe) (_ []byte, _ AudioExport, err error) {
	defer mon.Task()(&ctx)(&err)

	clip, err := Synthesize(ctx, recipe)
	if err != nil {
		return nil, AudioExport{}, err
	}
	data, err := WAVBytes(ctx, clip)
	if err != nil {
		return nil, AudioExport{}, err
	}
	if recipe.Format == Vorbis {
		data, err = generator.encoder.Encode(ctx, data)
		if err != nil {
			return nil, AudioExport{}, err
		}
	}
	decoded, err := generator.decoder.Decode(ctx, recipe.Format, data)
	if err != nil {
		return nil, AudioExport{}, err
	}
	if len(decoded.Samples) != len(clip.Samples) || decoded.Channels != clip.Channels {
		return nil, AudioExport{}, errors.New("encoded frame count or channels changed")
	}
	decoded.LoopStart, decoded.LoopEnd = clip.LoopStart, clip.LoopEnd
	measurements, err := Validate(ctx, decoded)
	if err != nil {
		return nil, AudioExport{}, err
	}
	record := AudioExport{
		Recipe:       recipe,
		File:         recipe.ID + "." + string(recipe.Format),
		SHA256:       digest(ctx, data),
		Frames:       len(decoded.Samples) / decoded.Channels,
		SampleRate:   decoded.SampleRate,
		Channels:     decoded.Channels,
		LoopStart:    decoded.LoopStart,
		LoopEnd:      decoded.LoopEnd,
		Measurements: measurements,
	}

	return data, record, nil
}

func installFiles(ctx context.Context, directory string, order []string, files map[string][]byte) (err error) {
	defer mon.Task()(&ctx)(&err)

	if err = os.MkdirAll(directory, 0755); err != nil {
		return err
	}
	root, err := os.OpenRoot(directory)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	for _, name := range order {
		if err = ctx.Err(); err != nil {
			return err
		}
		if filepath.Base(name) != name || name == "." {
			return errors.New("invalid export filename")
		}
		if err = installFile(ctx, root, name, files[name]); err != nil {
			return err
		}
	}

	return nil
}

func installFile(ctx context.Context, root *os.Root, name string, data []byte) (err error) {
	defer mon.Task()(&ctx)(&err)

	temporary := ".tbtdaudio-" + rand.Text()
	file, err := root.OpenFile(temporary, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
	if err != nil {
		return err
	}
	defer func() {
		if removeErr := root.Remove(temporary); removeErr != nil && !errors.Is(removeErr, os.ErrNotExist) {
			err = errors.Join(err, removeErr)
		}
	}()
	_, writeErr := file.Write(data)
	if err = errors.Join(writeErr, file.Close()); err != nil {
		return err
	}

	return root.Rename(temporary, name)
}

func digest(ctx context.Context, data []byte) string {
	defer mon.Task()(&ctx)(nil)

	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}
