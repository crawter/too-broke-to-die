// Copyright (C) 2026 crawter
// All rights reserved.

package audiogen

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

var (
	_ StreamEncoder = (*controlledEncoder)(nil)
	_ StreamEncoder = (*fixtureStreamCodec)(nil)
	_ clipDecoder   = (*fixtureStreamCodec)(nil)
)

type controlledEncoder struct {
	data []byte
	err  error
}

func (encoder *controlledEncoder) Encode(ctx context.Context, _ []byte) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return encoder.data, encoder.err
}

// fixtureStreamCodec controls the external codec boundary, not synthesis,
// decoded-sample validation, publication or provenance generation.
type fixtureStreamCodec struct {
	encoded []byte
	clip    Clip
	wav     []byte
}

func (codec *fixtureStreamCodec) Encode(ctx context.Context, wav []byte) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	codec.wav = bytes.Clone(wav)
	return bytes.Clone(codec.encoded), nil
}

func (codec *fixtureStreamCodec) Decode(ctx context.Context, format Format, data []byte) (Clip, error) {
	if err := ctx.Err(); err != nil {
		return Clip{}, err
	}
	if format != Vorbis || !bytes.Equal(data, codec.encoded) {
		return Clip{}, errors.New("unexpected stream decoder input")
	}
	return codec.clip, nil
}

func TestStreamProductionWithControlledCodec(t *testing.T) {
	codec := &fixtureStreamCodec{
		encoded: []byte("test stream payload; native codec substituted"),
		clip:    Clip{Samples: make([]float64, 384000), SampleRate: 48000, Channels: 1},
	}
	for i := range codec.clip.Samples {
		codec.clip.Samples[i] = .03125
	}
	generator := &Generator{encoder: codec, decoder: codec}
	directory := t.TempDir()
	recipes := []Recipe{recipeByID(t, "amb-quay")}

	err := generator.generate(t.Context(), directory, recipes)
	if err != nil {
		t.Fatal(err)
	}

	data, err := os.ReadFile(filepath.Join(directory, "amb-quay.ogg"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(data, codec.encoded) {
		t.Fatal("stream production substituted WAV or changed encoded bytes")
	}
	wav, err := Decode(t.Context(), WAV, codec.wav)
	if err != nil {
		t.Fatal(err)
	}
	if wav.SampleRate != 48000 || wav.Channels != 1 || len(wav.Samples) != 384000 {
		t.Fatal("encoder did not receive the complete synthesized PCM as WAV")
	}
	data, err = os.ReadFile(filepath.Join(directory, "provenance.json"))
	if err != nil {
		t.Fatal(err)
	}
	var provenance AudioProvenance
	if err = json.Unmarshal(data, &provenance); err != nil {
		t.Fatal(err)
	}
	if len(provenance.Exports) != 1 {
		t.Fatalf("want one stream export, got %d", len(provenance.Exports))
	}
	record := provenance.Exports[0]
	sum := sha256.Sum256(codec.encoded)
	if record.File != "amb-quay.ogg" || record.SHA256 != hex.EncodeToString(sum[:]) || record.SampleRate != 48000 || record.Channels != 1 || record.Frames != 384000 || record.LoopStart != 0 || record.LoopEnd != 384000 {
		t.Fatalf("incorrect stream export: %+v", record)
	}
	if record.Measurements.Peak != .03125 || math.Abs(record.Measurements.RMSDB-(-30.1029995664)) > .000001 {
		t.Fatalf("provenance must measure decoded output, not encoder input: %+v", record.Measurements)
	}
	entries, err := os.ReadDir(directory)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		t.Fatal("stream production must publish only the stream and its provenance")
	}
}

func TestOneShotProductionAndProvenance(t *testing.T) {
	directory := t.TempDir()
	generator, err := New(&controlledEncoder{})
	if err != nil {
		t.Fatal(err)
	}
	recipes := []Recipe{recipeByID(t, "sfx-knock"), recipeByID(t, "sfx-service-save-failed")}

	err = generator.generate(t.Context(), directory, recipes)
	if err != nil {
		t.Fatal(err)
	}

	data, err := os.ReadFile(filepath.Join(directory, "provenance.json"))
	if err != nil {
		t.Fatal(err)
	}
	var provenance AudioProvenance
	if err = json.Unmarshal(data, &provenance); err != nil {
		t.Fatal(err)
	}
	if len(provenance.Exports) != 2 || provenance.Generator != "receipt-synthesis-v1" || provenance.Source != "original mathematical synthesis; no recordings" {
		t.Fatalf("missing original-synthesis provenance: %+v", provenance)
	}
	for _, record := range provenance.Exports {
		exported, readErr := os.ReadFile(filepath.Join(directory, record.File))
		if readErr != nil {
			t.Fatal(readErr)
		}
		sum := sha256.Sum256(exported)
		if record.SHA256 != hex.EncodeToString(sum[:]) || record.Frames == 0 || record.SampleRate != 48000 || record.Channels != 1 || len(record.Recipe.Pulses) == 0 {
			t.Fatalf("invalid production record: %+v", record)
		}
	}
	before := append([]byte(nil), data...)
	if err = generator.generate(t.Context(), directory, recipes); err != nil {
		t.Fatal(err)
	}
	after, err := os.ReadFile(filepath.Join(directory, "provenance.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Fatal("repeat synthesis changed its provenance")
	}
}

func TestProductionFailurePublishesNothing(t *testing.T) {
	failure := errors.New("encoder unavailable")
	cases := []struct {
		name    string
		encoder *controlledEncoder
		want    error
	}{
		{name: "encoding error", encoder: &controlledEncoder{err: failure}, want: failure},
		{name: "WAV stream substitution", encoder: &controlledEncoder{data: bytes.Repeat([]byte("RIFF"), 20)}},
	}

	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			directory := t.TempDir()
			generator, err := New(test.encoder)
			if err != nil {
				t.Fatal(err)
			}
			recipes := []Recipe{recipeByID(t, "sfx-knock"), recipeByID(t, "amb-quay")}

			err = generator.generate(t.Context(), directory, recipes)

			if err == nil || (test.want != nil && !errors.Is(err, test.want)) {
				t.Fatalf("wrong error: %v", err)
			}
			entries, readErr := os.ReadDir(directory)
			if readErr != nil {
				t.Fatal(readErr)
			}
			if len(entries) != 0 {
				t.Fatal("failed production published files")
			}
		})
	}
}

func TestProductionRejectsUnsafeAndDuplicateIDs(t *testing.T) {
	cases := []struct {
		name string
		ids  []string
	}{
		{name: "parent path", ids: []string{"../outside"}},
		{name: "duplicate", ids: []string{"sfx-knock", "sfx-knock"}},
	}

	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			directory := t.TempDir()
			generator, err := New(&controlledEncoder{})
			if err != nil {
				t.Fatal(err)
			}
			recipes := make([]Recipe, 0, len(test.ids))
			for _, id := range test.ids {
				recipe := recipeByID(t, "sfx-knock")
				recipe.ID = id
				recipes = append(recipes, recipe)
			}

			err = generator.generate(t.Context(), directory, recipes)

			if err == nil {
				t.Fatal("invalid export identity accepted")
			}
		})
	}
}

func TestFFmpegMissingAndCanceled(t *testing.T) {
	encoder, err := NewFFmpeg(filepath.Join(t.TempDir(), "missing-ffmpeg"))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, missingErr := encoder.Encode(t.Context(), nil)
	_, canceledErr := encoder.Encode(ctx, nil)

	if missingErr == nil {
		t.Fatal("missing FFmpeg reported success")
	}
	if !errors.Is(canceledErr, context.Canceled) {
		t.Fatalf("lost process cancellation: %v", canceledErr)
	}
}

func TestFFmpegStreamProduction(t *testing.T) {
	path, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("Ogg production unexecuted: FFmpeg with libvorbis is not installed")
	}
	encoder, err := NewFFmpeg(path)
	if err != nil {
		t.Fatal(err)
	}
	generator, err := New(encoder)
	if err != nil {
		t.Fatal(err)
	}
	directory := t.TempDir()

	err = generator.Generate(t.Context(), directory)
	if err != nil {
		t.Fatal(err)
	}

	entries, err := os.ReadDir(directory)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 27 {
		t.Fatalf("want 26 verified cues plus provenance, got %d entries", len(entries))
	}
	for _, recipe := range Recipes() {
		if recipe.Format != Vorbis {
			continue
		}
		data, readErr := os.ReadFile(filepath.Join(directory, recipe.ID+".ogg"))
		if readErr != nil {
			t.Fatal(readErr)
		}
		if len(data) < 4 || string(data[:4]) != "OggS" {
			t.Fatal("stream is not an Ogg container")
		}
	}
}

func TestEncoderOutputIsBounded(t *testing.T) {
	buffer := &boundedBuffer{limit: 8}

	_, err := io.Copy(buffer, bytes.NewReader([]byte("oversized process output")))

	if err == nil || len(buffer.Bytes()) > 8 {
		t.Fatal("external process output bypassed the allocation bound")
	}
}

func TestRequiredProductionDependencies(t *testing.T) {
	_, generatorErr := New(nil)
	_, encoderErr := NewFFmpeg("")
	_, acquirerErr := NewFontAcquirer(nil)

	if generatorErr == nil || encoderErr == nil || acquirerErr == nil {
		t.Fatal("missing external production dependency accepted")
	}
}

func TestOutputSymlinkDoesNotOverwriteOutsideFile(t *testing.T) {
	directory := t.TempDir()
	outside := filepath.Join(t.TempDir(), "private")
	if err := os.WriteFile(outside, []byte("unchanged"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(directory, "sfx-knock.wav")); err != nil {
		t.Fatal(err)
	}
	generator, err := New(&controlledEncoder{})
	if err != nil {
		t.Fatal(err)
	}

	err = generator.generate(t.Context(), directory, []Recipe{recipeByID(t, "sfx-knock")})
	if err != nil {
		t.Fatal(err)
	}

	data, err := os.ReadFile(outside)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "unchanged" {
		t.Fatal("production followed an escaping output symlink")
	}
}
