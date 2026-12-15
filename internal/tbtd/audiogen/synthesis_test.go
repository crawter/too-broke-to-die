// Copyright (C) 2026 crawter
// All rights reserved.

package audiogen

import (
	"bytes"
	"context"
	"errors"
	"math"
	"slices"
	"testing"
	"time"
)

func TestProductionRecipesRoundTrip(t *testing.T) {
	recipes := Recipes()
	expected := []struct {
		id     string
		family Family
		format Format
	}{
		{id: "amb-quay", family: Quay, format: Vorbis},
		{id: "amb-interior", family: Interior, format: Vorbis},
		{id: "amb-pumps", family: Pumps, format: Vorbis},
		{id: "music-bed", family: Music, format: Vorbis},
		{id: "sfx-step-metal", family: Step, format: WAV},
		{id: "sfx-step-wood", family: Step, format: WAV},
		{id: "sfx-motion-jump", family: Motion, format: WAV},
		{id: "sfx-motion-land", family: Motion, format: WAV},
		{id: "sfx-motion-evade", family: Motion, format: WAV},
		{id: "sfx-limb-detach", family: Limb, format: WAV},
		{id: "sfx-limb-attach", family: Limb, format: WAV},
		{id: "sfx-limb-regenerate", family: Limb, format: WAV},
		{id: "sfx-hit-body", family: Hit, format: WAV},
		{id: "sfx-hit-metal", family: Hit, format: WAV},
		{id: "sfx-hit-lethal-warning", family: Hit, format: WAV},
		{id: "sfx-throw-release", family: Throw, format: WAV},
		{id: "sfx-throw-impact", family: Throw, format: WAV},
		{id: "sfx-throw-refill", family: Throw, format: WAV},
		{id: "sfx-gate-open", family: Gate, format: WAV},
		{id: "sfx-gate-close", family: Gate, format: WAV},
		{id: "sfx-gate-cart-bell", family: Gate, format: WAV},
		{id: "sfx-gate-pump-bell", family: Gate, format: WAV},
		{id: "sfx-service-accept", family: Service, format: WAV},
		{id: "sfx-service-saved", family: Service, format: WAV},
		{id: "sfx-service-save-failed", family: Service, format: WAV},
		{id: "sfx-knock", family: Knock, format: WAV},
	}
	if len(recipes) != 26 || len(recipes) != len(expected) {
		t.Fatalf("want 26 production cues, got %d", len(recipes))
	}

	for i, want := range expected {
		t.Run(want.id, func(t *testing.T) {
			recipe := recipes[i]

			clip, err := Synthesize(t.Context(), recipe)
			if err != nil {
				t.Fatal(err)
			}

			if recipe.ID != want.id || recipe.Family != want.family || recipe.Format != want.format {
				t.Fatalf("wrong production inventory entry: %+v", recipe)
			}
			if clip.SampleRate != 48000 || clip.Channels != 1 {
				t.Fatalf("wrong runtime format: %+v", recipe)
			}
			if want.format == Vorbis && (clip.LoopStart != 0 || clip.LoopEnd != len(clip.Samples)) {
				t.Fatal("stream does not loop over its complete frame range")
			}
			assertWAVRoundTrip(t, clip)
		})
	}
}

func assertWAVRoundTrip(t *testing.T, clip Clip) {
	t.Helper()
	data, err := WAVBytes(t.Context(), clip)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := Decode(t.Context(), WAV, data)
	if err != nil {
		t.Fatal(err)
	}
	decoded.LoopStart, decoded.LoopEnd = clip.LoopStart, clip.LoopEnd
	measurements, err := Validate(t.Context(), decoded)
	if err != nil {
		t.Fatal(err)
	}
	if measurements.Peak > .89 || measurements.RMSDB < -42 || measurements.RMSDB > -12 {
		t.Fatalf("mastering outside independently specified limits: %+v", measurements)
	}
	if len(decoded.Samples) != len(clip.Samples) || decoded.SampleRate != 48000 || decoded.Channels != clip.Channels {
		t.Fatal("native WAV decode changed PCM dimensions")
	}
	for i := range clip.Samples {
		if math.Abs(clip.Samples[i]-decoded.Samples[i]) > 2.0/32768 {
			t.Fatalf("PCM quantization error at %d", i)
		}
	}
}

func TestSynthesisDeterminismAndDistinctFeedback(t *testing.T) {
	pairs := []struct{ first, second string }{
		{first: "sfx-step-metal", second: "sfx-step-wood"},
		{first: "sfx-hit-body", second: "sfx-hit-lethal-warning"},
		{first: "sfx-service-saved", second: "sfx-service-save-failed"},
		{first: "sfx-gate-cart-bell", second: "sfx-gate-pump-bell"},
	}

	for _, pair := range pairs {
		t.Run(pair.first, func(t *testing.T) {
			firstRecipe := recipeByID(t, pair.first)
			secondRecipe := recipeByID(t, pair.second)

			first, err := Synthesize(t.Context(), firstRecipe)
			if err != nil {
				t.Fatal(err)
			}
			repeated, err := Synthesize(t.Context(), firstRecipe)
			if err != nil {
				t.Fatal(err)
			}
			second, err := Synthesize(t.Context(), secondRecipe)
			if err != nil {
				t.Fatal(err)
			}

			if !slices.Equal(first.Samples, repeated.Samples) {
				t.Fatal("synthesis is not deterministic")
			}
			if slices.Equal(first.Samples, second.Samples) {
				t.Fatal("mandatory feedback cues are identical")
			}
		})
	}
}

func TestKnockHasThreeDryPulses(t *testing.T) {
	recipe := recipeByID(t, "sfx-knock")

	clip, err := Synthesize(t.Context(), recipe)
	if err != nil {
		t.Fatal(err)
	}

	if len(clip.Samples) != 76800 || clip.LoopEnd != 0 {
		t.Fatal("knock must be one 1.6-second one-shot shared by both scenes")
	}
	windows := [][2]int{{4800, 10560}, {40800, 46560}, {52800, 58560}}
	energy := make([]float64, len(windows))
	for i, sample := range clip.Samples {
		inside := false
		for j, window := range windows {
			if i >= window[0] && i < window[1] {
				energy[j] += sample * sample
				inside = true
			}
		}
		if !inside && sample != 0 {
			t.Fatalf("reverberant tail or extra knock at frame %d", i)
		}
	}
	for _, value := range energy {
		if value < .01 {
			t.Fatal("missing knock pulse")
		}
	}
}

func TestValidateRejectsInvalidPCM(t *testing.T) {
	cases := []struct {
		name string
		clip Clip
	}{
		{name: "empty", clip: Clip{SampleRate: 48000, Channels: 1}},
		{name: "rate", clip: Clip{Samples: []float64{.05}, SampleRate: 44100, Channels: 1}},
		{name: "channels", clip: Clip{Samples: []float64{.05}, SampleRate: 48000, Channels: 3}},
		{name: "nonfinite", clip: Clip{Samples: []float64{math.NaN()}, SampleRate: 48000, Channels: 1}},
		{name: "infinite", clip: Clip{Samples: []float64{math.Inf(1)}, SampleRate: 48000, Channels: 1}},
		{name: "silent", clip: Clip{Samples: []float64{0}, SampleRate: 48000, Channels: 1}},
		{name: "quiet", clip: Clip{Samples: []float64{.00001}, SampleRate: 48000, Channels: 1}},
		{name: "loud", clip: Clip{Samples: []float64{.5}, SampleRate: 48000, Channels: 1}},
		{name: "clipped transient", clip: Clip{Samples: []float64{1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}, SampleRate: 48000, Channels: 1}},
		{name: "negative loop", clip: Clip{Samples: []float64{.05}, SampleRate: 48000, Channels: 1, LoopStart: -1, LoopEnd: 1}},
		{name: "empty loop", clip: Clip{Samples: []float64{.05, .05}, SampleRate: 48000, Channels: 1, LoopStart: 1, LoopEnd: 1}},
		{name: "oversized loop", clip: Clip{Samples: []float64{.05}, SampleRate: 48000, Channels: 1, LoopEnd: 2}},
		{name: "unpaired loop", clip: Clip{Samples: []float64{.05, .05}, SampleRate: 48000, Channels: 1, LoopStart: 1}},
		{name: "click", clip: Clip{Samples: []float64{.05, -.05}, SampleRate: 48000, Channels: 1, LoopEnd: 2}},
		{name: "incomplete stereo frame", clip: Clip{Samples: []float64{.05}, SampleRate: 48000, Channels: 2}},
	}

	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			_, err := Validate(t.Context(), test.clip)

			if err == nil {
				t.Fatal("invalid PCM accepted")
			}
		})
	}
}

func TestStereoLoopAndCancellation(t *testing.T) {
	clip := Clip{Samples: []float64{.05, -.05, .05, -.05}, SampleRate: 48000, Channels: 2, LoopEnd: 2}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, err := Validate(t.Context(), clip)
	if err != nil {
		t.Fatal(err)
	}
	_, canceledErr := Synthesize(ctx, recipeByID(t, "amb-quay"))

	if !errors.Is(canceledErr, context.Canceled) {
		t.Fatalf("cancellation cause lost: %v", canceledErr)
	}
	assertWAVRoundTrip(t, clip)
}

func TestDecodeRejectsWrongContainers(t *testing.T) {
	cases := []struct {
		format Format
		data   []byte
	}{
		{format: WAV, data: nil},
		{format: WAV, data: []byte("not a recording")},
		{format: Vorbis, data: bytes.Repeat([]byte("RIFF"), 20)},
		{format: Vorbis, data: []byte("OggS not vorbis")},
		{format: Format("mp3"), data: []byte("audio")},
	}

	for _, test := range cases {
		_, err := Decode(t.Context(), test.format, test.data)

		if err == nil {
			t.Fatal("invalid container accepted")
		}
	}
}

func TestSynthesizeRejectsInvalidParameters(t *testing.T) {
	cases := []struct {
		name   string
		change func(*Recipe)
	}{
		{name: "zero duration", change: func(recipe *Recipe) { recipe.Duration = 0 }},
		{name: "oversized duration", change: func(recipe *Recipe) { recipe.Duration = 61 * time.Second }},
		{name: "unknown family", change: func(recipe *Recipe) { recipe.Family = Family("unknown") }},
		{name: "unknown format", change: func(recipe *Recipe) { recipe.Format = Format("mp3") }},
		{name: "nonfinite frequency", change: func(recipe *Recipe) { recipe.Frequency = math.NaN() }},
		{name: "aliased frequency", change: func(recipe *Recipe) { recipe.EndFrequency = 48000 }},
		{name: "invalid noise", change: func(recipe *Recipe) { recipe.Noise = 2 }},
		{name: "invalid decay", change: func(recipe *Recipe) { recipe.Decay = -1 }},
		{name: "invalid target", change: func(recipe *Recipe) { recipe.TargetRMSDB = math.Inf(1) }},
		{name: "missing pulses", change: func(recipe *Recipe) { recipe.Pulses = nil }},
		{name: "empty pulse", change: func(recipe *Recipe) { recipe.PulseDuration = 0 }},
		{name: "negative onset", change: func(recipe *Recipe) { recipe.Pulses = []time.Duration{-time.Second} }},
		{name: "late onset", change: func(recipe *Recipe) { recipe.Pulses = []time.Duration{2 * time.Second} }},
		{name: "long pulse", change: func(recipe *Recipe) { recipe.PulseDuration = 2 * time.Second }},
	}

	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			recipe := recipeByID(t, "sfx-knock")
			test.change(&recipe)

			clip, err := Synthesize(t.Context(), recipe)

			if err == nil || len(clip.Samples) != 0 {
				t.Fatal("invalid recipe produced playable PCM")
			}
		})
	}
}

func recipeByID(t *testing.T, id string) Recipe {
	t.Helper()
	for _, recipe := range Recipes() {
		if recipe.ID == id {
			return recipe
		}
	}
	t.Fatalf("missing recipe %s", id)
	return Recipe{}
}
