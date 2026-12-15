// Copyright (C) 2026 crawter
// All rights reserved.

package audiogen

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"math"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	rl "github.com/gen2brain/raylib-go/raylib"
)

var (
	_ HTTPDoer      = (*fontTransport)(nil)
	_ io.ReadCloser = (*fontBody)(nil)
	_ VorbisEncoder = (*vorbisResponse)(nil)
)

func TestGeneratedCuesAndLoops(t *testing.T) {
	required := []string{
		"amb-quay", "amb-interior", "amb-pumps", "music-bed",
		"sfx-step-metal", "sfx-step-wood", "sfx-motion-jump", "sfx-motion-evade", "sfx-motion-land",
		"sfx-limb-remove", "sfx-limb-replace", "sfx-limb-regenerate", "sfx-hit", "sfx-hit-lethal-warning",
		"sfx-throw", "sfx-throw-impact", "sfx-gate", "sfx-gate-cart", "sfx-gate-cart-bell", "sfx-gate-pump-bell",
		"sfx-service-accept", "sfx-service-pending", "sfx-service-saved", "sfx-service-failed-save", "sfx-service-refused", "sfx-knock",
	}
	recipes := Recipes(t.Context())
	if len(recipes) != len(required) {
		t.Fatalf("got %d recipes, want %d", len(recipes), len(required))
	}
	seen := make(map[string]bool)

	for _, recipe := range recipes {
		t.Run(recipe.ID, func(t *testing.T) {
			if seen[recipe.ID] || !slices.Contains(required, recipe.ID) {
				t.Fatalf("duplicate or unexpected cue %q", recipe.ID)
			}
			seen[recipe.ID] = true

			pcm, err := Synthesize(t.Context(), recipe)
			if err != nil {
				t.Fatal(err)
			}

			if len(pcm.Samples) != int(math.Round(recipe.Seconds*48000)) {
				t.Fatal("wrong PCM duration")
			}
			if pcm.Samples[0] != 0 || math.Abs(pcm.Samples[len(pcm.Samples)-1]) > 0.002 {
				t.Fatal("non-silent cue boundary or discontinuous stream seam")
			}
			if recipe.Kind == Stream && (pcm.LoopStart != 0 || pcm.LoopEnd != len(pcm.Samples)) {
				t.Fatal("stream loop must cover exactly the periodic buffer")
			}
			metrics, err := Validate(t.Context(), pcm)
			if err != nil {
				t.Fatal(err)
			}
			if metrics.Peak > 0.5 || metrics.RMSDB < -48 || metrics.RMSDB > -14 {
				t.Fatalf("unexpected levels: %+v", metrics)
			}
			if recipe.Kind == Cue {
				checkWAVDecoder(t, pcm)
			}
		})
	}
}

func checkWAVDecoder(t *testing.T, pcm PCM) {
	t.Helper()

	data, err := WAV(t.Context(), pcm)
	if err != nil {
		t.Fatal(err)
	}

	// This is the actual desktop codec boundary, without a window or device.
	wave := rl.LoadWaveFromMemory(".wav", data, int32(len(data)))
	if !rl.IsWaveValid(wave) {
		t.Fatal("raylib rejected generated WAV")
	}
	t.Cleanup(func() { rl.UnloadWave(wave) })
	if wave.SampleRate != 48000 || wave.SampleSize != 16 || wave.Channels != 1 || int(wave.FrameCount) != len(pcm.Samples) {
		t.Fatalf("unexpected decoded WAV format: %+v", wave)
	}
	samples := rl.LoadWaveSamples(wave)
	if len(samples) != len(pcm.Samples) {
		t.Fatal("decoder changed sample count")
	}
	t.Cleanup(func() { rl.UnloadWaveSamples(samples) })
	for i, sample := range samples {
		if math.Abs(float64(sample)-pcm.Samples[i]) > 1.0/32767 {
			t.Fatalf("decoded sample %d differs from source", i)
		}
	}
}

func TestPeakCeilingSurvivesPCMQuantization(t *testing.T) {
	recipe := recipeNamed(t, "sfx-knock")
	recipe.TargetPeak = 0.5

	pcm, err := Synthesize(t.Context(), recipe)
	if err != nil {
		t.Fatal(err)
	}

	for _, sample := range pcm.Samples {
		if math.Abs(sample) > 0.5 {
			t.Fatal("quantization exceeded the peak ceiling")
		}
	}
}

func TestKnockRhythmAndSharedSceneAsset(t *testing.T) {
	recipe := recipeNamed(t, "sfx-knock")

	pcm, err := Synthesize(t.Context(), recipe)
	if err != nil {
		t.Fatal(err)
	}

	if !slices.Equal(recipe.Bindings, []string{"pier-nine", "vault"}) {
		t.Fatal("both scenes must share one cue")
	}
	// Independently specified timings: 0.10, 1.30 and 1.58 seconds, with
	// exactly 0.12 seconds of dry contact and no energy between contacts.
	contacts := [][2]int{{4800, 10560}, {62400, 68160}, {75840, 81600}}
	for i, sample := range pcm.Samples {
		inContact := false
		for _, contact := range contacts {
			inContact = inContact || (i >= contact[0] && i < contact[1])
		}
		if !inContact && sample != 0 {
			t.Fatalf("energy outside dry contact at %d; echo/reverb is forbidden", i)
		}
	}
	first := pcm.Samples[4800:10560]
	if !slices.Equal(first, pcm.Samples[62400:68160]) || !slices.Equal(first, pcm.Samples[75840:81600]) {
		t.Fatal("knock contacts differ")
	}
	if !slices.ContainsFunc(first, func(sample float64) bool { return math.Abs(sample) > 0.2 }) {
		t.Fatal("missing knock contact")
	}
}

func TestFeedbackHasDistinctTemporalAndSpectralPatterns(t *testing.T) {
	pairs := [][2]string{
		{"sfx-service-saved", "sfx-service-failed-save"},
		{"sfx-hit", "sfx-hit-lethal-warning"},
		{"sfx-step-metal", "sfx-step-wood"},
		{"sfx-gate-cart-bell", "sfx-gate-pump-bell"},
	}

	for _, pair := range pairs {
		left := recipeNamed(t, pair[0])
		right := recipeNamed(t, pair[1])
		leftPCM, err := Synthesize(t.Context(), left)
		if err != nil {
			t.Fatal(err)
		}
		rightPCM, err := Synthesize(t.Context(), right)
		if err != nil {
			t.Fatal(err)
		}

		if slices.Equal(leftPCM.Samples, rightPCM.Samples) || (left.Pulses[0].Hz == right.Pulses[0].Hz && len(left.Pulses) == len(right.Pulses)) {
			t.Fatalf("feedback pair lacks distinct rhythm or pitch: %v", pair)
		}
	}
}

func TestValidationRejectsUnsafePCM(t *testing.T) {
	valid, err := Synthesize(t.Context(), recipeNamed(t, "amb-interior"))
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name string
		pcm  PCM
	}{
		{name: "empty", pcm: PCM{}},
		{name: "silence", pcm: PCM{Samples: make([]float64, 100)}},
		{name: "clipping", pcm: PCM{Samples: []float64{0.6, -0.6}}},
		{name: "too quiet", pcm: PCM{Samples: []float64{0.00001, -0.00001}}},
		{name: "too loud RMS", pcm: PCM{Samples: []float64{0.4, -0.4}}},
		{name: "DC", pcm: PCM{Samples: []float64{0.01, 0.02}}},
		{name: "NaN", pcm: PCM{Samples: []float64{math.NaN()}}},
		{name: "infinity", pcm: PCM{Samples: []float64{math.Inf(1)}}},
		{name: "loop beyond end", pcm: PCM{Samples: valid.Samples, LoopEnd: len(valid.Samples) + 1}},
		{name: "negative loop", pcm: PCM{Samples: valid.Samples, LoopStart: -1, LoopEnd: len(valid.Samples)}},
		{name: "empty loop", pcm: PCM{Samples: valid.Samples, LoopStart: 5, LoopEnd: 5}},
		{name: "discontinuous loop", pcm: PCM{Samples: []float64{-0.1, 0.1}, LoopEnd: 2}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := Validate(t.Context(), test.pcm)
			if err == nil {
				t.Fatal("unsafe PCM accepted")
			}

			if _, err := WAV(t.Context(), test.pcm); err == nil {
				t.Fatal("unsafe PCM exported")
			}
		})
	}
}

func TestInvalidRecipesAndCancellation(t *testing.T) {
	tests := []Recipe{
		{ID: "empty", Kind: Cue, Seconds: 0, TargetPeak: 0.2},
		{ID: "long", Kind: Stream, Seconds: 61, TargetPeak: 0.2},
		{ID: "peak", Kind: Cue, Seconds: 1, TargetPeak: 1},
		{ID: "nonfinite", Kind: Cue, Seconds: math.NaN(), TargetPeak: 0.2},
		{ID: "short", Kind: Cue, Seconds: 1, TargetPeak: 0.2, Pulses: []Pulse{pulse(0, 0.000001, 100, 100, 1, 0, 1)}},
		{ID: "source", Kind: Stream, Seconds: 1, TargetPeak: 0.2, Pulses: []Pulse{pulse(0, 0.5, 100, 100, 1, 0, 1)}},
	}

	for _, recipe := range tests {
		if _, err := Synthesize(t.Context(), recipe); err == nil {
			t.Fatalf("invalid recipe accepted: %s", recipe.ID)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	if _, err := Synthesize(ctx, recipeNamed(t, "sfx-hit")); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation lost: %v", err)
	}
}

func TestExportIsReproducibleAndDoesNotSubstituteStreams(t *testing.T) {
	firstDirectory, secondDirectory := t.TempDir(), t.TempDir()

	inventory, err := Generate(t.Context(), firstDirectory)
	if !errors.Is(err, ErrVorbisUnavailable) {
		t.Fatalf("unavailable encoder must be explicit: %v", err)
	}
	if _, err = Generate(t.Context(), secondDirectory); !errors.Is(err, ErrVorbisUnavailable) {
		t.Fatal(err)
	}

	for _, export := range inventory.Exports {
		if export.Recipe.Kind == Stream {
			if export.Status != Unexecuted || export.Path != "" || export.SHA256 != "" || export.Blocker == "" {
				t.Fatalf("stream reported as exported: %+v", export)
			}
			for _, extension := range []string{".wav", ".ogg"} {
				if _, statErr := os.Stat(filepath.Join(firstDirectory, export.Recipe.ID+extension)); !errors.Is(statErr, fs.ErrNotExist) {
					t.Fatalf("unexpected stream substitute: %v", statErr)
				}
			}
			continue
		}
		left, readErr := os.ReadFile(filepath.Join(firstDirectory, export.Recipe.ID+".wav"))
		if readErr != nil {
			t.Fatal(readErr)
		}
		right, readErr := os.ReadFile(filepath.Join(secondDirectory, export.Recipe.ID+".wav"))
		if readErr != nil {
			t.Fatal(readErr)
		}
		if !bytes.Equal(left, right) || export.SHA256 != digest(t.Context(), left) || export.Bytes != len(left) {
			t.Fatal("non-reproducible export or incorrect provenance")
		}
	}
	data, err := os.ReadFile(filepath.Join(firstDirectory, "provenance.json"))
	if err != nil {
		t.Fatal(err)
	}
	var decoded Inventory
	if err = json.Unmarshal(data, &decoded); err != nil {
		t.Fatal(err)
	}
	if len(decoded.Exports) != 26 || decoded.SampleRate != 48000 || decoded.Channels != 1 {
		t.Fatal("incomplete integration provenance")
	}
}

func TestFontNoticeAndBundleIntegrity(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "..", "content", "fonts", "OFL.txt"))
	if err != nil {
		t.Fatal(err)
	}
	sources := FontSources()

	err = verifyFont(t.Context(), sources[2], data)
	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Contains(data, []byte("SIL OPEN FONT LICENSE Version 1.1")) || !bytes.Contains(data, []byte("Copyright 2018 The Noto Project Authors")) {
		t.Fatal("missing upstream font notice")
	}
	files := fstest.MapFS{"OFL.txt": {Data: data}}
	if err := VerifyFontBundle(t.Context(), files); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("missing real font must fail closed: %v", err)
	}
	modified := bytes.Clone(data)
	modified[0] ^= 1
	if err := verifyFont(t.Context(), sources[2], modified); err == nil {
		t.Fatal("modified upstream bytes accepted")
	}
}

func TestBundledNotoSans(t *testing.T) {
	directory := filepath.Join("..", "..", "..", "content", "fonts")

	err := OpenFontBundle(t.Context(), directory)
	if err != nil {
		t.Fatal(err)
	}

	for _, source := range FontSources()[:2] {
		data, readErr := os.ReadFile(filepath.Join(directory, source.Name))
		if readErr != nil {
			t.Fatal(readErr)
		}
		glyphs := rl.LoadFontData(data, 24, []rune{'A', 'z', '0', 'é', '—'}, 5, rl.FontDefault)
		if len(glyphs) != 5 {
			t.Fatalf("could not decode %s", source.Name)
		}
		rl.UnloadFontData(glyphs)
	}
}

func TestPinnedNoticeDownload(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "..", "content", "fonts", "OFL.txt"))
	if err != nil {
		t.Fatal(err)
	}
	transport := &fontTransport{status: http.StatusOK, body: string(data)}

	got, err := downloadFont(t.Context(), transport, FontSources()[2])
	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(got, data) || !transport.closed || !transport.deadline {
		t.Fatal("pinned notice download lost bytes, deadline or cleanup")
	}
}

func TestFontAcquisitionRejectsUntrustedResponses(t *testing.T) {
	sentinel := errors.New("transport failed")
	tests := []struct {
		name   string
		status int
		body   string
		err    error
		want   error
	}{
		{name: "network failure", err: sentinel, want: sentinel},
		{name: "HTTP failure", status: http.StatusNotFound, body: "missing"},
		{name: "substitute font", status: http.StatusOK, body: strings.Repeat("x", 569208)},
		{name: "truncated", status: http.StatusOK, body: "not a font"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			transport := &fontTransport{status: test.status, body: test.body, err: test.err}
			directory := filepath.Join(t.TempDir(), "fonts")

			_, err := BundleFonts(t.Context(), transport, directory)
			if err == nil || (test.want != nil && !errors.Is(err, test.want)) {
				t.Fatalf("unexpected download result: %v", err)
			}

			if _, statErr := os.Stat(directory); !errors.Is(statErr, fs.ErrNotExist) {
				t.Fatal("failed acquisition wrote a partial distribution")
			}
			if transport.err == nil && !transport.closed {
				t.Fatal("HTTP response leaked")
			}
			if transport.url != "https://raw.githubusercontent.com/notofonts/noto-fonts/ffebf8c1ee449e544955a7e813c54f9b73848eac/hinted/ttf/NotoSans/NotoSans-Regular.ttf" || !transport.deadline {
				t.Fatal("download did not use pinned source and bounded deadline")
			}
		})
	}
}

type fontTransport struct {
	status   int
	body     string
	err      error
	url      string
	deadline bool
	closed   bool
}

func (transport *fontTransport) Do(request *http.Request) (*http.Response, error) {
	transport.url = request.URL.String()
	_, transport.deadline = request.Context().Deadline()
	if transport.err != nil {
		return nil, transport.err
	}
	return &http.Response{StatusCode: transport.status, Body: &fontBody{reader: strings.NewReader(transport.body), closed: &transport.closed}}, nil
}

type fontBody struct {
	reader *strings.Reader
	closed *bool
}

func (body *fontBody) Read(data []byte) (int, error) {
	return body.reader.Read(data)
}

func (body *fontBody) Close() error {
	*body.closed = true
	return nil
}

func recipeNamed(t *testing.T, id string) Recipe {
	t.Helper()

	for _, recipe := range Recipes(t.Context()) {
		if recipe.ID == id {
			return recipe
		}
	}
	t.Fatalf("missing recipe %q", id)
	return Recipe{}
}

func TestStreamExportRejectsEncodingFailuresAndSubstitutes(t *testing.T) {
	sentinel := errors.New("encoding failed")
	tests := []struct {
		name string
		data []byte
		err  error
		want error
	}{
		{name: "encoder failure", err: sentinel, want: sentinel},
		{name: "WAV substitute", data: []byte("RIFF not Vorbis")},
		{name: "invalid Ogg", data: []byte("OggS truncated stream")},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			directory := t.TempDir()
			encoder := &vorbisResponse{data: test.data, err: test.err}

			inventory, err := GenerateWithEncoder(t.Context(), directory, encoder)
			if err == nil || (test.want != nil && !errors.Is(err, test.want)) {
				t.Fatalf("encoding failure was lost: %v", err)
			}

			for _, export := range inventory.Exports {
				if export.Recipe.Kind != Stream {
					if export.Status != Produced {
						t.Fatal("stream failure prevented short cue production")
					}
					continue
				}
				if export.Status != Failed || export.Path != "" || export.SHA256 != "" || export.Decoded != nil || export.Blocker == "" {
					t.Fatalf("failed stream claimed production: %+v", export)
				}
				if _, statErr := os.Stat(filepath.Join(directory, export.Recipe.ID+".ogg")); !errors.Is(statErr, fs.ErrNotExist) {
					t.Fatalf("failed stream wrote a runtime export: %v", statErr)
				}
			}
		})
	}
}

func TestInstalledVorbisEncoderProducesQualifiedReproducibleStreams(t *testing.T) {
	executable, err := exec.LookPath("ffmpeg")
	if errors.Is(err, exec.ErrNotFound) {
		t.Skip("UNEXECUTED: check image needs maintainer-installed FFmpeg with libvorbis for Ogg production and decoding qualification")
	}
	if err != nil {
		t.Fatal(err)
	}
	encoder, err := NewFFmpeg(t.Context(), executable)
	if err != nil {
		t.Fatal(err)
	}
	firstDirectory, secondDirectory := t.TempDir(), t.TempDir()

	inventory, err := GenerateWithEncoder(t.Context(), firstDirectory, encoder)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = GenerateWithEncoder(t.Context(), secondDirectory, encoder); err != nil {
		t.Fatal(err)
	}

	streams := 0
	for _, export := range inventory.Exports {
		if export.Recipe.Kind != Stream {
			continue
		}
		streams++
		if export.Status != Produced || export.Decoded == nil || export.Encoding == nil || export.Encoding.Version == "" {
			t.Fatalf("missing qualified stream export: %+v", export)
		}
		if export.Frames != 384000 || export.LoopStart != 0 || export.LoopEnd != 384000 || export.Decoded.Peak > 0.5 || export.Decoded.RMSDB < -48 || export.Decoded.RMSDB > -14 || export.Decoded.Seam > 0.002 {
			t.Fatalf("unsafe decoded loop: %+v", export)
		}
		first, readErr := os.ReadFile(filepath.Join(firstDirectory, export.Recipe.ID+".ogg"))
		if readErr != nil {
			t.Fatal(readErr)
		}
		second, readErr := os.ReadFile(filepath.Join(secondDirectory, export.Recipe.ID+".ogg"))
		if readErr != nil {
			t.Fatal(readErr)
		}
		if !bytes.Equal(first, second) || !bytes.HasPrefix(first, []byte("OggS")) || export.SHA256 != digest(t.Context(), first) || export.Bytes != len(first) {
			t.Fatal("Ogg bytes or provenance are not reproducible")
		}
		pcm, synthErr := Synthesize(t.Context(), export.Recipe)
		if synthErr != nil {
			t.Fatal(synthErr)
		}
		pcm.Samples = pcm.Samples[:len(pcm.Samples)-1]
		pcm.LoopEnd--
		if _, validateErr := ValidateVorbis(t.Context(), first, pcm); validateErr == nil {
			t.Fatal("decoded frame-count mismatch was accepted")
		}
	}
	if streams != 4 {
		t.Fatalf("produced %d streams, want four", streams)
	}
}

func TestVorbisEncoderCancellationAndInvalidSource(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, err := NewFFmpeg(ctx, filepath.Join(t.TempDir(), "missing-ffmpeg"))
	if !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("missing executable must fail: %v", err)
	}

	var encoder *FFmpeg
	if _, err := encoder.Encode(t.Context(), PCM{}); !errors.Is(err, ErrVorbisUnavailable) {
		t.Fatalf("nil encoder must not produce a stream: %v", err)
	}
	executable, lookupErr := exec.LookPath("ffmpeg")
	if errors.Is(lookupErr, exec.ErrNotFound) {
		t.Skip("UNEXECUTED: FFmpeg process cancellation requires the maintainer-installed encoder")
	}
	if lookupErr != nil {
		t.Fatal(lookupErr)
	}
	if _, err := NewFFmpeg(ctx, executable); !errors.Is(err, context.Canceled) {
		t.Fatalf("encoder lost cancellation: %v", err)
	}
}

type vorbisResponse struct {
	data []byte
	err  error
}

func (encoder *vorbisResponse) Encode(ctx context.Context, _ PCM) (EncodedStream, error) {
	if err := ctx.Err(); err != nil {
		return EncodedStream{}, err
	}
	return EncodedStream{Data: encoder.data}, encoder.err
}
